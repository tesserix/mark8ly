package storefront

import (
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDefaultTimelineDescription_PartiallyFulfilledHasHumanCopy pins task-2
// FIX 3: MarkPartiallyFulfilled (internal/order/service.go) writes a
// status-changed event with no "description" field in its payload, so
// every successful two-group order falls through to
// defaultTimelineDescription's kind-string fallback. Before this fix that
// switch had no case for "partially_fulfilled", so the customer-facing
// storefront timeline rendered the raw event kind string instead of human
// copy.
func TestDefaultTimelineDescription_PartiallyFulfilledHasHumanCopy(t *testing.T) {
	got := defaultTimelineDescription("partially_fulfilled")
	require.NotEqual(t, "partially_fulfilled", got,
		"the raw event kind must never reach the customer-facing timeline")
	require.Equal(t, "Part of your order has shipped.", got)
}

// TestPartiallyFulfilled_IsNotCustomerHidden guards the other half of FIX
// 3's instruction: a customer whose parcel shipped must SEE the event, not
// have it silently filtered by customerHiddenEventKinds the way
// merchant-only operational kinds are.
func TestPartiallyFulfilled_IsNotCustomerHidden(t *testing.T) {
	for _, hidden := range customerHiddenEventKinds {
		require.NotEqual(t, "partially_fulfilled", hidden,
			"partially_fulfilled must remain visible on the customer timeline")
	}
}

func TestShippitCustomerTrackingLink(t *testing.T) {
	got := shipmentResponseFrom(shipmentRow{Carrier: "shippit", TrackingNumber: "PPDemo123"})
	require.Equal(t, "https://app.staging.shippit.com/tracking/ppdemo123", got.TrackingURL)
	require.Empty(t, shipmentResponseFrom(shipmentRow{Carrier: "shippit", TrackingNumber: "../other"}).TrackingURL)
}

func TestShippitPublicOrderShowsSelectedCourier(t *testing.T) {
	service := shipping.EncodeSelection("shippit", "AramexAuNz", "standard")
	resp := storefrontOrderResponse{
		Shipment:  &storefrontShipmentResponse{Carrier: "shippit"},
		Shipments: []storefrontShipmentResponse{{Carrier: "shippit"}, {Carrier: "local"}},
		Timeline:  []storefrontTimelineEntry{{Carrier: "shippit"}},
	}
	resp.useSelectedCourier(&service)
	require.Equal(t, "AramexAuNz", resp.Shipment.Carrier)
	require.Equal(t, "AramexAuNz", resp.Shipments[0].Carrier)
	require.Equal(t, "local", resp.Shipments[1].Carrier)
	require.Equal(t, "AramexAuNz", resp.Timeline[0].Carrier)
}

func TestStatusChangedDescription_NamesTheNewStatus(t *testing.T) {
	require.Equal(t, "Order confirmed.", statusChangedDescription("confirmed"))
	require.Equal(t, "Order cancelled.", statusChangedDescription("cancelled"))
	require.Empty(t, statusChangedDescription("unknown"), "unknown statuses fall back to the generic label")
}

// F76: after cancelling and removing shipments, the buyer timeline still read
// "Latest: Label created" (six times) plus "Pickup scheduled" and "Order
// fulfilled" for an order with nothing on its way.
func TestTimelineEntryStillTrue_DropsUndoneShipmentsAndFulfilment(t *testing.T) {
	live := map[string]bool{"keep": true}
	label := func(id string) []byte { return []byte(`{"shipment_id":"` + id + `","status":"pending"}`) }

	require.True(t, timelineEntryStillTrue("shipment_created", label("keep"), live, true))
	require.False(t, timelineEntryStillTrue("shipment_created", label("gone"), live, true), "cancelled or removed shipment")
	require.False(t, timelineEntryStillTrue("pickup_scheduled", label("gone"), live, true))
	require.True(t, timelineEntryStillTrue("shipment_delivered", label("gone"), live, true), "only label/pickup events are filtered")

	require.False(t, timelineEntryStillTrue("fulfilled", nil, live, false), "fulfilment reopened by a cancel")
	require.True(t, timelineEntryStillTrue("fulfilled", nil, live, true))

	require.True(t, timelineEntryStillTrue("shipment_created", label("gone"), nil, true), "unknown shipment state keeps everything")
	require.True(t, timelineEntryStillTrue("created", nil, live, false))
}
