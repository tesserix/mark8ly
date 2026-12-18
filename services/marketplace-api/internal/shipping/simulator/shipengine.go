package simulator

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Simulation coverage is independent of any real carrier account.
var shipEngineCurrencies = map[string]string{
	"AU": "aud",
	"CA": "cad",
	"DE": "eur",
	"ES": "eur",
	"FR": "eur",
	"GB": "gbp",
	"IE": "eur",
	"IN": "inr",
	"IT": "eur",
	"NL": "eur",
	"NZ": "nzd",
	"US": "usd",
}

func ShipEngineCountries() []string {
	return slices.Sorted(maps.Keys(shipEngineCurrencies))
}

type seAddress struct {
	Line1   string `json:"address_line1"`
	City    string `json:"city_locality"`
	Postal  string `json:"postal_code"`
	Country string `json:"country_code"`
}
type seRequest struct {
	Shipment struct {
		CarrierID  string    `json:"carrier_id"`
		Service    string    `json:"service_code"`
		ExternalID string    `json:"external_shipment_id"`
		From       seAddress `json:"ship_from"`
		To         seAddress `json:"ship_to"`
		Packages   []struct {
			Weight struct {
				Value float64 `json:"value"`
				Unit  string  `json:"unit"`
			} `json:"weight"`
		} `json:"packages"`
	} `json:"shipment"`
	Options struct {
		CarrierIDs []string `json:"carrier_ids"`
	} `json:"rate_options"`
}

func (t *Transport) shipengine(r *http.Request) *http.Response {
	bad := func(message string) *http.Response { return t.failure(r, 400, "field_value_required", message) }
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/carriers":
		return jsonResponse(r, 200, map[string]any{"carriers": []any{
			map[string]any{"carrier_id": "se-sim-au", "carrier_code": "australia_post", "friendly_name": "Simulated Australia Post", "disabled_by_billing_plan": false},
			map[string]any{"carrier_id": "se-sim-local", "carrier_code": "simulated", "friendly_name": "Simulated domestic delivery", "disabled_by_billing_plan": false},
			map[string]any{"carrier_id": "se-sim-us", "carrier_code": "ups", "friendly_name": "Simulated UPS", "disabled_by_billing_plan": false},
		}})
	case r.Method == http.MethodPost && (r.URL.Path == "/v2/rates" || r.URL.Path == "/v2/labels"):
		var body seRequest
		if !readJSON(r, &body) {
			return bad("A JSON shipment is required")
		}
		sh := body.Shipment
		if sh.From.Line1 == "" || sh.From.City == "" || sh.From.Postal == "" || sh.From.Country == "" || sh.To.Line1 == "" || sh.To.Postal == "" || sh.To.Country == "" || len(sh.Packages) == 0 || sh.Packages[0].Weight.Value <= 0 {
			return bad("Shipment addresses and positive package weight are required")
		}
		if t.Scenario == "invalid-address" {
			return bad("Simulation: address validation failed")
		}
		currency, ok := shipEngineCurrencies[sh.From.Country]
		if !ok {
			return t.failure(r, 400, "carrier_not_supported", "No simulation fixture for this origin")
		}
		carrierID, code, service := "se-sim-local", "simulated", "simulated_standard"
		switch sh.From.Country {
		case "AU":
			carrierID, code, service = "se-sim-au", "australia_post", "auspost_parcel_post"
		case "US":
			carrierID, code, service = "se-sim-us", "ups", "ups_ground"
		}
		if r.URL.Path == "/v2/rates" {
			if len(body.Options.CarrierIDs) == 0 {
				return bad("carrier_ids is required")
			}
			available := false
			for _, id := range body.Options.CarrierIDs {
				if id == carrierID {
					available = true
				}
			}
			if !available {
				return bad("No configured carrier for this origin")
			}
			if t.Scenario == "unserviceable" {
				return jsonResponse(r, 200, map[string]any{"rate_response": map[string]any{"status": "error", "rates": []any{}, "errors": []any{map[string]any{"error_code": "carrier_error", "message": "Simulation: route not serviceable"}}}})
			}
			rates := []any{}
			for i, name := range []string{service, service + "_express"} {
				rates = append(rates, map[string]any{"rate_id": fmt.Sprintf("se-sim-rate-%d", i), "carrier_id": carrierID, "carrier_code": code, "service_code": name, "service_type": name, "shipping_amount": map[string]any{"currency": currency, "amount": 7.95 + float64(i)*7}, "delivery_days": 3 - i, "validation_status": "valid"})
			}
			return jsonResponse(r, 200, map[string]any{"rate_response": map[string]any{"status": "completed", "rates": rates, "errors": []any{}}})
		}
		if sh.CarrierID != carrierID || (sh.Service != service && sh.Service != service+"_express") {
			return bad("A connected carrier_id and its service_code are required")
		}
		encoded, _ := json.Marshal(body)
		tracking := TrackingNumber(t.Now(), encoded)
		return jsonResponse(r, http.StatusOK, map[string]any{"label_id": "se-" + tracking, "status": "completed", "tracking_number": tracking, "carrier_id": carrierID, "carrier_code": code, "service_code": sh.Service, "shipment_cost": map[string]any{"currency": currency, "amount": 7.95}, "label_download": map[string]string{"pdf": "https://simulation.shipengine.invalid/v2/downloads/" + tracking + ".pdf"}})
	case r.Method == http.MethodGet && r.URL.Path == "/v2/labels":
		tracking := r.URL.Query().Get("tracking_number")
		labels := []any{}
		if t.trackingStatus(tracking) != "unknown" {
			labels = append(labels, map[string]string{"label_id": "se-" + tracking, "tracking_number": tracking})
		}
		return jsonResponse(r, 200, map[string]any{"labels": labels, "total": len(labels)})
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/track") && strings.HasPrefix(r.URL.Path, "/v2/labels/se-"):
		tracking := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/labels/se-"), "/track")
		status := t.trackingStatus(tracking)
		if status == "unknown" {
			return t.failure(r, 404, "not_found", "Simulated label not found")
		}
		code := map[string]string{"pending": "NY", "in_transit": "IT", "out_for_delivery": "IT", "delivered": "DE", "exception": "EX"}[status]
		description := map[string]string{"pending": "Simulation: label created", "in_transit": "Simulation: in transit", "out_for_delivery": "Out for delivery (simulation)", "delivered": "Simulation: delivered", "exception": "Simulation: delivery exception"}[status]
		return jsonResponse(r, 200, map[string]any{"tracking_number": tracking, "status_code": code, "status_description": description, "events": []any{map[string]any{"status_code": code, "description": description, "occurred_at": t.Now().Format(time.RFC3339), "city_locality": "Simulation hub"}}})
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v2/labels/se-") && strings.HasSuffix(r.URL.Path, "/return"):
		original := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/labels/se-"), "/return")
		var body struct {
			ChargeEvent string `json:"charge_event"`
		}
		if t.trackingStatus(original) == "unknown" || !readJSON(r, &body) || body.ChargeEvent != "carrier_default" {
			return bad("Valid outbound label and charge event required")
		}
		tracking := TrackingNumber(t.Now(), []byte("return:"+original))
		return jsonResponse(r, http.StatusOK, map[string]any{
			"label_id": "se-" + tracking, "status": "completed", "tracking_number": tracking,
			"is_return_label": true, "outbound_label_id": "se-" + original,
		})
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v2/labels/se-") && strings.HasSuffix(r.URL.Path, "/void"):
		approved := t.Scenario != "cancel-denied"
		message := "Simulation: label voided; no postage was purchased"
		if !approved {
			message = "Simulation: carrier refused label void"
		}
		return jsonResponse(r, 200, map[string]any{"approved": approved, "message": message})
	}
	return t.failure(r, 404, "not_found", "Simulation: undocumented or unsupported operation")
}
