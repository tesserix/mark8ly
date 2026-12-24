package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const shippitSandboxURL = "https://app.staging.shippit.com/api/3"

// ShippitCarrier translates the AU domestic API; it never changes a merchant's origin.
type ShippitCarrier struct {
	journal *ShippitJournal
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewShippitCarrier enables staging only until live provider acceptance is complete.
func NewShippitCarrier(apiKey, mode string, transport http.RoundTripper) (*ShippitCarrier, error) {
	if mode != "test" {
		return nil, errors.New("shippit: only staging mode is enabled")
	}
	if apiKey == "" || len(apiKey) > 4096 || strings.TrimSpace(apiKey) != apiKey || strings.ContainsAny(apiKey, "\r\n") {
		return nil, errors.New("shippit: invalid API key")
	}
	return &ShippitCarrier{apiKey: apiKey, baseURL: shippitSandboxURL,
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

type shippitMerchant struct {
	Address  string      `json:"address_1"`
	Suburb   string      `json:"suburb"`
	State    string      `json:"state"`
	Postcode shippitText `json:"postcode"`
	Country  string      `json:"country_code"`
}

type shippitParcel struct {
	Qty    int     `json:"qty"`
	Weight float64 `json:"weight"`
	Length float64 `json:"length,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
}

type shippitQuoteRequest struct {
	Postcode string          `json:"dropoff_postcode"`
	Suburb   string          `json:"dropoff_suburb"`
	State    string          `json:"dropoff_state"`
	Country  string          `json:"dropoff_country_code"`
	Address  string          `json:"dropoff_address"`
	All      bool            `json:"return_all_quotes"`
	Services []string        `json:"service_levels"`
	Parcels  []shippitParcel `json:"parcel_attributes"`
}

type shippitQuoteGroup struct {
	ServiceLevel string `json:"service_level"`
	Courier      string `json:"courier_type"`
	Success      bool   `json:"success"`
	Quotes       []struct {
		Courier string          `json:"courier_type"`
		Price   json.RawMessage `json:"price"`
	} `json:"quotes"`
}

// VerifyOrigin rejects keys belonging to another pickup location, without remote writes.
func (c *ShippitCarrier) VerifyOrigin(ctx context.Context, origin Address) error {
	if err := shippitAddressValid(origin); err != nil {
		return err
	}
	var merchant shippitMerchant
	if err := c.request(ctx, http.MethodGet, "/merchant", nil, &merchant); err != nil {
		return err
	}
	normal := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	var fields []string
	if normal(merchant.Address) != normal(strings.TrimSpace(origin.Line1+" "+origin.Line2)) {
		fields = append(fields, "address")
	}
	if normal(merchant.Suburb) != normal(origin.City) {
		fields = append(fields, "suburb")
	}
	if auState(merchant.State) != auState(origin.Region) {
		fields = append(fields, "state")
	}
	if strings.TrimSpace(string(merchant.Postcode)) != origin.PostalCode {
		fields = append(fields, "postcode")
	}
	if normal(merchant.Country) != "AU" {
		fields = append(fields, "country")
	}
	if len(fields) > 0 {
		return &ShippitAddressMismatch{Fields: fields}
	}
	return nil
}

// auState reads "New South Wales" and "NSW" as the same state; Shippit uses the abbreviation.
func auState(s string) string {
	v := strings.ToUpper(strings.Join(strings.Fields(s), " "))
	if abbr, ok := map[string]string{
		"NEW SOUTH WALES": "NSW", "VICTORIA": "VIC", "QUEENSLAND": "QLD", "SOUTH AUSTRALIA": "SA",
		"WESTERN AUSTRALIA": "WA", "TASMANIA": "TAS", "NORTHERN TERRITORY": "NT",
		"AUSTRALIAN CAPITAL TERRITORY": "ACT",
	}[v]; ok {
		return abbr
	}
	return v
}

// ShippitAddressMismatch names which pickup-address fields differ; never the values.
type ShippitAddressMismatch struct{ Fields []string }

func (e *ShippitAddressMismatch) Error() string {
	return "shippit: pickup location does not match the selected warehouse (" + strings.Join(e.Fields, ", ") + ")"
}

// shippitText accepts a JSON string or number (Shippit may send the postcode as either).
type shippitText string

func (t *shippitText) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = shippitText(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*t = shippitText(n.String())
	return nil
}

func shippitAddressValid(a Address) error {
	if strings.ToUpper(strings.TrimSpace(a.CountryCode)) != "AU" || strings.TrimSpace(a.Line1) == "" ||
		strings.TrimSpace(a.City) == "" || strings.TrimSpace(a.Region) == "" || len(a.PostalCode) != 4 {
		return errors.New("shippit: a complete Australian address is required")
	}
	for _, r := range a.PostalCode {
		if r < '0' || r > '9' {
			return errors.New("shippit: invalid Australian postcode")
		}
	}
	return nil
}

func shippitParcels(items []ParcelItem) ([]shippitParcel, error) {
	if len(items) == 0 || len(items) > 1000 {
		return nil, errors.New("shippit: 1 to 1000 parcels are required")
	}
	parcels := make([]shippitParcel, 0, len(items))
	count := 0
	for _, item := range items {
		if item.Quantity < 1 || item.Quantity > 1000-count || item.WeightGrams < 1 || item.WeightGrams > 1000000 {
			return nil, errors.New("shippit: invalid parcel quantity or weight")
		}
		count += item.Quantity
		for _, dimension := range []float64{item.LengthCM, item.WidthCM, item.HeightCM} {
			if math.IsNaN(dimension) || math.IsInf(dimension, 0) || dimension < 0 {
				return nil, errors.New("shippit: invalid parcel dimensions")
			}
		}
		if (item.LengthCM != 0 || item.WidthCM != 0 || item.HeightCM != 0) && (item.LengthCM == 0 || item.WidthCM == 0 || item.HeightCM == 0) {
			return nil, errors.New("shippit: provide all three parcel dimensions")
		}
		parcels = append(parcels, shippitParcel{Qty: item.Quantity, Weight: float64(item.WeightGrams) / 1000,
			Length: item.LengthCM / 100, Width: item.WidthCM / 100, Depth: item.HeightCM / 100})
	}
	return parcels, nil
}

// GetRates requests each service level separately because carrier-only responses omit it.
func (c *ShippitCarrier) GetRates(ctx context.Context, in RateRequest) ([]Rate, error) {
	if in.CurrencyCode != "AUD" {
		return nil, errors.New("shippit: only AUD domestic quotes are enabled")
	}
	if err := shippitAddressValid(in.ToAddress); err != nil {
		return nil, err
	}
	parcels, err := shippitParcels(in.Items)
	if err != nil {
		return nil, err
	}
	if err = c.VerifyOrigin(ctx, in.FromAddress); err != nil {
		return nil, err
	}
	rates := []Rate{}
	for _, service := range []string{"standard", "express"} {
		request := struct {
			Quote shippitQuoteRequest `json:"quote"`
		}{Quote: shippitQuoteRequest{
			Postcode: in.ToAddress.PostalCode, Suburb: in.ToAddress.City, State: in.ToAddress.Region, Country: "AU",
			Address: strings.TrimSpace(in.ToAddress.Line1 + " " + in.ToAddress.Line2), All: true, Services: []string{service}, Parcels: parcels}}
		var groups []shippitQuoteGroup
		if err = c.request(ctx, http.MethodPost, "/quotes", request, &groups); err != nil {
			return nil, err
		}
		for _, group := range groups {
			if !group.Success || (group.ServiceLevel != "" && group.ServiceLevel != service) {
				continue
			}
			if (group.Courier == "standard" || group.Courier == "express") && group.Courier != service {
				return nil, errors.New("shippit: quote service mismatch")
			}
			for _, quote := range group.Quotes {
				price, err := decimal.NewFromString(strings.Trim(string(quote.Price), "\""))
				if err != nil || !price.IsPositive() || !price.Equal(price.Round(2)) {
					continue
				}
				courier := quote.Courier
				if courier == "" && group.Courier != service {
					courier = group.Courier
				}
				if strings.TrimSpace(courier) == "" || courier == "standard" || courier == "express" {
					continue
				}
				rates = append(rates, Rate{CarrierID: courier, Carrier: courier, Service: service, Price: price, CurrencyCode: "AUD"})
			}
		}
	}
	if len(rates) == 0 {
		return nil, errors.New("shippit: no valid shipping rates are available")
	}
	return rates, nil
}

func (c *ShippitCarrier) request(ctx context.Context, method, path string, payload, target any) error {
	data, err := c.rawRequest(ctx, method, path, payload)
	if err != nil {
		return err
	}
	return decodeShippitResponse(data, target)
}

func decodeShippitResponse(data []byte, target any) error {
	var envelope struct {
		Response json.RawMessage `json:"response"`
		Error    json.RawMessage `json:"error"`
		Success  *bool           `json:"success"`
	}
	if json.Unmarshal(data, &envelope) != nil || len(envelope.Response) == 0 || string(envelope.Response) == "null" ||
		(len(envelope.Error) > 0 && string(envelope.Error) != "null") || (envelope.Success != nil && !*envelope.Success) {
		return errors.New("shippit: provider rejected the request")
	}
	if json.Unmarshal(envelope.Response, target) != nil {
		return errors.New("shippit: invalid provider response")
	}
	return nil
}

func (c *ShippitCarrier) rawRequest(ctx context.Context, method, path string, payload any) ([]byte, error) {
	var reader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, errors.New("shippit: invalid request")
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, errors.New("shippit: invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mark8ly shipping staging")
	req.Header.Set("X-Shippit-Platform", "Mark8ly")
	resp, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("shippit: provider request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnprocessableEntity && method == http.MethodGet && strings.HasSuffix(path, "/label") {
			var failure struct {
				Code string `json:"error"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure) == nil &&
				shippitLabelNotReady(failure.Code) {
				return nil, ErrShippitLabelPending
			}
		}
		return nil, &ShippitHTTPError{Status: resp.StatusCode}
	}
	const limit = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("shippit: invalid provider response")
	}
	return data, nil
}

// shippitLabelNotReady lists the 422 label codes Shippit says to wait out.
// order_not_available_to_label is what a just-created order returns until
// Shippit has processed it (S1 F168: every first label attempt failed).
func shippitLabelNotReady(code string) bool {
	switch code {
	case "order_not_available_to_label", "label_failed_still_generating", "label_failed_order_processing":
		return true
	}
	return false
}
