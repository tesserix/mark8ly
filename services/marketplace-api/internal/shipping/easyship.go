package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/go-playground/validator/v10"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/text/language"
)

// Easyship quotes at checkout and creates unpaid shipments for review in Easyship.
type Easyship struct {
	client      *http.Client
	base, token string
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
	return &Easyship{base: host + "/2024-09", token: token, client: &http.Client{Transport: transport, Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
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
	res, err := e.client.Do(req)
	if err != nil {
		return errEasyship
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return ErrCarrierAuthentication
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errEasyship
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, out) != nil {
		return errEasyship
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

func easyParcel(items []ParcelItem) (map[string]any, error) {
	if len(items) == 0 {
		return nil, errEasyship
	}
	weight := 0
	var length, width, height float64
	for _, it := range items {
		if it.Quantity < 1 || it.Quantity > 100000 || it.WeightGrams <= 0 || it.WeightGrams > 10000000 {
			return nil, errEasyship
		}
		weight += it.WeightGrams * it.Quantity
		length = max(length, it.LengthCM)
		width = max(width, it.WidthCM)
		height += it.HeightCM * float64(it.Quantity)
	}
	p := map[string]any{"total_actual_weight": weight}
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
	p, err := easyParcel(in.Items)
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
		rates = append(rates, Rate{CarrierID: r.Service.ID, Carrier: "Easyship", Service: r.Service.Name, Price: *r.Charge, CurrencyCode: r.Currency, EstimatedDays: max(0, r.Days)})
	}
	return rates, nil
}

type easyDraft struct {
	ID    string `json:"easyship_shipment_id"`
	Order struct {
		Number string `json:"platform_order_number"`
	} `json:"order_data"`
}

// ExportOrder runs under the order lock. Look up the stable reference before
// every attempt, including after an ambiguous transport failure.
func (e *Easyship) ExportOrder(ctx context.Context, in PaidOrder) (StationOrder, error) {
	var result StationOrder
	provider, service, _, err := DecodeSelection(in.Service)
	if err != nil || provider != "easyship" || uuid.Validate(service) != nil || uuid.Validate(in.OrderID) != nil || len(in.Items) != len(in.UnitPrices) {
		return result, errEasyship
	}
	ref := "M8-" + in.OrderID
	var existing struct{ Shipments []easyDraft }
	if err = e.request(ctx, "/shipments?platform_order_number="+url.QueryEscape(ref), nil, &existing); err != nil {
		return result, err
	}
	if existing.Shipments == nil || len(existing.Shipments) > 1 {
		return result, errEasyship
	}
	if len(existing.Shipments) == 1 {
		d := existing.Shipments[0]
		if d.Order.Number != ref || d.ID == "" {
			return result, errEasyship
		}
		return StationOrder{ID: d.ID, Number: ref, Status: "Already in Easyship"}, nil
	}
	p, err := easyParcel(in.Items)
	if err != nil {
		return result, err
	}
	var contents []map[string]any
	for i, it := range in.Items {
		if in.UnitPrices[i].IsNegative() {
			return result, errEasyship
		}
		contents = append(contents, map[string]any{"description": it.Title, "sku": it.SKU, "quantity": it.Quantity, "actual_weight": it.WeightGrams, "declared_currency": in.CurrencyCode, "declared_customs_value": json.Number(in.UnitPrices[i].String())})
	}
	p["items"] = contents
	origin := easyAddress(in.FromAddress, true)
	origin["company_name"] = in.FromAddress.Name
	payload := map[string]any{"origin_address": origin, "destination_address": easyAddress(in.ToAddress, true), "parcels": []any{p},
		"order_data":        map[string]string{"platform_name": "Mark8ly", "platform_order_number": ref},
		"shipping_settings": map[string]any{"units": easyUnits(), "buy_label": false}, "courier_settings": map[string]string{"courier_service_id": service}}
	var created struct{ Shipment easyDraft }
	if err = e.request(ctx, "/shipments", payload, &created); err != nil {
		return result, err
	}
	if created.Shipment.ID == "" {
		return result, errEasyship
	}
	return StationOrder{ID: created.Shipment.ID, Number: ref, Status: "Review in Easyship"}, nil
}
