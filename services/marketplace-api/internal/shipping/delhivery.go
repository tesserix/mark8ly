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
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ErrPickupAlreadyScheduled is returned by SchedulePickup when
// Delhivery rejects the request because an equivalent pickup already
// exists for the (warehouse, date) pair. Callers treat this as a
// non-fatal signal — the pickup was already booked, by us or by a
// previous retry — and proceed as if success. This mirrors
// gorm.ErrRecordNotFound in shape: compare with errors.Is.
var ErrPickupAlreadyScheduled = errors.New("delhivery: pickup already scheduled for this warehouse + date")

const (
	delhiveryLiveURL    = "https://track.delhivery.com"
	delhiverySandboxURL = "https://staging-express.delhivery.com"
)

// DelhiveryCarrier implements Carrier for the Delhivery API (India domestic).
type DelhiveryCarrier struct {
	managed bool
	apiKey  string
	mode    string
	baseURL string
	client  *http.Client
}

// NewDelhiveryCarrier constructs a Delhivery carrier instance.
//
// Note: Delhivery's "staging-express" host rejects all tokens (tested
// 2026-04-14 — returns `<detail>Invalid token</detail>`), so we use the
// production host for both modes. The `mode` is still carried through
// so downstream shipment creation can flag pickups as test shipments,
// but rate calculation has no meaningful sandbox.
func NewDelhiveryCarrier(apiKey, mode string) *DelhiveryCarrier {
	base := delhiveryLiveURL
	_ = delhiverySandboxURL // retained for documentation; see note above
	return &DelhiveryCarrier{
		apiKey:  apiKey,
		mode:    mode,
		baseURL: base,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *DelhiveryCarrier) ProviderName() string { return "delhivery" }

func (c *DelhiveryCarrier) SupportedCountries() []string {
	return []string{"IN"}
}

// --- request / response types (private, match Delhivery JSON schema) ---

type dlRateRequest struct {
	OriginPin string  `json:"o_pin"`
	DestPin   string  `json:"d_pin"`
	WeightKg  float64 `json:"cgm"`
	Mode      string  `json:"md"` // "S" for surface, "E" for express
	Service   string  `json:"ss"` // e.g. "Delhivery"
	PayType   string  `json:"pt"` // "Pre-paid" or "COD"
}

type dlRateResponse struct {
	TotalAmount float64 `json:"total_amount"`
	ETD         string  `json:"etd"` // e.g. "3-5 days"
}

type dlCreateRequest struct {
	Format     string `json:"format"`
	Data       string `json:"data"`
	PickupTime string `json:"pickup_time,omitempty"`
}

type dlShipmentData struct {
	Shipments      []dlShipmentEntry `json:"shipments"`
	PickupLocation struct {
		Name     string `json:"name"`
		AddLine1 string `json:"add"`
		City     string `json:"city"`
		PinCode  string `json:"pin_code"`
		Country  string `json:"country"`
		Phone    string `json:"phone"`
		State    string `json:"state"`
	} `json:"pickup_location"`
}

type dlShipmentEntry struct {
	Name        string  `json:"name"`
	Add         string  `json:"add"`
	City        string  `json:"city"`
	Pin         string  `json:"pin"`
	State       string  `json:"state"`
	Country     string  `json:"country"`
	Phone       string  `json:"phone"`
	OrderID     string  `json:"order"`
	PaymentMode string  `json:"payment_mode"`
	ProductDesc string  `json:"products_desc"`
	Weight      float64 `json:"weight"` // grams
	TotalAmount float64 `json:"total_amount"`
	// Reverse-pickup only (payment_mode:"Pickup"). Omitted on forward shipments.
	ReturnName    string `json:"return_name,omitempty"`
	ReturnAdd     string `json:"return_add,omitempty"`
	ReturnPin     string `json:"return_pin,omitempty"`
	ReturnCity    string `json:"return_city,omitempty"`
	ReturnState   string `json:"return_state,omitempty"`
	ReturnCountry string `json:"return_country,omitempty"`
	ReturnPhone   string `json:"return_phone,omitempty"`
}

// dlCreateResponse mirrors Delhivery's /api/cmu/create.json response.
// Two schema details that have bitten this code before:
//
//  1. There is NO top-level `success` boolean. Success is per-package
//     via Packages[i].Status ("Success" / "Fail") and a non-empty
//     Waybill. An earlier version read `success` and silently treated
//     every response as a failure because the field didn't exist.
//  2. Remarks is an ARRAY of strings, not a single string. Declaring
//     it as `string` here caused every live create to fail decode with
//     "cannot unmarshal array into Go struct field .packages.remarks
//     of type string" — masking whatever reason Delhivery actually
//     returned (serviceability, invalid warehouse, bad token, etc.).
type dlCreateResponse struct {
	UploadWBN string      `json:"upload_wbn"`
	Packages  []dlPackage `json:"packages"`
	// Rmk carries the failure reason when Delhivery rejects the request
	// outright and returns NO packages at all — e.g.
	// {"rmk":"ClientWarehouse matching query does not exist.","packages":[]}.
	// Without parsing it the only signal left is an empty slice, and the
	// operator gets a raw body dump instead of the actual reason.
	Rmk   string `json:"rmk"`
	Error bool   `json:"error"`
}

type dlPackage struct {
	Waybill     string   `json:"waybill"`
	Refnum      string   `json:"refnum"`
	Status      string   `json:"status"`
	Remarks     []string `json:"remarks"`
	Serviceable bool     `json:"serviceable"`
	SortCode    *string  `json:"sort_code"`
	Payment     string   `json:"payment"`
}

type dlTrackingResponse struct {
	ShipmentData []struct {
		Shipment struct {
			Status struct {
				Status     string `json:"Status"`
				StatusType string `json:"StatusType"`
			} `json:"Status"`
			Scans []struct {
				ScanDetail struct {
					ScanType        string `json:"ScanType"`
					Instructions    string `json:"Instructions"`
					ScannedLocation string `json:"ScannedLocation"`
					ScanDateTime    string `json:"ScanDateTime"`
				} `json:"ScanDetail"`
			} `json:"Scans"`
		} `json:"Shipment"`
	} `json:"ShipmentData"`
}

// --- Carrier interface methods ---

func (c *DelhiveryCarrier) GetRates(ctx context.Context, in RateRequest) ([]Rate, error) {
	// Delhivery prices a missing or malformed PIN at ₹0 instead of
	// refusing it, which showed buyers free shipping on an address the
	// merchant cannot ship to.
	if !indiaPIN.MatchString(strings.TrimSpace(in.ToAddress.PostalCode)) {
		return nil, fmt.Errorf("delhivery: get rates: enter a valid 6-digit PIN code")
	}
	totalWeightGrams := 0
	for _, item := range in.Items {
		totalWeightGrams += item.WeightGrams * item.Quantity
	}

	// Delhivery /kinko/v1/invoice/charges query params:
	//   md    — mode: "S" (Surface, cheaper) or "E" (Express). Required.
	//   ss    — status: DTO/RTO/Delivered. Required; "Delivered" is the
	//           standard value for forward rate calculation.
	//   cgm   — chargeable weight in grams. Required.
	//   o_pin — origin pincode. Required.
	//   d_pin — destination pincode. Required.
	//   pt    — payment type: "Pre-paid" or "COD". Required.
	// Previously md/ss were being mis-populated with postal codes, which
	// made Delhivery return 400 ("md is mandatory field … can be E,S" /
	// "ss is mandatory field … DTO,RTO,Delivered") and blocked every
	// rate call, bubbling as HTTP 500 on /api/checkout/shipping-rates.
	params := url.Values{
		"md":    {"S"},
		"ss":    {"Delivered"},
		"cgm":   {fmt.Sprintf("%d", totalWeightGrams)},
		"o_pin": {in.FromAddress.PostalCode},
		"d_pin": {strings.TrimSpace(in.ToAddress.PostalCode)},
		"pt":    {"Pre-paid"},
	}

	path := "/api/kinko/v1/invoice/charges/.json?" + params.Encode()
	resp, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("delhivery: get rates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("delhivery: get rates: unexpected status %d", resp.StatusCode)
	}

	var rateSlice []dlRateResponse
	if err := json.NewDecoder(resp.Body).Decode(&rateSlice); err != nil {
		return nil, fmt.Errorf("delhivery: get rates: decode: %w", err)
	}

	rates := make([]Rate, 0, len(rateSlice))
	for _, r := range rateSlice {
		if r.TotalAmount <= 0 {
			continue // Delhivery's "no price" answer, never a real free rate
		}
		rates = append(rates, Rate{
			Service:       "standard",
			Carrier:       "delhivery",
			Price:         decimal.NewFromFloat(r.TotalAmount),
			CurrencyCode:  "INR",
			EstimatedDays: parseDelhiveryETD(r.ETD),
		})
	}
	return rates, nil
}

func (c *DelhiveryCarrier) CreateShipment(ctx context.Context, in ShipmentRequest) (*Shipment, error) {
	connection, _, service, selectionErr := DecodeSelection(in.Service)
	if selectionErr != nil {
		return nil, selectionErr
	}
	if connection != "" && AdapterProvider(connection) != "delhivery" {
		return nil, fmt.Errorf("delhivery: invalid selected connection")
	}
	in.Service = service

	if c.managed {
		if err := c.UpsertWarehouse(ctx, Warehouse{Name: in.FromAddress.Name, RegisteredName: in.FromAddress.Name, Address: strings.TrimSpace(in.FromAddress.Line1 + " " + in.FromAddress.Line2), City: in.FromAddress.City, Region: in.FromAddress.Region, PinCode: in.FromAddress.PostalCode, CountryCode: in.FromAddress.CountryCode, Phone: in.FromAddress.Phone, Email: in.FromAddress.Email}); err != nil {
			return nil, fmt.Errorf("delhivery: managed warehouse registration failed: %w", err)
		}
	}

	totalWeightGrams := 0
	for _, item := range in.Items {
		totalWeightGrams += item.WeightGrams * item.Quantity
	}

	// Declared value of the parcel (Delhivery's total_amount); without it
	// every shipment was recorded at ₹0.
	totalAmount := decimal.Zero
	for _, item := range in.Items {
		if p, err := decimal.NewFromString(item.DeclaredUnitPrice); err == nil {
			totalAmount = totalAmount.Add(p.Mul(decimal.NewFromInt(int64(item.Quantity))))
		}
	}
	declared, _ := totalAmount.Float64()

	productDesc := ""
	for i, item := range in.Items {
		if i > 0 {
			productDesc += ", "
		}
		productDesc += item.Title
	}

	shipmentData := dlShipmentData{}
	shipmentData.PickupLocation.Name = in.FromAddress.Name
	shipmentData.PickupLocation.AddLine1 = in.FromAddress.Line1
	shipmentData.PickupLocation.City = in.FromAddress.City
	shipmentData.PickupLocation.PinCode = in.FromAddress.PostalCode
	shipmentData.PickupLocation.Country = in.FromAddress.CountryCode
	shipmentData.PickupLocation.Phone = in.FromAddress.Phone
	shipmentData.PickupLocation.State = in.FromAddress.Region
	shipmentData.Shipments = []dlShipmentEntry{
		{
			Name:        in.ToAddress.Name,
			Add:         in.ToAddress.Line1,
			City:        in.ToAddress.City,
			Pin:         in.ToAddress.PostalCode,
			State:       in.ToAddress.Region,
			Country:     in.ToAddress.CountryCode,
			Phone:       in.ToAddress.Phone,
			OrderID:     in.OrderID,
			PaymentMode: "Prepaid",
			ProductDesc: productDesc,
			Weight:      float64(totalWeightGrams),
			TotalAmount: declared,
		},
	}

	dataJSON, err := json.Marshal(shipmentData)
	if err != nil {
		return nil, fmt.Errorf("delhivery: create shipment: marshal data: %w", err)
	}

	form := url.Values{
		"format": {"json"},
		"data":   {string(dataJSON)},
	}

	resp, err := c.doForm(ctx, "/api/cmu/create.json", form)
	if err != nil {
		return nil, fmt.Errorf("delhivery: create shipment: %w", err)
	}
	defer resp.Body.Close()
	return c.parseDelhiveryCreateResponse(resp, in.FromAddress.Name, in.FromAddress.PostalCode, in.ToAddress.PostalCode)
}

// parseDelhiveryCreateResponse turns a /api/cmu/create.json HTTP response into
// a Shipment or a classified error. Shared by forward CreateShipment and
// reverse CreateReverseShipment — both use the identical response schema.
func (c *DelhiveryCarrier) parseDelhiveryCreateResponse(resp *http.Response, warehouseName, fromPin, toPin string) (*Shipment, error) {
	// Read the raw body so we can include the provider's error text in
	// our error message — otherwise the operator sees a generic
	// "API returned failure" and has no way to self-serve.
	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("delhivery: create shipment: read body: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("delhivery: create shipment: status=%d body=%s",
			resp.StatusCode, truncate(string(bodyBytes), 400))
	}

	var cr dlCreateResponse
	if err := json.Unmarshal(bodyBytes, &cr); err != nil {
		return nil, fmt.Errorf("delhivery: create shipment: decode: %w (body=%s)",
			err, truncate(string(bodyBytes), 400))
	}
	if len(cr.Packages) == 0 {
		// Delhivery reports a whole-request rejection as a top-level rmk with
		// packages:[] — the "ClientWarehouse matching query does not exist"
		// case lands here. Route it through the classifier so the operator
		// gets the remediation rather than a truncated body dump; the
		// classifier's warehouse branch existed but was unreachable, because
		// this early return sits above the per-package one.
		if remark := strings.TrimSpace(cr.Rmk); remark != "" {
			return nil, classifyDelhiveryCreateError(remark, warehouseName, fromPin, toPin, false)
		}
		return nil, fmt.Errorf("delhivery: create shipment: empty packages (body=%s)",
			truncate(string(bodyBytes), 400))
	}
	pkg := cr.Packages[0]
	// Delhivery signals failure two ways:
	//   - pkg.Status == "Fail" (string, case-insensitive in practice), OR
	//   - pkg.Waybill == ""    (success always includes a non-empty waybill).
	// We also flag pkg.Serviceable == false up-front since it has the
	// most specific remediation.
	if strings.EqualFold(pkg.Status, "Fail") || pkg.Waybill == "" {
		remark := joinRemarks(pkg.Remarks)
		return nil, classifyDelhiveryCreateError(remark, warehouseName, fromPin, toPin, pkg.Serviceable)
	}

	return &Shipment{
		ProviderShipmentID: pkg.Waybill,
		TrackingNumber:     pkg.Waybill,
		Carrier:            "delhivery",
		Service:            "standard",
	}, nil
}

// CreateReverseShipment creates a Delhivery reverse (return) pickup, reusing
// /api/cmu/create.json with payment_mode:"Pickup". The consignee fields carry
// the customer (PickupFrom) — where Delhivery collects — and the return_* keys
// carry the warehouse (ReturnTo) — where the parcel is returned. Delhivery
// auto-schedules the reverse leg, so no separate pickup request is needed.
//
// NOTE (unverified): the exact return_country format and default parcel weight
// are doc-derived, not verified against a live delivered shipment. Gated behind
// REVERSE_PICKUP_ENABLED at the executor.
func (c *DelhiveryCarrier) CreateReverseShipment(ctx context.Context, in ReverseShipmentRequest) (*Shipment, error) {
	totalWeightGrams := 0
	for _, item := range in.Items {
		totalWeightGrams += item.WeightGrams * item.Quantity
	}
	if totalWeightGrams == 0 {
		totalWeightGrams = 500 // Delhivery rejects zero weight; same fallback as forward.
	}
	productDesc := "Return"

	shipmentData := dlShipmentData{}
	shipmentData.PickupLocation.Name = in.WarehouseName
	shipmentData.PickupLocation.AddLine1 = in.ReturnTo.Line1
	shipmentData.PickupLocation.City = in.ReturnTo.City
	shipmentData.PickupLocation.PinCode = in.ReturnTo.PostalCode
	shipmentData.PickupLocation.Country = in.ReturnTo.CountryCode
	shipmentData.PickupLocation.Phone = in.ReturnTo.Phone
	shipmentData.PickupLocation.State = in.ReturnTo.Region
	shipmentData.Shipments = []dlShipmentEntry{
		{
			Name:          in.PickupFrom.Name,
			Add:           in.PickupFrom.Line1,
			City:          in.PickupFrom.City,
			Pin:           in.PickupFrom.PostalCode,
			State:         in.PickupFrom.Region,
			Country:       in.PickupFrom.CountryCode,
			Phone:         in.PickupFrom.Phone,
			OrderID:       in.OrderID,
			PaymentMode:   "Pickup",
			ProductDesc:   productDesc,
			Weight:        float64(totalWeightGrams),
			ReturnName:    firstNonEmpty(in.ReturnTo.Name, in.WarehouseName),
			ReturnAdd:     in.ReturnTo.Line1,
			ReturnPin:     in.ReturnTo.PostalCode,
			ReturnCity:    in.ReturnTo.City,
			ReturnState:   in.ReturnTo.Region,
			ReturnCountry: delhiveryCountryName(in.ReturnTo.CountryCode),
			ReturnPhone:   in.ReturnTo.Phone,
		},
	}

	dataJSON, err := json.Marshal(shipmentData)
	if err != nil {
		return nil, fmt.Errorf("delhivery: create reverse shipment: marshal data: %w", err)
	}
	form := url.Values{"format": {"json"}, "data": {string(dataJSON)}}
	resp, err := c.doForm(ctx, "/api/cmu/create.json", form)
	if err != nil {
		return nil, fmt.Errorf("delhivery: create reverse shipment: %w", err)
	}
	defer resp.Body.Close()
	return c.parseDelhiveryCreateResponse(resp, in.WarehouseName, in.ReturnTo.PostalCode, in.PickupFrom.PostalCode)
}

// joinRemarks flattens Delhivery's remarks array into a single string
// suitable for error messages. Most responses carry exactly one
// element, but we guard for the multi-element case (and the empty
// case — Delhivery occasionally returns "packages":[{}] with no
// remarks key at all).
func joinRemarks(rs []string) string {
	cleaned := make([]string, 0, len(rs))
	for _, r := range rs {
		r = strings.TrimSpace(r)
		if r != "" {
			cleaned = append(cleaned, r)
		}
	}
	return strings.Join(cleaned, "; ")
}

// classifyDelhiveryCreateError turns Delhivery's opaque remarks string
// into an actionable error. The common failures in practice:
//
//  1. "No phone number provided" — the destination address on our end
//     had an empty phone. Delhivery ALSO returns serviceable:false
//     alongside this remark, so we check the specific remark patterns
//     BEFORE the serviceability branch below — otherwise every phone-
//     missing failure would be mis-classified as a pincode routing
//     issue, which is impossible for an operator to self-diagnose.
//  2. "ClientWarehouse matching query does not exist" — the warehouse
//     name we sent isn't registered on one.delhivery.com → Settings
//     → Pickup Locations. Case-sensitive: "Primary" ≠ "primary".
//  3. "Invalid token" — the API key is wrong, rotated, or the caller
//     sent the envelope-encrypted ciphertext through without
//     decrypting it (regression risk; pinned by delhivery_test.go).
//  4. serviceable == false — default branch, after all the specific
//     remarks above. Origin/destination pincode pair isn't covered by
//     the merchant's Delhivery service tier. Remediation is on the
//     merchant side (enable the route on one.delhivery.com → Pricing
//     / Services) or use a destination pincode they already serve.
//  5. Anything else — bubble the remarks verbatim so ops can triage.
//
// WarehouseNotRegisteredError is returned when Delhivery rejects a shipment
// because the pickup location named in the request doesn't exist on the
// merchant's Delhivery account. The label path catches this with errors.As
// to attempt UpsertWarehouse and retry, rather than dead-ending the merchant.
type WarehouseNotRegisteredError struct {
	WarehouseName string
	Remarks       string
}

func (e *WarehouseNotRegisteredError) Error() string {
	return fmt.Sprintf(
		"delhivery: warehouse %q is not registered on your Delhivery account — open one.delhivery.com → Settings → Pickup Locations and add one named exactly %q (case-sensitive), then retry. (carrier: %s)",
		e.WarehouseName, e.WarehouseName, e.Remarks)
}

func classifyDelhiveryCreateError(remarks, warehouseName, fromPin, toPin string, serviceable bool) error {
	lower := strings.ToLower(remarks)
	switch {
	case strings.Contains(lower, "no phone number") || strings.Contains(lower, "phone number provided"):
		return fmt.Errorf(
			"delhivery: customer phone number is required on the shipping address — ask the customer to add their phone and retry. (carrier: %s)", remarks)
	case strings.Contains(lower, "clientwarehouse") && strings.Contains(lower, "does not exist"):
		// Typed so the label path can catch it (errors.As) and try to
		// self-register the warehouse before giving up. The message is the
		// fallback shown only when auto-registration ALSO fails.
		return &WarehouseNotRegisteredError{WarehouseName: warehouseName, Remarks: remarks}
	case strings.Contains(lower, "invalid token") || strings.Contains(lower, "unauthorized"):
		return fmt.Errorf(
			"delhivery: API token rejected — verify the token in Settings → Shipping matches the one on one.delhivery.com → Settings → API. (carrier: %s)",
			remarks)
	case !serviceable || strings.Contains(lower, "not serviceable") || strings.Contains(lower, "no serviceable"):
		return fmt.Errorf(
			"delhivery: pincode %q → %q is not serviceable on your Delhivery account — either enable this route on one.delhivery.com → Pricing, or test with a destination pincode you already serve. (carrier: %s)",
			fromPin, toPin, remarks)
	default:
		if remarks == "" {
			remarks = "no remarks returned"
		}
		return fmt.Errorf("delhivery: create shipment: %s", remarks)
	}
}

// delhiveryCountryName maps an ISO-3166 alpha-2 code to the country name
// Delhivery's clientwarehouse endpoints expect. Delhivery is India-domestic,
// so IN is the only case that matters; anything else (including an already
// full name) passes through unchanged so we never blank the field.
func delhiveryCountryName(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "IN":
		return "India"
	default:
		return code
	}
}

// firstNonEmpty returns the first argument that isn't blank after trimming,
// or "" if all are blank.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func (c *DelhiveryCarrier) GetTracking(ctx context.Context, trackingNumber string) (*Tracking, error) {
	path := fmt.Sprintf("/api/v1/packages/json/?waybill=%s", url.QueryEscape(trackingNumber))

	resp, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("delhivery: get tracking: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("delhivery: get tracking: unexpected status %d", resp.StatusCode)
	}

	var tr dlTrackingResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("delhivery: get tracking: decode: %w", err)
	}

	if len(tr.ShipmentData) == 0 {
		return nil, fmt.Errorf("delhivery: get tracking: no shipment data returned")
	}

	shipment := tr.ShipmentData[0].Shipment

	events := make([]TrackingEvent, 0, len(shipment.Scans))
	for _, s := range shipment.Scans {
		ts, _ := time.Parse("2006-01-02T15:04:05", s.ScanDetail.ScanDateTime)
		events = append(events, TrackingEvent{
			Status:      s.ScanDetail.ScanType,
			Description: s.ScanDetail.Instructions,
			Location:    s.ScanDetail.ScannedLocation,
			Timestamp:   ts,
		})
	}

	return &Tracking{
		TrackingNumber: trackingNumber,
		Status:         MapDelhiveryScan(shipment.Status.StatusType, shipment.Status.Status),
		Events:         events,
	}, nil
}

// FetchLabel pulls the packing-slip PDF for an already-created waybill.
//
// Delhivery's /api/p/packing_slip?wbns=<waybill>&pdf=true returns
// application/json — NOT a PDF — with a pre-signed S3 URL in
// packages[0].pdf_download_link that the caller must fetch to get
// the actual bytes. An earlier version of this code assumed the
// response was the PDF directly and passed the JSON envelope through
// to the browser, which saved it as "label.txt" or a broken PDF.
// We now follow the redirect ourselves so the carrier detail stays
// contained and the caller always gets the real PDF bytes.
func (c *DelhiveryCarrier) FetchLabel(ctx context.Context, trackingNumber string) ([]byte, string, error) {
	if trackingNumber == "" {
		return nil, "", fmt.Errorf("delhivery: fetch label: trackingNumber is required")
	}
	path := fmt.Sprintf("/api/p/packing_slip?wbns=%s&pdf=true", url.QueryEscape(trackingNumber))
	resp, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("delhivery: fetch label: status=%d body=%s",
			resp.StatusCode, truncate(string(body), 400))
	}
	contentType := resp.Header.Get("Content-Type")
	// Happy path when Delhivery decides to return the PDF inline — rare
	// but historically seen on some older waybills. Keep for back-compat.
	if strings.HasPrefix(strings.ToLower(contentType), "application/pdf") ||
		bytes.HasPrefix(body, []byte("%PDF")) {
		if contentType == "" {
			contentType = "application/pdf"
		}
		return body, contentType, nil
	}
	// Modern Delhivery response: JSON with packages[].pdf_download_link.
	var env struct {
		Packages []struct {
			PDFDownloadLink string `json:"pdf_download_link"`
			Status          string `json:"status"`
			Error           string `json:"error"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: decode envelope: %w (body=%s)",
			err, truncate(string(body), 400))
	}
	if len(env.Packages) == 0 {
		return nil, "", fmt.Errorf("delhivery: fetch label: empty packages (body=%s)",
			truncate(string(body), 400))
	}
	pkg := env.Packages[0]
	if pkg.PDFDownloadLink == "" {
		msg := pkg.Error
		if msg == "" {
			msg = pkg.Status
		}
		if msg == "" {
			msg = "no pdf_download_link returned"
		}
		return nil, "", fmt.Errorf("delhivery: fetch label: %s", msg)
	}
	// The pre-signed S3 URL is short-lived (≈24h) and self-authenticating
	// — no Authorization header needed. Using the same *http.Client
	// gives us timeouts and TLS verification for free.
	pdfReq, err := http.NewRequestWithContext(ctx, http.MethodGet, pkg.PDFDownloadLink, nil)
	if err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: build s3 request: %w", err)
	}
	pdfResp, err := c.client.Do(pdfReq)
	if err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: s3 fetch: %w", err)
	}
	defer pdfResp.Body.Close()
	pdf, err := io.ReadAll(pdfResp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("delhivery: fetch label: read s3 body: %w", err)
	}
	if pdfResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("delhivery: fetch label: s3 status=%d body=%s",
			pdfResp.StatusCode, truncate(string(pdf), 200))
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return nil, "", fmt.Errorf("delhivery: fetch label: s3 body is not a PDF (first-bytes=%q)",
			string(pdf[:min(16, len(pdf))]))
	}
	pdfCT := pdfResp.Header.Get("Content-Type")
	if pdfCT == "" {
		pdfCT = "application/pdf"
	}
	return pdf, pdfCT, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// CancelShipment cancels a forward waybill via /api/p/edit with
// cancellation:true. Delhivery returns HTTP 200 even when the cancel fails,
// with an XML body: <root><status>Success|Failure</status><error>…</error></root>.
// So we must inspect the body, not just the status code — an earlier reliance
// on the status code alone would record every failure as a success.
//
// On failure we surface ONLY Delhivery's <error>/<message> text, never the raw
// body. (Cancelling the waybill is enough: Delhivery moves a pickup package to
// "Cancelled" on its side; we deliberately do NOT touch the scheduled pickup
// request, which can bundle other live waybills.)
func (c *DelhiveryCarrier) CancelShipment(ctx context.Context, shipmentID string) error {
	if strings.TrimSpace(shipmentID) == "" {
		return fmt.Errorf("delhivery: cancel shipment: waybill is required")
	}
	body := map[string]string{
		"waybill":      shipmentID,
		"cancellation": "true",
	}
	resp, err := c.doJSONRequest(ctx, http.MethodPost, "/api/p/edit", body)
	if err != nil {
		return fmt.Errorf("delhivery: cancel shipment: %w", err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return fmt.Errorf("delhivery: cancel shipment: read body: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("delhivery: cancel shipment: %s", delhiveryCancelMessage(string(raw)))
	}
	if !delhiveryCancelSucceeded(string(raw)) {
		return fmt.Errorf("delhivery: cancel shipment: %s", delhiveryCancelMessage(string(raw)))
	}
	return nil
}

// ReturnToOrigin triggers an RTO for an in-transit shipment. Delhivery exposes
// no separate RTO endpoint: cancelling an in-transit prepaid/COD shipment via
// /api/p/edit (cancellation:true) moves it to "Returned" (RTO to the client
// warehouse). The request/response is therefore identical to CancelShipment —
// we delegate rather than duplicate. Delhivery rejects states outside
// "Manifested/In Transit/Pending/Open/Scheduled" (e.g. out-for-delivery) with
// <status>Failure</status>, which surfaces as a clean error the caller records
// as a manual-notice fallback.
func (c *DelhiveryCarrier) ReturnToOrigin(ctx context.Context, shipmentID string) error {
	return c.CancelShipment(ctx, shipmentID)
}

// delhiveryCancelSucceeded reports whether an /api/p/edit response indicates a
// successful cancel. Delhivery's XML uses <status>Success</status>; some
// endpoints echo JSON "status":true / "status":"Success". Absence of a clear
// success signal is treated as failure (fail-closed on an ambiguous body).
func delhiveryCancelSucceeded(body string) bool {
	if s := betweenTags(body, "<status>", "</status>"); s != "" {
		// Live Delhivery answers a cancel with <status>True</status>.
		return strings.EqualFold(s, "success") || strings.EqualFold(s, "true")
	}
	// JSON: Delhivery replies {"status": true, "remark": "Shipment has been
	// cancelled."}; parse it rather than string-match, which missed the space.
	var j struct {
		Status  any   `json:"status"`
		Success *bool `json:"success"`
	}
	if json.Unmarshal([]byte(body), &j) == nil {
		if j.Success != nil {
			return *j.Success
		}
		switch v := j.Status.(type) {
		case bool:
			return v
		case string:
			return strings.EqualFold(v, "success") || strings.EqualFold(v, "true")
		}
	}
	return false
}

// delhiveryCancelMessage pulls Delhivery's short cancel-failure reason out of
// the response, preferring the XML <error>/<message> tags and the JSON
// "error"/"rmk" keys. Never returns the whole body. Falls back to a generic
// line so the caller always has something safe to show.
func delhiveryCancelMessage(body string) string {
	if m := betweenTags(body, "<error>", "</error>"); m != "" {
		return m
	}
	if m := betweenTags(body, "<message>", "</message>"); m != "" {
		return m
	}
	var j map[string]any
	if json.Unmarshal([]byte(body), &j) == nil {
		for _, key := range []string{"error", "rmk", "remark", "message"} {
			if v, ok := j[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	for _, key := range []string{`"error":"`, `"rmk":"`, `"message":"`} {
		if i := strings.Index(body, key); i >= 0 {
			rest := body[i+len(key):]
			if j := strings.Index(rest, `"`); j >= 0 {
				if v := strings.TrimSpace(rest[:j]); v != "" {
					return v
				}
			}
		}
	}
	// Unknown shape: show a short, single-line excerpt so the merchant and
	// the logs see Delhivery's actual words (no credentials are in it).
	if ex := strings.Join(strings.Fields(body), " "); ex != "" {
		if len(ex) > 160 {
			ex = ex[:160] + "…"
		}
		return "the carrier rejected the cancellation: " + ex
	}
	return "the carrier rejected the cancellation"
}

// UpsertWarehouse keeps one.delhivery.com → Settings → Pickup Locations
// in sync with the admin's Shipping settings. Delhivery exposes separate
// create and edit endpoints keyed by warehouse name; it does NOT expose
// an idempotent upsert. We try edit/ first and fall through to create/
// on the specific "does not exist" error — both legs return 200 on
// success, so the status code isn't enough to discriminate.
//
// Shared payload: Delhivery's clientwarehouse endpoints use the same
// JSON shape as the billing "register warehouse" form on their dashboard.
// We reuse the merchant's warehouse address for the return_* fields
// because Delhivery requires them on both create and edit and
// marketplace-api doesn't model a separate RTO address yet.
func (c *DelhiveryCarrier) UpsertWarehouse(ctx context.Context, wh Warehouse) error {
	if strings.TrimSpace(wh.Name) == "" {
		return fmt.Errorf("delhivery: upsert warehouse: name is required")
	}

	// Delhivery's clientwarehouse create requires contact_person and
	// registered_name in addition to the address (per their API docs). We
	// don't collect either separately yet, so default both to the warehouse
	// name — the standard pattern for single-location accounts, where the
	// pickup name IS the registered client name. A dedicated field can
	// override this later without changing the wire shape.
	contactPerson := firstNonEmpty(wh.ContactPerson, wh.Name)
	registeredName := firstNonEmpty(wh.RegisteredName, wh.Name)

	// Delhivery's clientwarehouse create/edit wants the full country NAME
	// ("India"), not the ISO-3166 code ("IN"). Sending "IN" fails create/
	// with a generic 400 "some error while creating/updating warehouse" —
	// verified live 2026-07-18: the identical payload with "India" returned
	// 201. Map the code; fall back to whatever was stored for anything
	// unmapped rather than blanking it.
	country := delhiveryCountryName(wh.CountryCode)

	payload := map[string]any{
		"name":            wh.Name,
		"phone":           wh.Phone,
		"address":         wh.Address,
		"city":            wh.City,
		"country":         country,
		"pin":             wh.PinCode,
		"contact_person":  contactPerson,
		"registered_name": registeredName,
		"return_address":  wh.Address,
		"return_pin":      wh.PinCode,
		"return_city":     wh.City,
		"return_state":    wh.Region,
		"return_country":  country,
	}
	// Send email only when we have one — Delhivery validates the format, so
	// an empty string can bounce the whole request where an omitted field
	// is accepted.
	if e := strings.TrimSpace(wh.Email); e != "" {
		payload["email"] = e
	}

	// Step 1: try edit/. If the warehouse is already registered under
	// this name, Delhivery returns success.
	editBody, editStatus, editErr := c.doWarehouseRequest(ctx, "/api/backend/clientwarehouse/edit/", payload)
	if editErr != nil {
		return fmt.Errorf("delhivery: upsert warehouse: edit request: %w", editErr)
	}
	if httpSuccess(editStatus) && !delhiveryWarehouseMissing(editBody) {
		return nil
	}

	// Step 2: edit reported the warehouse doesn't exist → create it.
	// Any other non-2xx on edit is surfaced as-is so ops can see it.
	if !httpSuccess(editStatus) && !delhiveryWarehouseMissing(editBody) {
		return fmt.Errorf("Delhivery rejected the pickup location: %s",
			delhiveryWarehouseMessage(editBody))
	}

	createBody, createStatus, createErr := c.doWarehouseRequest(ctx, "/api/backend/clientwarehouse/create/", payload)
	if createErr != nil {
		return fmt.Errorf("delhivery: upsert warehouse: create request: %w", createErr)
	}
	// Delhivery returns 201 Created (not 200) for a brand-new warehouse, so
	// accept any 2xx. Checking == 200 treated a successful create as a
	// failure — logged a false "upsert failed" whose "error" was actually
	// "A new client warehouse has been created" (verified live 2026-07-18).
	if !httpSuccess(createStatus) {
		return fmt.Errorf("Delhivery rejected the pickup location: %s",
			delhiveryWarehouseMessage(createBody))
	}
	return nil
}

// delhiveryWarehouseMessage pulls the human-readable reason out of a
// clientwarehouse response so it can be shown to a merchant WITHOUT dumping
// the whole XML/JSON body (which leaks the full request echo — address,
// phone, business hours — into the admin UI). Handles Delhivery's XML
// (<message>…</message>) and JSON ("message"/"rmk") shapes; falls back to a
// short generic line when neither is present.
func delhiveryWarehouseMessage(body string) string {
	if m := betweenTags(body, "<message>", "</message>"); m != "" {
		return m
	}
	for _, key := range []string{`"message":"`, `"rmk":"`, `"error":"`} {
		if i := strings.Index(body, key); i >= 0 {
			rest := body[i+len(key):]
			if j := strings.Index(rest, `"`); j >= 0 {
				if v := strings.TrimSpace(rest[:j]); v != "" {
					return v
				}
			}
		}
	}
	return "the carrier returned an error"
}

// httpSuccess reports whether code is any 2xx. Delhivery's warehouse
// endpoints use 200 for edit and 201 for create.
func httpSuccess(code int) bool {
	return code >= 200 && code < 300
}

func betweenTags(s, open, close string) string {
	i := strings.Index(s, open)
	if i < 0 {
		return ""
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:j])
}

// doWarehouseRequest is a small helper around the clientwarehouse/*
// endpoints: JSON POST + Token auth, returning the body bytes as a
// string so both callers can scan for Delhivery's "matching query does
// not exist" phrase. Returns (body, statusCode, transportErr).
func (c *DelhiveryCarrier) doWarehouseRequest(ctx context.Context, path string, payload any) (string, int, error) {
	resp, err := c.doJSONRequest(ctx, http.MethodPost, path, payload)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, fmt.Errorf("read body: %w", err)
	}
	return string(body), resp.StatusCode, nil
}

// delhiveryWarehouseMissing detects the "fall through to create" signal.
// Delhivery's edit endpoint returns this exact phrase as part of a JSON
// envelope when the name doesn't resolve to an existing warehouse.
// delhiveryWarehouseMissing reports whether an edit/ response means "this
// warehouse isn't registered yet, fall through to create/". Delhivery says
// this at least three different ways depending on endpoint:
//   - create shipment (JSON): "ClientWarehouse matching query does not exist."
//   - edit warehouse (XML):   "<message>warehouse does not exists</message>"
//
// so match on the stable core ("warehouse" + "does not exist") rather than
// one exact phrasing. This was a live bug: the edit/ 400 above wasn't
// recognised as "missing", so create/ never ran and the pickup location was
// never created on Delhivery despite the admin save succeeding.
func delhiveryWarehouseMissing(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "warehouse") &&
		(strings.Contains(lower, "does not exist") || // covers "exist" and "exists"
			strings.Contains(lower, "matching query does not exist"))
}

// SchedulePickup requests a Delhivery pickup-executive dispatch for the
// merchant's warehouse on the given date and slot. Without this call,
// a freshly-created waybill stays at "Manifested" status on
// one.delhivery.com and the merchant has to click "Add to Pickup"
// manually before a pickup agent is routed. Calling this endpoint
// closes that gap so the admin "Create shipping label" click is
// genuinely one-shot.
//
// Delhivery quirks this implementation pins:
//
//  1. Endpoint is /fm/request/new/ with a trailing slash — omitting
//     the trailing slash 404s on production. The body is JSON, not
//     form-encoded (the /api/cmu/create.json path differs here).
//  2. Success path: HTTP 200 + {"pr_id": 12345, "pickup_id": 12345,
//     ...}. Delhivery aliases pr_id and pickup_id in different
//     responses; we accept either.
//  3. Duplicate path: HTTP 400 with a body containing "already" +
//     "scheduled"/"exists" in some field. Translated to
//     ErrPickupAlreadyScheduled so the caller can treat it as
//     success with unknown-id metadata.
//  4. Wallet / token failures: surface verbatim so the operator can
//     self-diagnose. Observed shapes:
//     {"prepaid":"Client wallet balance is 298.48 which is less than 500.0"}
//     {"detail":"Invalid token"}
//
// ExpectedPackageCount defaults to max(1, req.ExpectedPackageCount)
// because the endpoint rejects 0 with "expected_package_count must be
// a positive integer".
func (c *DelhiveryCarrier) SchedulePickup(ctx context.Context, req PickupRequest) (*Pickup, error) {
	if strings.TrimSpace(req.WarehouseName) == "" {
		return nil, fmt.Errorf("delhivery: schedule pickup: warehouse_name is required")
	}
	if req.Date.IsZero() {
		return nil, fmt.Errorf("delhivery: schedule pickup: date is required")
	}
	timeStart := strings.TrimSpace(req.TimeStart)
	if timeStart == "" {
		timeStart = "14:00:00"
	}
	pkgCount := req.ExpectedPackageCount
	if pkgCount <= 0 {
		pkgCount = 1
	}
	dateStr := req.Date.Format("2006-01-02")

	body := map[string]any{
		"pickup_location":        req.WarehouseName,
		"pickup_date":            dateStr,
		"pickup_time":            timeStart,
		"expected_package_count": pkgCount,
	}
	resp, err := c.doJSONRequest(ctx, http.MethodPost, "/fm/request/new/", body)
	if err != nil {
		return nil, fmt.Errorf("delhivery: schedule pickup: %w", err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("delhivery: schedule pickup: read body: %w", readErr)
	}

	// Build the combined ScheduledFor timestamp once — both branches
	// reuse it. Falls back to the date-only midnight UTC if the time
	// slot is malformed, so callers never see a zero-value time.
	scheduledFor := combinePickupDateTime(req.Date, timeStart)

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		pickupID, parseErr := parseDelhiveryPickupID(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("delhivery: schedule pickup: %w (body=%s)",
				parseErr, truncate(string(raw), 400))
		}
		return &Pickup{
			ProviderPickupID: pickupID,
			ScheduledFor:     scheduledFor,
			RawResponse:      raw,
		}, nil
	}

	// Duplicate detection. Delhivery sometimes returns 400, sometimes
	// 409 — treat any non-2xx whose body hints at duplication as the
	// idempotent path. We also accept the phrase "already added" which
	// Delhivery uses when the pickup has been rolled into an existing
	// request for the same warehouse + date.
	if isDelhiveryDuplicatePickup(raw) {
		return &Pickup{
			ProviderPickupID: "already-scheduled",
			ScheduledFor:     scheduledFor,
			RawResponse:      raw,
		}, ErrPickupAlreadyScheduled
	}

	return nil, fmt.Errorf("delhivery: schedule pickup: status=%d body=%s",
		resp.StatusCode, truncate(string(raw), 400))
}

// parseDelhiveryPickupID pulls Delhivery's pickup identifier out of a
// success body. The endpoint is inconsistent across docs and responses —
// real observed keys include pr_id (numeric), pickup_id (numeric), and
// pickup_request_id (numeric). We accept any of them. Numbers are
// coerced to string via json.Number so we don't lose precision on the
// larger IDs.
func parseDelhiveryPickupID(body []byte) (string, error) {
	var env struct {
		PrID            json.Number `json:"pr_id"`
		PickupID        json.Number `json:"pickup_id"`
		PickupRequestID json.Number `json:"pickup_request_id"`
		IncomingName    string      `json:"incoming_center_name"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&env); err != nil {
		return "", fmt.Errorf("decode pickup response: %w", err)
	}
	for _, candidate := range []json.Number{env.PrID, env.PickupID, env.PickupRequestID} {
		s := strings.TrimSpace(string(candidate))
		if s != "" && s != "0" {
			return s, nil
		}
	}
	// Some older Delhivery endpoints returned the pickup_id as a plain
	// string inside an "id" field. Fall through to a permissive scan.
	var fallback map[string]any
	if err := json.Unmarshal(body, &fallback); err == nil {
		for _, k := range []string{"id", "request_id"} {
			if v, ok := fallback[k]; ok {
				if s, ok := v.(string); ok && s != "" {
					return s, nil
				}
				if n, ok := v.(json.Number); ok && n != "" {
					return string(n), nil
				}
			}
		}
	}
	return "", fmt.Errorf("no pickup id in response")
}

// isDelhiveryDuplicatePickup scans the response body for the phrases
// Delhivery uses when a pickup already exists for the submitted
// (warehouse, date). Delhivery has used at least three wordings in the
// wild, hence the multi-pattern check.
func isDelhiveryDuplicatePickup(body []byte) bool {
	lower := strings.ToLower(string(body))
	if !strings.Contains(lower, "already") {
		return false
	}
	switch {
	case strings.Contains(lower, "already scheduled"),
		strings.Contains(lower, "already exists"),
		strings.Contains(lower, "already added"),
		strings.Contains(lower, "pickup already"):
		return true
	}
	return false
}

// combinePickupDateTime merges a YYYY-MM-DD date and an "HH:MM:SS" slot
// into a single time.Time. IST (Asia/Kolkata) is the source timezone
// because Delhivery expresses all pickup windows in India-local time on
// the dashboard, but we return UTC so the DB's timestamptz columns
// remain consistent. Falls back to the date at UTC midnight on parse
// failure — better a slightly-wrong display than a zero-value time
// that blows up downstream formatters.
func combinePickupDateTime(date time.Time, slot string) time.Time {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.UTC
	}
	y, m, d := date.Date()
	parts := strings.Split(slot, ":")
	if len(parts) < 2 {
		return time.Date(y, m, d, 0, 0, 0, 0, loc).UTC()
	}
	hh, _ := strconvAtoi(parts[0])
	mm, _ := strconvAtoi(parts[1])
	ss := 0
	if len(parts) >= 3 {
		ss, _ = strconvAtoi(parts[2])
	}
	return time.Date(y, m, d, hh, mm, ss, 0, loc).UTC()
}

// strconvAtoi is a tiny local helper that swallows errors for the slot
// parser; invalid segments degrade gracefully to zero rather than
// failing the whole pickup write. Kept local to avoid importing
// "strconv" just for one two-line helper.
func strconvAtoi(s string) (int, error) {
	n := 0
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a digit: %q", r)
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

// --- helpers ---

func (c *DelhiveryCarrier) doRequest(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Token "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	return c.client.Do(req)
}

func (c *DelhiveryCarrier) doJSONRequest(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return c.doRequest(ctx, method, path, bytes.NewReader(data))
}

func (c *DelhiveryCarrier) doForm(ctx context.Context, path string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Token "+c.apiKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.client.Do(req)
}

func MapDelhiveryStatus(statusType string) string {
	switch statusType {
	case "DL":
		return "delivered"
	case "RT":
		return "exception"
	default:
		return "in_transit"
	}
}

func parseDelhiveryETD(etd string) int {
	// etd is typically "3-5 days"; extract the upper bound.
	var lo, hi int
	if _, err := fmt.Sscanf(etd, "%d-%d", &lo, &hi); err == nil {
		return hi
	}
	if _, err := fmt.Sscanf(etd, "%d", &lo); err == nil {
		return lo
	}
	return 7 // safe fallback
}

// MapDelhiveryScan uses both documented fields: UD covers the normal forward
// journey, and DL/RTO means returned to sender rather than buyer delivery.
func MapDelhiveryScan(statusType, status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "manifested", "not picked":
		return "pending"
	case "dispatched":
		if statusType == "UD" {
			return "out_for_delivery"
		}
	case "rto":
		return "exception"
	}
	return MapDelhiveryStatus(statusType)
}
