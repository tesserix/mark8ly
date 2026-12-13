package simulator

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (t *Transport) delhivery(r *http.Request) *http.Response {
	bad := func(message string) *http.Response { return t.failure(r, 400, "validation_failed", message) }
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/kinko/v1/invoice/charges/.json":
		q := r.URL.Query()
		weight, _ := strconv.Atoi(q.Get("cgm"))
		if (q.Get("md") != "S" && q.Get("md") != "E") || q.Get("ss") != "Delivered" || weight <= 0 || q.Get("o_pin") == "" || q.Get("d_pin") == "" || q.Get("pt") == "" {
			return bad("md, ss, cgm, o_pin, d_pin and pt are required")
		}
		if t.Scenario == "unserviceable" {
			return jsonResponse(r, 200, []any{})
		}
		return jsonResponse(r, 200, []any{map[string]any{"total_amount": 79.5, "etd": "3-5 days", "zone": "B", "charged_weight": weight}})
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/backend/clientwarehouse/"):
		var body map[string]any
		if !readJSON(r, &body) || body["name"] == "" || body["phone"] == "" || body["pin"] == "" || body["return_address"] == "" {
			return bad("Warehouse name, phone, pin and return_address are required")
		}
		if strings.HasSuffix(r.URL.Path, "/edit/") {
			return jsonResponse(r, 404, map[string]string{"message": "ClientWarehouse matching query does not exist"})
		}
		return jsonResponse(r, 201, map[string]string{"message": "A new client warehouse has been created"})
	case r.Method == http.MethodPost && r.URL.Path == "/api/cmu/create.json":
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			return bad("Manifest requires format=json and data form fields")
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			return bad("Invalid manifest")
		}
		form, err := url.ParseQuery(string(data))
		if err != nil || form.Get("format") != "json" {
			return bad("format=json is required")
		}
		var manifest struct {
			Shipments []struct {
				Name    string  `json:"name"`
				Address string  `json:"add"`
				Pin     string  `json:"pin"`
				Order   string  `json:"order"`
				Weight  float64 `json:"weight"`
				Payment string  `json:"payment_mode"`
			} `json:"shipments"`
			Pickup struct {
				Name string `json:"name"`
			} `json:"pickup_location"`
		}
		if json.Unmarshal([]byte(form.Get("data")), &manifest) != nil || len(manifest.Shipments) != 1 || manifest.Pickup.Name == "" {
			return bad("A single shipment and registered pickup_location.name are required")
		}
		sh := manifest.Shipments[0]
		if sh.Name == "" || sh.Address == "" || sh.Pin == "" || sh.Order == "" || sh.Weight <= 0 || (sh.Payment != "Prepaid" && sh.Payment != "COD" && sh.Payment != "Pickup") {
			return bad("Manifest fields or payment_mode are invalid")
		}
		if t.Scenario == "warehouse-missing" {
			return jsonResponse(r, 200, map[string]any{"packages": []any{map[string]any{"status": "Fail", "serviceable": false, "remarks": []string{"ClientWarehouse matching query does not exist"}}}})
		}
		if t.Scenario == "invalid-address" || t.Scenario == "unserviceable" {
			return jsonResponse(r, 200, map[string]any{"packages": []any{map[string]any{"status": "Fail", "serviceable": false, "remarks": []string{"Simulation: pincode not serviceable"}}}})
		}
		tracking := TrackingNumber(t.Now(), []byte(form.Get("data")))
		return jsonResponse(r, 200, map[string]any{"upload_wbn": "SIMULATION", "packages": []any{map[string]any{"waybill": tracking, "refnum": sh.Order, "status": "Success", "serviceable": true, "remarks": []string{}}}})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/packages/json/":
		tracking := r.URL.Query().Get("waybill")
		status := t.trackingStatus(tracking)
		if status == "unknown" {
			return jsonResponse(r, 200, map[string]any{"ShipmentData": []any{}})
		}
		statusType := map[string]string{"pending": "UD", "in_transit": "UD", "out_for_delivery": "UD", "delivered": "DL", "exception": "RT"}[status]
		name := map[string]string{"pending": "Manifested", "in_transit": "In Transit", "out_for_delivery": "Dispatched", "delivered": "Delivered", "exception": "RTO"}[status]
		return jsonResponse(r, 200, map[string]any{"ShipmentData": []any{map[string]any{"Shipment": map[string]any{"AWB": tracking, "Status": map[string]any{"Status": name, "StatusType": statusType}, "Scans": []any{map[string]any{"ScanDetail": map[string]any{"ScanType": statusType, "Instructions": "Simulation: " + name, "ScannedLocation": "Simulation hub", "ScanDateTime": t.Now().Format("2006-01-02T15:04:05")}}}}}}})
	case r.Method == http.MethodGet && r.URL.Path == "/api/p/packing_slip":
		tracking := r.URL.Query().Get("wbns")
		if t.trackingStatus(tracking) == "unknown" || r.URL.Query().Get("pdf") != "true" {
			return bad("A simulated waybill and pdf=true are required")
		}
		return jsonResponse(r, 200, map[string]any{"packages": []any{map[string]string{"status": "Success", "pdf_download_link": "https://simulation.delhivery.invalid/simulation-labels/" + tracking + ".pdf"}}})
	case r.Method == http.MethodPost && r.URL.Path == "/fm/request/new/":
		var body struct {
			Warehouse string `json:"pickup_location"`
			Date      string `json:"pickup_date"`
			Time      string `json:"pickup_time"`
			Count     int    `json:"expected_package_count"`
		}
		if !readJSON(r, &body) || body.Warehouse == "" || body.Date == "" || body.Time == "" || body.Count < 1 {
			return bad("Pickup location, date, time and positive expected_package_count are required")
		}
		if t.Scenario == "duplicate-pickup" {
			return jsonResponse(r, 400, map[string]string{"message": "Pickup request already exists"})
		}
		return jsonResponse(r, 201, map[string]any{"pr_id": 100001, "pickup_date": body.Date, "pickup_time": body.Time, "pickup_location_name": body.Warehouse})
	case r.Method == http.MethodPost && r.URL.Path == "/api/p/edit":
		var body struct {
			Waybill      string `json:"waybill"`
			Cancellation string `json:"cancellation"`
		}
		if !readJSON(r, &body) || body.Waybill == "" || body.Cancellation != "true" {
			return bad("waybill and cancellation=true are required")
		}
		if t.Scenario == "cancel-denied" {
			return rawResponse(r, 200, "application/xml", []byte("<root><status>Failure</status><error>Simulation: package cannot be cancelled</error></root>"))
		}
		return rawResponse(r, 200, "application/xml", []byte("<root><status>Success</status></root>"))
	}
	return t.failure(r, 404, "not_found", "Simulation: undocumented or unsupported operation")
}
