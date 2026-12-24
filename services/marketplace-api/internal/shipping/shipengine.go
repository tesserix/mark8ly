package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ShipStationV2Carrier keeps the shipengine provider ID so existing credentials,
// checkout selections and shipment records continue to resolve.
type ShipStationV2Carrier struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func newShipStationV2Carrier(apiKey string) *ShipStationV2Carrier {
	return &ShipStationV2Carrier{
		apiKey:  apiKey,
		baseURL: "https://api.shipstation.com",
		client: &http.Client{
			Timeout: 30 * time.Second,
			// Never forward API-Key to a redirect target.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *ShipStationV2Carrier) ProviderName() string { return "shipengine" }

// SupportedCountries lists the origins enabled for real ShipStation accounts.
func (c *ShipStationV2Carrier) SupportedCountries() []string {
	return []string{"AU", "CA", "DE", "ES", "FR", "GB", "IE", "IT", "NL", "NZ", "US"}
}

// --- request / response types (private, match ShipStation V2 JSON schema) ---

type seAddress struct {
	Residential   string `json:"address_residential_indicator"`
	Name          string `json:"name"`
	AddressLine1  string `json:"address_line1"`
	AddressLine2  string `json:"address_line2,omitempty"`
	CityLocality  string `json:"city_locality"`
	StateProvince string `json:"state_province"`
	PostalCode    string `json:"postal_code"`
	CountryCode   string `json:"country_code"`
	Phone         string `json:"phone,omitempty"`
	// Email — required by CouriersPlease (and parts of Aramex). Empty
	// string is fine for carriers that don't validate it; ShipStation V2
	// drops it from the wire when the field is omitted via omitempty.
	Email string `json:"email,omitempty"`
}

type sePackage struct {
	Weight     seWeight     `json:"weight"`
	Dimensions seDimensions `json:"dimensions"`
}

type seWeight struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

// seDimensions is required by most carriers ShipStation V2 fronts —
// Australia Post returns 400 / VAL_DIMENSION_MAX without it. We
// default to a reasonable parcel envelope (30 × 20 × 10 cm) until
// per-variant dimensions land on the product model. The defaults
// are well within every carrier's max (≤180 cm / 200 cm).
type seDimensions struct {
	Unit   string  `json:"unit"`
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Default rate-quote package dimensions in centimeters. Used until
// the product model carries per-variant dimensions.
const (
	defaultLengthCM = 30.0
	defaultWidthCM  = 20.0
	defaultHeightCM = 10.0
)

func defaultPackageDimensions() seDimensions {
	return seDimensions{
		Unit:   "centimeter",
		Length: defaultLengthCM,
		Width:  defaultWidthCM,
		Height: defaultHeightCM,
	}
}

// resolvePackageDimensions picks the largest-of-each-axis across items
// that carry per-variant dims, falling back to the default envelope
// when nothing is set. Single-package shipment for now — multi-package
// optimisation is a future enhancement.
func resolvePackageDimensions(items []ParcelItem) seDimensions {
	d := seDimensions{Unit: "centimeter"}
	for _, it := range items {
		if it.LengthCM > d.Length {
			d.Length = it.LengthCM
		}
		if it.WidthCM > d.Width {
			d.Width = it.WidthCM
		}
		if it.HeightCM > d.Height {
			d.Height = it.HeightCM
		}
	}
	if d.Length == 0 {
		d.Length = defaultLengthCM
	}
	if d.Width == 0 {
		d.Width = defaultWidthCM
	}
	if d.Height == 0 {
		d.Height = defaultHeightCM
	}
	return d
}

type seRateRequest struct {
	RateOptions seRateOptions `json:"rate_options"`
	Shipment    seShipment    `json:"shipment"`
}

type seRateOptions struct {
	// Quick quotes do not create draft shipments for abandoned carts.
	RateType string `json:"rate_type"`
	// CarrierIDs is REQUIRED by ShipStation V2 /v2/rates — without it the
	// server responds 400 (`carrier_ids is required`). We auto-fetch
	// from /v2/carriers (the merchant's connected carriers) so the
	// admin form doesn't need a per-carrier picker.
	CarrierIDs []string `json:"carrier_ids"`
}

type seCarriersResponse struct {
	Carriers []struct {
		CarrierID        string `json:"carrier_id"`
		CarrierCode      string `json:"carrier_code"`
		ConnectionStatus string `json:"connection_status"`
		SendRates        *bool  `json:"send_rates"`
		Disabled         bool   `json:"disabled_by_billing_plan"`
	} `json:"carriers"`
}

type seShipment struct {
	ExternalID string `json:"external_shipment_id,omitempty"`
	// ShipmentNumber is the order number ShipStation shows in its Order # column.
	ShipmentNumber string `json:"shipment_number,omitempty"`
	CarrierID      string `json:"carrier_id,omitempty"`
	// ServiceCode is REQUIRED on POST /v2/labels and lives INSIDE the
	// shipment object, not at the root of the body. Putting it at the
	// root caused ShipStation V2 to fail validation with
	// `field_value_required: 'service_code' must not be empty.` even
	// though we did pass a valid code in the request — they just looked
	// for it in the wrong place. Empty on rate-quote bodies (where it
	// is omitted by `omitempty`) so /v2/rates still works.
	ServiceCode string `json:"service_code,omitempty"`
	// ShipDate is the preferred pickup date in YYYY-MM-DD form. Aramex AU
	// (and most non-postal carriers) reject same-day pickup outside their
	// service window — without an explicit date ShipStation V2 sends "today"
	// and the carrier replies "preferred pickup date is not available".
	// We always send the next business day to dodge weekends + after-hours.
	// Empty on rate-quote bodies (omitempty) so /v2/rates is unchanged.
	ShipDate string      `json:"ship_date,omitempty"`
	ShipFrom seAddress   `json:"ship_from"`
	ShipTo   seAddress   `json:"ship_to"`
	Packages []sePackage `json:"packages"`
}

type seRateResponse struct {
	RateResponse struct {
		Rates []seRate `json:"rates"`
	} `json:"rate_response"`
}

type seMoney struct {
	Currency string           `json:"currency"`
	Amount   *decimal.Decimal `json:"amount"`
}

type seRate struct {
	CarrierID          string   `json:"carrier_id"`
	ServiceCode        string   `json:"service_code"`
	CarrierCode        string   `json:"carrier_code"`
	ValidationStatus   string   `json:"validation_status"`
	ShippingAmount     seMoney  `json:"shipping_amount"`
	InsuranceAmount    *seMoney `json:"insurance_amount"`
	ConfirmationAmount *seMoney `json:"confirmation_amount"`
	OtherAmount        *seMoney `json:"other_amount"`
	DeliveryDays       int      `json:"delivery_days"`
	EstimatedDelivery  string   `json:"estimated_delivery_date"`
	CarrierName        string   `json:"carrier_friendly_name"`
	ServiceType        string   `json:"service_type"`
}

// days is delivery_days, or the business days until estimated_delivery_date
// when the carrier sends only a date (most AU carriers).
func (r seRate) days(now time.Time) int {
	if r.DeliveryDays > 0 {
		return r.DeliveryDays
	}
	eta, err := time.Parse(time.RFC3339, r.EstimatedDelivery)
	if err != nil {
		return 0
	}
	n := 0
	for d := now.UTC().Truncate(24 * time.Hour); d.Before(eta.UTC().Truncate(24 * time.Hour)); {
		d = d.AddDate(0, 0, 1)
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n++
		}
	}
	return n
}

// name is "CouriersPlease · Parcel" for the buyer; empty when ShipStation sends neither.
func (r seRate) name() string {
	parts := make([]string, 0, 2)
	for _, p := range []string{r.CarrierName, r.ServiceType} {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

// CarrierRejection is a refused request with the carrier's own reason, safe to
// show the merchant. Nothing was bought when a label request is refused.
type CarrierRejection struct{ Reason string }

func (e *CarrierRejection) Error() string { return "carrier refused the request: " + e.Reason }

// seRejection reads ShipStation's errors[].message from a refused response.
func seRejection(resp *http.Response) error {
	var body struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&body)
	msgs := make([]string, 0, len(body.Errors))
	for _, e := range body.Errors {
		if m := strings.Join(strings.Fields(e.Message), " "); m != "" && !slices.Contains(msgs, m) {
			msgs = append(msgs, m)
		}
	}
	reason := strings.Join(msgs, " ")
	if reason == "" {
		return fmt.Errorf("shipstation: request rejected (HTTP %d)", resp.StatusCode)
	}
	if r := []rune(reason); len(r) > 300 {
		reason = string(r[:300]) + "…"
	}
	return &CarrierRejection{Reason: reason}
}

// V2 quotes separate the base postage from fees. rate_details itemizes
// the same charges and must never be added a second time.
func (r seRate) total() (decimal.Decimal, bool) {
	base := r.ShippingAmount
	if base.Amount == nil || base.Amount.IsNegative() || len(base.Currency) != 3 {
		return decimal.Zero, false
	}
	total := *base.Amount
	for _, fee := range []*seMoney{r.InsuranceAmount, r.ConfirmationAmount, r.OtherAmount} {
		if fee == nil {
			continue
		}
		if fee.Amount == nil || fee.Amount.IsNegative() || !strings.EqualFold(fee.Currency, base.Currency) {
			return decimal.Zero, false
		}
		total = total.Add(*fee.Amount)
	}
	return total, true
}

type seLabelRequest struct {
	LabelFormat       string     `json:"label_format"`
	LabelDownloadType string     `json:"label_download_type"`
	Shipment          seShipment `json:"shipment"`
}

type seLabelResponse struct {
	Status         string `json:"status"`
	LabelID        string `json:"label_id"`
	TrackingNumber string `json:"tracking_number"`
	LabelDownload  struct {
		PDF string `json:"pdf"`
	} `json:"label_download"`
	CarrierCode string `json:"carrier_code"`
	ServiceCode string `json:"service_code"`
}

type seTrackingResponse struct {
	TrackingNumber    string    `json:"tracking_number"`
	StatusCode        string    `json:"status_code"`
	StatusDescription string    `json:"status_description"`
	Events            []seEvent `json:"events"`
}

type seEvent struct {
	Description   string    `json:"description"`
	CityLocality  string    `json:"city_locality"`
	StateProvince string    `json:"state_province"`
	OccurredAt    time.Time `json:"occurred_at"`
	StatusCode    string    `json:"status_code"`
}

// --- Carrier interface methods ---

func (c *ShipStationV2Carrier) GetRates(ctx context.Context, in RateRequest) ([]Rate, error) {
	totalWeightGrams := 0
	for _, item := range in.Items {
		totalWeightGrams += item.WeightGrams * item.Quantity
	}

	carrierIDs, err := c.fetchCarrierIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("shipstation: get rates: %w", err)
	}
	if len(carrierIDs) == 0 {
		return nil, fmt.Errorf(
			"shipstation: get rates: connect a carrier that offers rates in ShipStation before quoting shipping",
		)
	}

	body := seRateRequest{
		RateOptions: seRateOptions{CarrierIDs: carrierIDs, RateType: "quick"},
		Shipment: seShipment{
			ShipFrom: toSEAddress(in.FromAddress),
			ShipTo:   toSEAddress(in.ToAddress),
			Packages: []sePackage{
				{
					Weight:     seWeight{Value: float64(totalWeightGrams) / 1000.0, Unit: "kilogram"},
					Dimensions: resolvePackageDimensions(in.Items),
				},
			},
		},
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/v2/rates", body)
	if err != nil {
		return nil, fmt.Errorf("shipstation: get rates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("shipstation: rate request rejected (HTTP %d)", resp.StatusCode)
	}

	var rr seRateResponse
	if err := json.NewDecoder(resp.Body).Decode(&rr); err != nil {
		return nil, fmt.Errorf("shipstation: get rates: decode: %w", err)
	}

	rates := make([]Rate, 0, len(rr.RateResponse.Rates))
	for _, r := range rr.RateResponse.Rates {
		if r.ValidationStatus == "invalid" || r.ServiceCode == "" || !slices.Contains(carrierIDs, r.CarrierID) {
			continue
		}
		price, ok := r.total()
		if !ok {
			continue
		}
		rates = append(rates, Rate{
			Service:       r.ServiceCode,
			CarrierID:     r.CarrierID,
			Carrier:       r.CarrierCode,
			Price:         price,
			CurrencyCode:  strings.ToUpper(r.ShippingAmount.Currency),
			EstimatedDays: r.days(time.Now()),
			Name:          r.name(),
		})
	}
	if len(rates) == 0 {
		return nil, fmt.Errorf("shipstation: no usable rates for this route")
	}
	return rates, nil
}

func (c *ShipStationV2Carrier) CreateShipment(ctx context.Context, in ShipmentRequest) (*Shipment, error) {
	connection, carrierID, service, err := DecodeSelection(in.Service)
	if err != nil {
		return nil, err
	}
	if connection != "" {
		if AdapterProvider(connection) != "shipengine" || carrierID == "" {
			return nil, fmt.Errorf("shipstation: invalid selected connection")
		}
		ids, readErr := c.fetchCarrierIDs(ctx)
		if readErr != nil {
			return nil, fmt.Errorf("shipstation: selected carrier unavailable: %w", readErr)
		}
		if !slices.Contains(ids, carrierID) {
			return nil, fmt.Errorf("shipstation: selected carrier not connected")
		}
	}
	in.Service = service

	totalWeightGrams := 0
	for _, item := range in.Items {
		totalWeightGrams += item.WeightGrams * item.Quantity
	}

	body := seLabelRequest{LabelFormat: "pdf", LabelDownloadType: "url",
		Shipment: seShipment{
			ExternalID:     in.OrderID,
			ShipmentNumber: in.OrderNumber,
			CarrierID:      carrierID,
			ServiceCode:    in.Service,
			ShipDate:       nextBusinessDay(time.Now().UTC()).Format("2006-01-02"),
			ShipFrom:       toSEAddress(in.FromAddress),
			ShipTo:         toSEAddress(in.ToAddress),
			Packages: []sePackage{
				{
					Weight:     seWeight{Value: float64(totalWeightGrams) / 1000.0, Unit: "kilogram"},
					Dimensions: resolvePackageDimensions(in.Items),
				},
			},
		},
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/v2/labels", body)
	if err != nil {
		return nil, fmt.Errorf("shipstation: create shipment: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, seRejection(resp)
		}
		return nil, fmt.Errorf("shipstation: label request rejected (HTTP %d)", resp.StatusCode)
	}

	var lr seLabelResponse
	if err := json.NewDecoder(resp.Body).Decode(&lr); err != nil {
		return nil, fmt.Errorf("shipstation: create shipment: decode: %w", err)
	}

	if err := lr.validate(); err != nil {
		return nil, err
	}
	return &Shipment{
		ProviderShipmentID: lr.LabelID,
		TrackingNumber:     lr.TrackingNumber,
		LabelURL:           lr.LabelDownload.PDF,
		Carrier:            lr.CarrierCode,
		Service:            lr.ServiceCode,
	}, nil
}

func (c *ShipStationV2Carrier) GetTracking(ctx context.Context, trackingNumber string) (*Tracking, error) {
	labelID, err := c.labelIDForTracking(ctx, trackingNumber)
	if err != nil {
		return nil, fmt.Errorf("shipstation: get tracking: %w", err)
	}
	path := "/v2/labels/" + url.PathEscape(labelID) + "/track"

	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("shipstation: get tracking: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("shipstation: get tracking: unexpected status %d", resp.StatusCode)
	}

	var tr seTrackingResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("shipstation: get tracking: decode: %w", err)
	}

	events := make([]TrackingEvent, 0, len(tr.Events))
	for _, e := range tr.Events {
		location := e.CityLocality
		if e.StateProvince != "" {
			location += ", " + e.StateProvince
		}
		events = append(events, TrackingEvent{
			Status:      e.StatusCode,
			Description: e.Description,
			Location:    location,
			Timestamp:   e.OccurredAt,
		})
	}

	return &Tracking{
		TrackingNumber: tr.TrackingNumber,
		Status:         mapSETrackingStatus(tr),
		Events:         events,
	}, nil
}

// CancelShipment checks the approval flag because a refused void also returns HTTP 200.
func (c *ShipStationV2Carrier) CancelShipment(ctx context.Context, trackingNumber string) error {
	if strings.TrimSpace(trackingNumber) == "" {
		return fmt.Errorf("shipstation: cancel shipment: tracking number is required")
	}
	labelID, err := c.labelIDForTracking(ctx, trackingNumber)
	if err != nil {
		return err
	}

	path := fmt.Sprintf("/v2/labels/%s/void", url.PathEscape(labelID))
	resp, err := c.doJSON(ctx, http.MethodPut, path, nil)
	if err != nil {
		return fmt.Errorf("shipstation: cancel shipment: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("shipstation: void rejected (HTTP %d)", resp.StatusCode)
	}

	var vr struct {
		Approved bool   `json:"approved"`
		Message  string `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&vr); err != nil {
		return fmt.Errorf("shipstation: cancel shipment: decode void response: %w", err)
	}
	if !vr.Approved {
		msg := strings.TrimSpace(vr.Message)
		if msg == "" {
			msg = "the carrier refused the void"
		}
		return fmt.Errorf("shipstation: cancel shipment: %s", msg)
	}
	return nil
}

// The Carrier interface supplies a tracking number. Require one exact match
// before using a label ID for tracking, returns or voids.
func (c *ShipStationV2Carrier) labelIDForTracking(ctx context.Context, trackingNumber string) (string, error) {
	if strings.TrimSpace(trackingNumber) == "" {
		return "", fmt.Errorf("shipstation: tracking number required")
	}
	path := "/v2/labels?tracking_number=" + url.QueryEscape(trackingNumber)
	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", fmt.Errorf("shipstation: resolve label: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("shipstation: label lookup rejected (HTTP %d)", resp.StatusCode)
	}
	var result struct {
		Total  int               `json:"total"`
		Labels []seLabelResponse `json:"labels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("shipstation: decode label lookup: %w", err)
	}
	if len(result.Labels) != 1 || result.Total > 1 || result.Labels[0].TrackingNumber != trackingNumber {
		return "", fmt.Errorf("shipstation: no unique label matches this tracking number")
	}
	id := result.Labels[0].LabelID
	if !strings.HasPrefix(id, "se-") || len(id) <= 3 || strings.ContainsAny(id, "/\\?#") {
		return "", fmt.Errorf("shipstation: invalid label ID")
	}
	return id, nil
}

// CreateReverseShipment creates a ShipStation V2 return label for a delivered
// shipment, using the return-from-label endpoint
// (POST /v2/labels/{label_id}/return). ShipStation V2 reverses the ship_from /
// ship_to addresses and reuses the original carrier + service automatically, so
// we only need the original label — resolved from the forward tracking number.
//
// NOTE: ShipStation V2 returns are DOMESTIC ONLY and not every carrier/service
// supports them; an unsupported route surfaces as a clean error the executor
// records as `failed` (a manual notice). Gated behind REVERSE_PICKUP_ENABLED at
// the executor.
func (c *ShipStationV2Carrier) CreateReverseShipment(ctx context.Context, in ReverseShipmentRequest) (*Shipment, error) {
	if strings.TrimSpace(in.OriginalTrackingNumber) == "" {
		return nil, fmt.Errorf("shipstation: reverse shipment: original tracking number is required")
	}
	labelID, err := c.labelIDForTracking(ctx, in.OriginalTrackingNumber)
	if err != nil {
		return nil, err
	}

	// charge_event carrier_default defers to the carrier's standard billing
	// behaviour, matching how the forward label is charged.
	body := map[string]string{"charge_event": "carrier_default"}
	path := fmt.Sprintf("/v2/labels/%s/return", url.PathEscape(labelID))
	resp, err := c.doJSON(ctx, http.MethodPost, path, body)
	if err != nil {
		return nil, fmt.Errorf("shipstation: reverse shipment: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("shipstation: return label rejected (HTTP %d)", resp.StatusCode)
	}

	var lr seLabelResponse
	if err := json.NewDecoder(resp.Body).Decode(&lr); err != nil {
		return nil, fmt.Errorf("shipstation: reverse shipment: decode: %w", err)
	}
	if err := lr.validate(); err != nil {
		return nil, err
	}
	return &Shipment{
		ProviderShipmentID: lr.LabelID,
		TrackingNumber:     lr.TrackingNumber,
		LabelURL:           lr.LabelDownload.PDF,
		Carrier:            "shipengine",
		Service:            "return",
	}, nil
}

func (lr seLabelResponse) validate() error {
	if lr.Status != "completed" || lr.LabelID == "" || strings.TrimSpace(lr.TrackingNumber) == "" {
		return fmt.Errorf("shipstation: label completion unconfirmed, check ShipStation before retrying")
	}
	return nil
}

// --- helpers ---

// Rates require the connected carrier IDs that can quote this shipment.
func (c *ShipStationV2Carrier) fetchCarrierIDs(ctx context.Context) ([]string, error) {
	resp, err := c.doJSON(ctx, http.MethodGet, "/v2/carriers", nil)
	if err != nil {
		return nil, fmt.Errorf("list carriers: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("list carriers: request rejected (HTTP %d)", resp.StatusCode)
	}
	var body seCarriersResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("list carriers: decode: %w", err)
	}

	ids := make([]string, 0, len(body.Carriers))
	for _, ca := range body.Carriers {
		if ca.Disabled || ca.CarrierID == "" || ca.ConnectionStatus == "pending_approval" || (ca.SendRates != nil && !*ca.SendRates) {
			continue
		}
		ids = append(ids, ca.CarrierID)
	}
	return ids, nil
}

func (c *ShipStationV2Carrier) doJSON(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("API-Key", c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		defer resp.Body.Close()
		// V2 also uses 401 for account entitlements. Never forward the raw response.
		var denied struct {
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&denied) == nil {
			for _, detail := range denied.Errors {
				if strings.Contains(strings.ToLower(detail.Message), "upgrade your billing plan") {
					return nil, ErrStationPlan
				}
			}
		}
		return nil, ErrCarrierAuthentication
	}
	return resp, nil
}

// nextBusinessDay returns the next Mon–Fri date strictly *after or
// equal to* today. Saturday → +2 days (Mon), Sunday → +1 day (Mon),
// any weekday → unchanged. Saves us from Aramex / FedEx / UPS rejecting
// "preferred pickup date is not available" on weekend label-creation.
// Conservatively uses UTC — close enough for "what's a weekday" since
// no timezone shifts the day-of-week by more than 24h.
func nextBusinessDay(t time.Time) time.Time {
	switch t.Weekday() {
	case time.Saturday:
		return t.AddDate(0, 0, 2)
	case time.Sunday:
		return t.AddDate(0, 0, 1)
	default:
		return t
	}
}

func toSEAddress(a Address) seAddress {
	city := a.City
	region := a.Region
	country := strings.ToUpper(strings.TrimSpace(a.CountryCode))
	// Australia Post (and a few other ShipStation V2 carriers) match the
	// city against an internal suburb table that's case-sensitive on
	// AU addresses — "Sydney" returns PSC_PC_NF, "SYDNEY" works.
	// Cheap-but-correct normalisation: uppercase the city for AU.
	if country == "AU" {
		city = strings.ToUpper(strings.TrimSpace(city))
		region = strings.ToUpper(strings.TrimSpace(region))
	}
	return seAddress{Residential: "unknown",
		Name:          ensureFirstLastName(a.Name),
		AddressLine1:  a.Line1,
		AddressLine2:  a.Line2,
		CityLocality:  city,
		StateProvince: region,
		PostalCode:    a.PostalCode,
		CountryCode:   country,
		Phone:         a.Phone,
		Email:         a.Email,
	}
}

// ensureFirstLastName guarantees the name string has at least two
// whitespace-separated tokens. CouriersPlease (and a few other
// ShipStation V2 carriers) require a separate "last name" and reject the
// label with "Please enter value contact/pickup/destination last name"
// when only one token is present. We duplicate the single token so the
// printed label still reads the original name, just twice — better
// than dead-ending the merchant with a label that won't generate.
//
// Doesn't touch already-multi-token names. The proper fix is to
// require first+last name at checkout/warehouse-settings input time;
// this padding is the defensive last line so existing data still works.
func ensureFirstLastName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, " ") {
		return trimmed
	}
	return trimmed + " " + trimmed
}

func mapSETrackingStatus(tr seTrackingResponse) string {
	if tr.StatusCode == "NY" || tr.StatusCode == "AC" || tr.StatusCode == "UN" {
		return "pending"
	}
	if tr.StatusCode == "IT" {
		if strings.Contains(strings.ToLower(tr.StatusDescription), "out for delivery") {
			return "out_for_delivery"
		}
		if len(tr.Events) > 0 && strings.Contains(strings.ToLower(tr.Events[0].Description), "out for delivery") {
			return "out_for_delivery"
		}
	}
	return mapSEStatus(tr.StatusCode)
}

func mapSEStatus(code string) string {
	switch code {
	case "DE":
		return "delivered"
	case "EX", "AT":
		return "exception"
	default:
		return "in_transit"
	}
}
