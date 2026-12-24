package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var shippitID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type shippitOrder struct {
	Invoice        string `json:"retailer_invoice"`
	Reference      string `json:"retailer_reference"`
	State          string `json:"state"`
	TrackingNumber string `json:"tracking_number"`
	Status         string `json:"status"`
	Courier        string `json:"courier_allocation"`
	ManifestID     int64  `json:"manifest_id"`
}

func (c *ShippitCarrier) ProviderName() string         { return "shippit" }
func (c *ShippitCarrier) SupportedCountries() []string { return []string{"AU"} }
func (c *ShippitCarrier) order(ctx context.Context, id string) (shippitOrder, error) {
	var out shippitOrder
	if !shippitID.MatchString(id) {
		return out, errors.New("shippit: invalid shipment identifier")
	}
	data, err := c.rawRequest(ctx, http.MethodGet, "/orders/"+id, nil)
	if err != nil {
		return out, err
	}
	// GET /orders can return a bare order without a tracking number. Callers
	// must verify the nested label, tracking response or stored references.
	var raw struct {
		shippitOrder
		Response json.RawMessage `json:"response"`
		Error    json.RawMessage `json:"error"`
		Success  *bool           `json:"success"`
	}
	if json.Unmarshal(data, &raw) == nil && raw.Response == nil && raw.Error == nil && (raw.Success == nil || *raw.Success) && raw.State != "" && raw.Reference != "" && raw.Invoice != "" && raw.Courier != "" {
		out = raw.shippitOrder
		out.Status = out.State
		if out.TrackingNumber == "" {
			return out, nil
		}
	} else if err := decodeShippitResponse(data, &out); err != nil {
		return out, err
	}
	if out.TrackingNumber != id {
		return out, errors.New("shippit: shipment identity mismatch")
	}
	return out, nil
}
func (c *ShippitCarrier) CancelShipment(ctx context.Context, id string) error {
	order, err := c.order(ctx, id)
	if err != nil {
		return err
	}
	if order.TrackingNumber != id {
		return errors.New("shippit: cancellation requires verified tracking number")
	}
	var out shippitOrder
	if err := c.request(ctx, http.MethodDelete, "/orders/"+id, nil, &out); err != nil {
		return err
	}
	if out.TrackingNumber != id || shippitStatus(out.Status) != "cancelled" {
		return errors.New("shippit: cancellation not confirmed")
	}
	return nil
}
func shippitStatus(status string) string {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(status)), " ", "_") {
	case "order_placed", "despatch_in_progress", "awaiting_payment", "awaiting_confirmation":
		return "pending"
	case "ready_for_pick_up", "ready_for_pickup":
		return "ready_for_pickup"
	case "in_transit", "picked_up":
		return "in_transit"
	case "with_driver", "out_for_delivery":
		return "out_for_delivery"
	case "completed", "delivered":
		return "delivered"
	case "cancelled", "canceled":
		return "cancelled"
	case "lost", "damaged", "delivery_attempted", "delivery_failed", "delivery_exception", "exception", "returned_to_sender", "return_to_sender":
		return "exception"
	default:
		return ""
	}
}
func (c *ShippitCarrier) GetTracking(ctx context.Context, id string) (*Tracking, error) {
	order, err := c.order(ctx, id)
	if err != nil {
		return nil, err
	}
	var out struct {
		TrackingNumber string `json:"tracking_number"`
		Success        bool   `json:"success"`
		Track          []struct {
			Status    string          `json:"status"`
			Date      string          `json:"date"`
			Timestamp json.RawMessage `json:"timestamp"`
		} `json:"track"`
	}
	if err = c.request(ctx, http.MethodGet, "/orders/"+id+"/tracking", nil, &out); err != nil {
		return nil, err
	}
	if !out.Success || out.TrackingNumber != id {
		return nil, errors.New("shippit: invalid tracking response")
	}
	events := make([]TrackingEvent, 0, len(out.Track))
	for _, event := range out.Track {
		status := shippitStatus(event.Status)
		if status == "" {
			continue
		}
		if len(event.Date) < 10 {
			return nil, errors.New("shippit: invalid tracking timestamp")
		}
		date, err := time.Parse("2006-01-02", event.Date[:10])
		if err != nil {
			return nil, errors.New("shippit: invalid tracking timestamp")
		}
		raw := strings.Trim(string(event.Timestamp), "\"")
		seconds, err := strconv.Atoi(raw)
		if err != nil {
			clock, parseErr := time.Parse("15:04:05", raw)
			if parseErr != nil {
				return nil, errors.New("shippit: invalid tracking timestamp")
			}
			seconds = clock.Hour()*3600 + clock.Minute()*60 + clock.Second()
		}
		if seconds < 0 || seconds >= 86400 {
			return nil, errors.New("shippit: invalid tracking timestamp")
		}
		events = append(events, TrackingEvent{Status: status, Description: event.Status, Timestamp: date.Add(time.Duration(seconds) * time.Second)})
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Timestamp.Before(events[j].Timestamp) })
	status := shippitStatus(order.Status)
	if (status == "" || order.TrackingNumber == "") && len(events) > 0 {
		status = events[len(events)-1].Status
	}
	if status == "" {
		return nil, errors.New("shippit: tracking status not recognized")
	}
	return &Tracking{TrackingNumber: id, Status: status, Events: events}, nil
}

var ErrShippitLabelPending = errors.New("shippit: label still processing")

// Shippit's guidance: after creating an order, poll the label about once a
// second, up to 8 times, while it answers "not ready".
var (
	shippitLabelPoll  = time.Second
	shippitLabelTries = 8
)

type shippitLabel struct {
	QualifiedURL string `json:"qualified_url"`
	Order        struct {
		TrackingNumber string `json:"tracking_number"`
		Documents      struct {
			ShippingLabel struct {
				URL string `json:"url"`
			} `json:"shipping_label"`
		} `json:"documents"`
	} `json:"order"`
}

func (c *ShippitCarrier) label(ctx context.Context, id string, requireIdentity bool) (string, error) {
	var out shippitLabel
	if !shippitID.MatchString(id) {
		return "", errors.New("shippit: invalid shipment identifier")
	}
	// Retry only the existing label lookup. An uncertain creation or booking
	// must never be replayed as part of this wait.
	for attempt := 0; ; attempt++ {
		err := c.request(ctx, http.MethodGet, "/orders/"+id+"/label", nil, &out)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrShippitLabelPending) || attempt >= shippitLabelTries-1 {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(shippitLabelPoll):
		}
	}
	if (requireIdentity || out.Order.TrackingNumber != "") && out.Order.TrackingNumber != id {
		return "", errors.New("shippit: label identity mismatch")
	}
	target := out.QualifiedURL
	if target == "" {
		target = out.Order.Documents.ShippingLabel.URL
	}
	if !shippitDocumentURL(target) {
		return "", errors.New("shippit: label document unavailable")
	}
	return target, nil
}
func shippitDocumentURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	switch u.Hostname() {
	case "shippit-web-staging.s3.ap-southeast-2.amazonaws.com", "shippit-staging.s3.amazonaws.com", "shippit-web-staging.s3.amazonaws.com", "shippit.s3.ap-southeast-2.amazonaws.com":
		return strings.HasPrefix(u.Path, "/uploads/")
	}
	return false
}

// ShippitTrackingURL builds a public link without passing credentials or
// accepting a provider-controlled destination. Only staging is enabled.
func ShippitTrackingURL(id string) string {
	if !shippitID.MatchString(id) {
		return ""
	}
	return "https://app.staging.shippit.com/tracking/" + strings.ToLower(id)
}
