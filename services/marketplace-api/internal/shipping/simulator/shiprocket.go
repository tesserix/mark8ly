package simulator

import (
	"net/http"
	"strconv"
	"strings"
)

// Shiprocket has no documented public domestic sandbox. Keep fixtures in-process.
func (t *Transport) shiprocket(r *http.Request) *http.Response {
	path := strings.TrimPrefix(r.URL.Path, "/v1/external")
	fail := func() *http.Response { return t.failure(r, 422, "invalid", "Invalid simulation request") }
	if t.Scenario == "unauthorized" {
		return t.failure(r, 401, "unauthorized", "Simulation refused")
	}
	if path == "/auth/login" && r.Method == http.MethodPost {
		var user struct{ Email, Password string }
		if !readJSON(r, &user) || user.Email != "simulation@example.invalid" || !strings.HasPrefix(user.Password, "TEST_simulation:") {
			return fail()
		}
		return jsonResponse(r, 200, map[string]string{"token": "simulation-only"})
	}
	if r.Header.Get("Authorization") != "Bearer simulation-only" {
		return fail()
	}
	switch {
	case r.Method == "GET" && path == "/courier/serviceability/":
		q := r.URL.Query()
		weight, err := strconv.ParseFloat(q.Get("weight"), 64)
		if err != nil || weight <= 0 || q.Get("cod") != "0" || len(q.Get("pickup_postcode")) != 6 || len(q.Get("delivery_postcode")) != 6 || t.Scenario == "invalid-address" {
			return fail()
		}
		companies := []map[string]any{
			{"courier_company_id": 43, "courier_name": "surface", "rate": 54, "estimated_delivery_days": "4"},
			{"courier_company_id": 142, "courier_name": "express", "rate": 89, "estimated_delivery_days": "2"},
		}
		if t.Scenario == "unserviceable" {
			companies = nil
		}
		return jsonResponse(r, 200, map[string]any{"currency": "INR", "status": 200, "data": map[string]any{"available_courier_companies": companies}})
	case r.Method == "POST" && path == "/shipments/create/forward-shipment":
		var in struct {
			Order    string `json:"order_id"`
			ID       string `json:"courier_id"`
			Location string `json:"pickup_location"`
			Payment  string `json:"payment_method"`
			Pickup   int    `json:"request_pickup"`
		}
		if !readJSON(r, &in) || in.Order == "" || in.Location == "" || in.Payment != "Prepaid" || in.Pickup != 0 || (in.ID != "43" && in.ID != "142") {
			return fail()
		}
		awb := TrackingNumber(t.Now(), []byte("shiprocket/"+in.Order+"/"+in.Location+"/"+in.ID))
		return jsonResponse(r, 200, map[string]any{"status": 1, "payload": map[string]any{"order_created": 1, "awb_generated": 1, "shipment_id": 1234, "courier_company_id": in.ID, "awb_code": awb}})
	case r.Method == "GET" && strings.HasPrefix(path, "/courier/track/awb/"):
		awb := strings.TrimPrefix(path, "/courier/track/awb/")
		status := t.trackingStatus(awb)
		if status == "unknown" {
			return fail()
		}
		if t.cancelled == awb {
			status = "cancelled"
		}
		return jsonResponse(r, 200, map[string]any{"tracking_data": map[string]any{"track_status": 1, "shipment_track": []any{map[string]any{"awb_code": awb, "shipment_id": 1234, "current_status": status}}}})
	case r.Method == "POST" && path == "/courier/generate/pickup":
		return jsonResponse(r, 200, map[string]any{"pickup_status": 1, "response": map[string]any{"pickup_token_number": "SIMULATION", "pickup_scheduled_date": t.Now().Format("2006-01-02 15:04:05")}})
	case r.Method == "POST" && path == "/courier/generate/label":
		var in struct {
			IDs []int `json:"shipment_id"`
		}
		if !readJSON(r, &in) || len(in.IDs) != 1 || in.IDs[0] != 1234 {
			return fail()
		}
		return jsonResponse(r, 200, map[string]any{"label_created": 1, "label_url": "https://simulation.shiprocket.invalid/simulation-labels/test.pdf"})
	case r.Method == "POST" && path == "/orders/cancel/shipment/awbs":
		var in struct{ AWBs []string }
		if !readJSON(r, &in) || len(in.AWBs) != 1 {
			return fail()
		}
		if t.Scenario != "cancel-denied" {
			t.cancelled = in.AWBs[0]
		}
		return jsonResponse(r, 200, map[string]string{"message": "Bulk Shipment cancellation is in progress."})
	}
	return fail()
}
