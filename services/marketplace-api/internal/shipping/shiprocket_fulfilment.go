package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Match an existing, verified pickup. Never create a location from checkout input.
func (c *ShiprocketCarrier) pickup(ctx context.Context, a Address) (string, error) {
	if c.simulated {
		return "test-" + a.PostalCode, nil
	}
	var res struct {
		Data struct {
			Addresses []struct {
				Location               string      `json:"pickup_location"`
				PIN                    json.Number `json:"pin_code"`
				Verified               int         `json:"phone_verified"`
				Address, City, Country string
				Line2                  string `json:"address_2"`
			} `json:"shipping_address"`
		}
	}
	if err := c.call(ctx, "/settings/company/pickup", nil, &res); err != nil {
		return "", err
	}
	match := ""
	for _, wh := range res.Data.Addresses {
		if wh.Verified != 1 || wh.PIN.String() != a.PostalCode || !strings.EqualFold(wh.Country, "India") || !strings.EqualFold(wh.Address, a.Line1) || !strings.EqualFold(wh.City, a.City) || !strings.EqualFold(wh.Line2, a.Line2) {
			continue
		}
		if match != "" {
			return "", errors.New("shiprocket: ambiguous pickup location")
		}
		match = wh.Location
	}
	if match == "" {
		return "", errors.New("shiprocket: verify the matching pickup location")
	}
	return match, nil
}

func (c *ShiprocketCarrier) CreateShipment(ctx context.Context, in ShipmentRequest) (*Shipment, error) {
	connection, id, service, err := DecodeSelection(in.Service)
	expected := "shiprocket"
	if c.simulated {
		expected = "mark8ly_mock_shiprocket"
	}
	if err != nil || connection != expected || id == "" || in.OrderID == "" || len(in.OrderID) > 50 {
		return nil, errors.New("shiprocket: missing order or courier selection")
	}
	r := RateRequest{FromAddress: in.FromAddress, ToAddress: in.ToAddress, Items: in.Items, CurrencyCode: in.CurrencyCode}
	rates, err := c.GetRates(ctx, r)
	if err != nil {
		return nil, err
	}
	found := false
	for _, rate := range rates {
		if id == rate.CarrierID && service == rate.Service {
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("shiprocket: selected courier is unavailable")
	}
	pickup, err := c.pickup(ctx, in.FromAddress)
	if err != nil {
		return nil, err
	}
	weight, _ := rocketWeight(r)
	to := in.ToAddress
	items := make([]map[string]any, 0, len(in.Items))
	subtotal := decimal.Zero
	var length, breadth, height float64
	for _, it := range in.Items {
		price, parseErr := decimal.NewFromString(it.DeclaredUnitPrice)
		if !c.simulated && (it.LengthCM <= 0.5 || it.WidthCM <= 0.5 || it.HeightCM <= 0.5) {
			return nil, errors.New("shiprocket: missing parcel dimensions")
		}
		if parseErr != nil || !price.IsPositive() || it.SKU == "" || it.Title == "" {
			if !c.simulated {
				return nil, errors.New("shiprocket: item details required")
			}
			price = decimal.NewFromInt(1)
		}
		subtotal = subtotal.Add(price.Mul(decimal.NewFromInt(int64(it.Quantity))))
		items = append(items, map[string]any{"name": it.Title, "sku": it.SKU, "units": it.Quantity, "selling_price": price.StringFixed(2)})
		length = max(length, it.LengthCM)
		breadth = max(breadth, it.WidthCM)
		height += it.HeightCM * float64(it.Quantity)
	}
	if c.simulated {
		length = max(length, 10)
		breadth = max(breadth, 10)
		height = max(height, 5)
	}
	if length <= 0.5 || breadth <= 0.5 || height <= 0.5 || to.Name == "" || to.Email == "" || to.Phone == "" || to.Line1 == "" || to.City == "" || to.Region == "" {
		return nil, errors.New("shiprocket: complete parcel dimensions and recipient required")
	}
	payload := map[string]any{
		"order_id": in.OrderID, "order_date": time.Now().In(time.FixedZone("IST", 19800)).Format("2006-01-02 15:04"),
		"pickup_location": pickup, "courier_id": id, "request_pickup": 0, "print_label": 0, "generate_manifest": 0,
		"billing_customer_name": to.Name, "billing_address": to.Line1, "billing_address_2": to.Line2, "billing_city": to.City, "billing_pincode": to.PostalCode, "billing_state": to.Region, "billing_country": "India", "billing_email": to.Email, "billing_phone": to.Phone, "shipping_is_billing": 1,
		"order_items": items, "payment_method": "Prepaid", "sub_total": subtotal.StringFixed(2), "length": length, "breadth": breadth, "height": height, "weight": weight,
	}
	var res struct {
		Status  int
		Payload struct {
			Created  int         `json:"order_created"`
			Assigned int         `json:"awb_generated"`
			Courier  json.Number `json:"courier_company_id"`
			Shipment json.Number `json:"shipment_id"`
			AWB      string      `json:"awb_code"`
		}
	}
	err = c.call(ctx, "/shipments/create/forward-shipment", payload, &res)
	p := res.Payload
	shipmentID, _ := p.Shipment.Int64()
	if err != nil || res.Status != 1 || p.Created != 1 || p.Assigned != 1 || p.Courier.String() != id || shipmentID <= 0 || !rocketAWB.MatchString(p.AWB) {
		return nil, errors.New("shiprocket: check the existing order before retrying an unconfirmed shipment")
	}
	return &Shipment{ProviderShipmentID: p.Shipment.String(), TrackingNumber: p.AWB, Carrier: connection, Service: in.Service}, nil
}

type rocketTrack struct {
	AWB        string `json:"awb_code"`
	ShipmentID int64  `json:"shipment_id"`
	Status     string `json:"current_status"`
}

func (c *ShiprocketCarrier) track(ctx context.Context, awb string) (rocketTrack, error) {
	var res struct {
		Data struct {
			Status int           `json:"track_status"`
			Tracks []rocketTrack `json:"shipment_track"`
		} `json:"tracking_data"`
	}
	if !rocketAWB.MatchString(awb) {
		return rocketTrack{}, errRocketResponse
	}
	if err := c.call(ctx, "/courier/track/awb/"+awb, nil, &res); err != nil {
		return rocketTrack{}, err
	}
	if res.Data.Status == 1 {
		for _, x := range res.Data.Tracks {
			if x.AWB == awb && x.ShipmentID > 0 {
				return x, nil
			}
		}
	}
	return rocketTrack{}, errRocketResponse
}

func (c *ShiprocketCarrier) GetTracking(ctx context.Context, awb string) (*Tracking, error) {
	x, err := c.track(ctx, awb)
	if err != nil {
		return nil, err
	}
	status := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(x.Status), " ", "_"))
	switch status {
	case "pending", "in_transit", "delivered", "out_for_delivery", "cancelled", "exception":
	case "pickup_scheduled", "awb_assigned", "pickup_generated", "ready_to_ship", "new":
		status = "pending"
	case "picked_up", "shipped", "reached_destination_hub":
		status = "in_transit"
	case "lost", "damaged", "undelivered", "rto_initiated", "rto_delivered", "rto_in_transit":
		status = "exception"
	default:
		return nil, errRocketResponse
	}
	return &Tracking{TrackingNumber: awb, Status: status}, nil
}

func (c *ShiprocketCarrier) CancelShipment(ctx context.Context, awb string) error {
	current, err := c.GetTracking(ctx, awb)
	if err != nil {
		return err
	}
	if current.Status == "cancelled" {
		return nil
	}
	if current.Status != "pending" {
		return errors.New("shiprocket: shipment is no longer pending")
	}
	var result struct{ Message string }
	if err = c.call(ctx, "/orders/cancel/shipment/awbs", map[string][]string{"awbs": {awb}}, &result); err != nil {
		return err
	}
	current, err = c.GetTracking(ctx, awb)
	if err != nil || current.Status != "cancelled" {
		return errors.New("shiprocket: cancellation not confirmed, check tracking")
	}
	return nil
}

func (c *ShiprocketCarrier) FetchLabel(ctx context.Context, awb string) ([]byte, string, error) {
	x, err := c.track(ctx, awb)
	if err != nil {
		return nil, "", err
	}
	var result struct {
		Created int    `json:"label_created"`
		URL     string `json:"label_url"`
	}
	if err = c.call(ctx, "/courier/generate/label", map[string][]int64{"shipment_id": {x.ShipmentID}}, &result); err != nil {
		return nil, "", err
	}
	u, err := url.Parse(result.URL)
	host := "kr-shipmultichannel.s3.ap-southeast-1.amazonaws.com"
	if c.simulated {
		host = "simulation.shiprocket.invalid"
	}
	if err != nil || result.Created != 1 || u.Scheme != "https" || u.Host != host || u.User != nil || !strings.HasSuffix(u.Path, ".pdf") {
		return nil, "", errRocketResponse
	}
	// Never forward the account token to the label CDN.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, result.URL, nil)
	if err != nil {
		return nil, "", errRocketResponse
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, "", errRocketResponse
	}
	defer resp.Body.Close()
	pdf, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil || resp.StatusCode != 200 || len(pdf) > 8<<20 || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, "", errRocketResponse
	}
	return pdf, "application/pdf", nil
}

// RequestPickup is deliberately separate from label creation. The provider
// requires a shipment ID, not the warehouse-wide scheduler used by Delhivery.
func (c *ShiprocketCarrier) RequestPickup(ctx context.Context, awb string) (*Pickup, error) {
	track, err := c.track(ctx, awb)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.ReplaceAll(track.Status, "_", " "), "AWB Assigned") && track.Status != "pending" {
		return nil, errors.New("shiprocket: check existing pickup before scheduling")
	}
	var result struct {
		Status   int `json:"pickup_status"`
		Response struct {
			Reference string `json:"pickup_token_number"`
			Date      string `json:"pickup_scheduled_date"`
		}
	}
	if err = c.call(ctx, "/courier/generate/pickup", map[string][]int64{"shipment_id": {track.ShipmentID}}, &result); err != nil {
		return nil, err
	}
	when, err := time.ParseInLocation("2006-01-02 15:04:05", result.Response.Date, time.FixedZone("IST", 19800))
	if err != nil || result.Status != 1 || result.Response.Reference == "" {
		return nil, errRocketResponse
	}
	return &Pickup{ProviderPickupID: result.Response.Reference, ScheduledFor: when}, nil
}

// VerifyPickup checks the merchant login and existing pickup without booking.
func (c *ShiprocketCarrier) VerifyPickup(ctx context.Context, a Address) error {
	if a.CountryCode != "IN" || !indiaPIN.MatchString(a.PostalCode) {
		return errors.New("invalid pickup")
	}
	_, err := c.pickup(ctx, a)
	return err
}
