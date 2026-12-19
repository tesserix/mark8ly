package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/text/language"
)

// Easyship quotes at checkout and creates unpaid shipments for review in Easyship.
type Easyship struct {
	client      *http.Client
	base, token string
	live        bool
}

var errEasyship = errors.New("Easyship request could not be confirmed")
var errDashboard = errors.New("manage postage and tracking in Easyship")

func NewEasyship(token, mode string, transport http.RoundTripper) (*Easyship, error) {
	if mode != "test" && mode != "live" {
		return nil, ErrCarrierAuthentication
	}
	host, prefix := "https://public-api.easyship.com", "prod_"
	if mode == "test" {
		host, prefix = "https://public-api-sandbox.easyship.com", "sand_"
	}
	if !strings.HasPrefix(token, prefix) || len(token) <= len(prefix) || len(token) > 4096 || strings.ContainsAny(token, " \r\n\t") {
		return nil, ErrCarrierAuthentication
	}
	return &Easyship{live: mode == "live", base: host + "/2024-09", token: token, client: &http.Client{Transport: transport, Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (*Easyship) ProviderName() string { return "easyship" }

// Candidate destinations only. The account's courier services decide each lane.
var easyshipDestinations = sync.OnceValue(func() []string {
	valid := validator.New()
	var codes []string
	for _, r := range language.Supported.Regions() {
		if valid.Var(r.String(), "iso3166_1_alpha2") == nil {
			codes = append(codes, r.String())
		}
	}
	return codes
})

func EasyshipCountries() []string              { return slices.Clone(easyshipDestinations()) }
func (*Easyship) SupportedCountries() []string { return EasyshipCountries() }
func (*Easyship) CreateShipment(context.Context, ShipmentRequest) (*Shipment, error) {
	return nil, errDashboard
}
func (*Easyship) GetTracking(context.Context, string) (*Tracking, error) { return nil, errDashboard }
func (*Easyship) CancelShipment(context.Context, string) error           { return errDashboard }

func (e *Easyship) request(ctx context.Context, path string, payload, out any) error {
	err := e.requestOnce(ctx, path, payload, out)
	if !errors.Is(err, errEasyshipLimited) || path == "/shipments" {
		return err
	}
	if err = easyshipWait(ctx); err != nil {
		return err
	}
	return e.requestOnce(ctx, path, payload, out)
}

var errEasyshipLimited = errors.New("Easyship rate limit reached")

func easyshipWait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(1100 * time.Millisecond):
		return nil
	}
}

func (e *Easyship) requestOnce(ctx context.Context, path string, payload, out any) error {
	method := http.MethodGet
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return errEasyship
		}
		body = bytes.NewReader(b)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, e.base+path, body)
	if err != nil {
		return errEasyship
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := e.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return context.DeadlineExceeded
		}
		return errEasyship
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return errEasyshipLimited
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return ErrCarrierAuthentication
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%w: HTTP %d", errEasyship, res.StatusCode)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return fmt.Errorf("%w: response read", errEasyship)
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: response format %T", errEasyship, err)
	}
	return nil
}

func easyAddress(a Address, contact bool) map[string]string {
	v := map[string]string{"line_1": a.Line1, "line_2": a.Line2, "city": a.City, "state": a.Region, "postal_code": a.PostalCode, "country_alpha2": strings.ToUpper(a.CountryCode)}
	if contact {
		v["contact_name"] = a.Name
		v["contact_phone"] = a.Phone
		v["contact_email"] = a.Email
	}
	return v
}

func easyParcel(items []ParcelItem, currency string) (map[string]any, error) {
	if len(items) == 0 {
		return nil, errEasyship
	}
	contents := make([]map[string]any, 0, len(items))
	weight := 0
	var length, width, height float64
	for _, it := range items {
		if it.Quantity < 1 || it.Quantity > 100000 || it.WeightGrams <= 0 || it.WeightGrams > 10000000 {
			return nil, errEasyship
		}
		value, err := decimal.NewFromString(it.DeclaredUnitPrice)
		if err != nil || !value.IsPositive() || it.Title == "" || it.EasyshipCategory == "" || it.LengthCM <= 0 || it.WidthCM <= 0 || it.HeightCM <= 0 {
			return nil, errEasyship
		}
		item := map[string]any{"description": it.Title, "category": it.EasyshipCategory, "quantity": it.Quantity, "actual_weight": it.WeightGrams, "declared_currency": currency, "declared_customs_value": json.Number(value.String())}
		if it.SKU != "" {
			item["sku"] = it.SKU
		}
		contents = append(contents, item)
		weight += it.WeightGrams * it.Quantity
		length = max(length, it.LengthCM)
		width = max(width, it.WidthCM)
		height += it.HeightCM * float64(it.Quantity)
	}
	p := map[string]any{"total_actual_weight": weight, "items": contents}
	if length > 0 && width > 0 && height > 0 {
		p["box"] = map[string]float64{"length": length, "width": width, "height": height}
	}
	return p, nil
}
func easyUnits() map[string]string { return map[string]string{"weight": "g", "dimensions": "cm"} }

func (e *Easyship) GetRates(ctx context.Context, in RateRequest) ([]Rate, error) {
	if !slices.Contains(easyshipDestinations(), strings.ToUpper(in.FromAddress.CountryCode)) || !slices.Contains(easyshipDestinations(), strings.ToUpper(in.ToAddress.CountryCode)) {
		return nil, errEasyship
	}
	p, err := easyParcel(in.Items, in.CurrencyCode)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"origin_address": easyAddress(in.FromAddress, false), "destination_address": easyAddress(in.ToAddress, false), "parcels": []any{p}, "shipping_settings": map[string]any{"units": easyUnits(), "output_currency": in.CurrencyCode}, "calculate_tax_and_duties": false}
	var response struct {
		Rates []struct {
			Service  struct{ ID, Name string } `json:"courier_service"`
			Currency string
			Charge   *decimal.Decimal `json:"total_charge"`
			Days     int              `json:"max_delivery_time"`
		}
	}
	if err = e.request(ctx, "/rates", payload, &response); err != nil {
		return nil, err
	}
	if response.Rates == nil {
		return nil, errEasyship
	}
	var rates []Rate
	for _, r := range response.Rates {
		if r.Currency != in.CurrencyCode || r.Charge == nil || r.Charge.IsNegative() || r.Charge.GreaterThan(decimal.NewFromInt(100000000)) || r.Service.Name == "" || len(r.Service.Name) > 200 || uuid.Validate(r.Service.ID) != nil {
			continue
		}
		// Legacy unmarked selections belong to the sandbox. Never replay them
		// into a live account when the development store changes modes.
		serviceID := r.Service.ID
		if e.live {
			serviceID = "live:" + serviceID
		}
		rates = append(rates, Rate{CarrierID: serviceID, Carrier: "Easyship", Service: r.Service.Name, Price: *r.Charge, CurrencyCode: r.Currency, EstimatedDays: max(0, r.Days)})
	}
	return rates, nil
}

type easyDraft struct {
	Delivery string `json:"delivery_state"`
	State    string `json:"shipment_state"`
	Label    string `json:"label_state"`
	Pickup   string `json:"pickup_state"`
	ID       string `json:"easyship_shipment_id"`
	Order    struct {
		Number string `json:"platform_order_number"`
	} `json:"order_data"`
}

// LookupOrder only fetches the shipment with this order's stable reference.
func (e *Easyship) LookupOrder(ctx context.Context, orderID, selection string) (StationOrder, error) {
	result, _, err := e.lookup(ctx, orderID, selection)
	return result, err
}

func (e *Easyship) lookup(ctx context.Context, orderID, selection string) (StationOrder, string, error) {
	var result StationOrder
	provider, service, _, err := DecodeSelection(selection)
	service, live := strings.CutPrefix(service, "live:")
	if live != e.live || err != nil || provider != "easyship" || uuid.Validate(service) != nil || uuid.Validate(orderID) != nil {
		return result, "", errEasyship
	}
	ref := "M8-" + orderID
	var existing struct{ Shipments []easyDraft }
	if err = e.request(ctx, "/shipments?platform_order_number="+url.QueryEscape(ref), nil, &existing); err != nil {
		return result, "", err
	}
	if existing.Shipments == nil || len(existing.Shipments) > 1 {
		return result, "", errEasyship
	}
	if len(existing.Shipments) == 1 {
		d := existing.Shipments[0]
		if d.Order.Number != ref || d.ID == "" {
			return result, "", errEasyship
		}
		status := "In Easyship · " + d.deliveryUpdate()
		if d.State != "" {
			status += " · Shipment: " + d.State
		}
		if d.Label != "" {
			status += " · Label: " + d.Label
		}
		if d.Pickup != "" {
			status += " · Pickup: " + d.Pickup
		}
		return StationOrder{ID: d.ID, Number: ref, DeliveryUpdate: d.deliveryUpdate(), Status: strings.ReplaceAll(status, "_", " ")}, service, nil
	}
	return StationOrder{Number: ref, Status: "No matching Easyship shipment found"}, service, nil
}

// ExportOrder runs under the order lock. Check before every creation attempt.
func (e *Easyship) ExportOrder(ctx context.Context, in PaidOrder) (StationOrder, error) {
	if len(in.Items) != len(in.UnitPrices) {
		return StationOrder{}, errEasyship
	}
	result, service, err := e.lookup(ctx, in.OrderID, in.Service)
	if err != nil || result.ID != "" {
		return result, err
	}
	ref := result.Number
	items := slices.Clone(in.Items)
	for i := range items {
		items[i].DeclaredUnitPrice = in.UnitPrices[i].String()
	}
	p, err := easyParcel(items, in.CurrencyCode)
	if err != nil {
		return result, err
	}
	origin := easyAddress(in.FromAddress, true)
	origin["company_name"] = in.FromAddress.Name
	payload := map[string]any{"origin_address": origin, "destination_address": easyAddress(in.ToAddress, true), "parcels": []any{p},
		"order_data":        map[string]string{"platform_name": "Mark8ly", "platform_order_number": ref},
		"shipping_settings": map[string]any{"units": easyUnits(), "buy_label": false}, "courier_settings": map[string]string{"courier_service_id": service}}
	// Space the sandbox lookup and creation. Never replay a shipment POST.
	if strings.HasPrefix(e.token, "sand_") {
		if err = easyshipWait(ctx); err != nil {
			return result, err
		}
	}
	var created struct{ Shipment easyDraft }
	if err = e.request(ctx, "/shipments", payload, &created); err != nil {
		return result, err
	}
	if created.Shipment.ID == "" {
		return result, errEasyship
	}
	return StationOrder{ID: created.Shipment.ID, Number: ref, Status: "Review in Easyship"}, nil
}
