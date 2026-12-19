package shipping

import "strings"

// Only these human-readable states are safe to return to a shopper. Tracking
// setup can be completed before a courier has received the parcel.
func (d easyDraft) deliveryUpdate() string {
	if d.State == "cancelled" || d.State == "canceled" || d.Label == "cancelled" || d.Label == "canceled" {
		return "Shipment cancelled"
	}
	switch strings.ToLower(d.Delivery) {
	case "delivered":
		return "Delivered"
	case "out_for_delivery":
		return "Out for delivery"
	case "in_transit", "transit", "shipped", "picked_up":
		return "In transit"
	case "exception", "failed_attempt", "undeliverable", "failed_delivery":
		return "Delivery exception"
	case "returned", "returned_to_sender":
		return "Returned to sender"
	case "return_to_sender", "returning":
		return "Returning to sender"
	case "available_for_pickup":
		return "Ready for collection"
	case "cancelled", "canceled":
		return "Shipment cancelled"
	case "", "not_created", "pending", "created", "info_received", "pre_transit":
	default:
		return "Shipment update unavailable"
	}
	switch d.Pickup {
	case "picked_up", "collected":
		return "In transit"
	case "scheduled", "confirmed":
		return "Pickup scheduled"
	case "requested", "pending":
		return "Pickup requested"
	case "cancelled", "canceled":
		return "Pickup cancelled"
	}
	if d.Label == "generated" {
		return "Label created"
	}
	return "Preparing shipment"
}
