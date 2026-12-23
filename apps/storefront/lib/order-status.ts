// One plain-language status for the buyer instead of two internal ones
// ("Order: confirmed", "Payment: paid") that disagree once it's delivered.
export function customerOrderStatus(
  status: string,
  payment: string,
  shipment: string | null,
): { text: string; tone: "success" | "warning" | "neutral" } {
  if (status === "cancelled") return { text: "Cancelled", tone: "neutral" };
  if (payment === "refunded") return { text: "Refunded", tone: "neutral" };
  if (payment === "partially_refunded") return { text: "Partially refunded", tone: "neutral" };
  if (payment === "pending") return { text: "Awaiting payment", tone: "warning" };
  if (shipment === "delivered") return { text: "Delivered", tone: "success" };
  if (shipment === "exception") return { text: "Delivery problem", tone: "warning" };
  if (shipment) return { text: "On its way", tone: "success" };
  return { text: "Confirmed", tone: "success" };
}

// The confirmation page thanks the buyer only while the order is new;
// once it has shipped, been cancelled or refunded, that copy reads wrong.
export function isJustPlaced(status: string, payment: string, shipment: string | null): boolean {
  const { text } = customerOrderStatus(status, payment, shipment);
  return text === "Confirmed" || text === "Awaiting payment";
}

// Only an unpaid order needs the payment box; refunded orders were paid.
export function needsPaymentPrompt(paymentStatus: string): boolean {
  return paymentStatus === "pending" || paymentStatus === "failed";
}

// Toast after a shopper cancels: only a paid order has a refund to talk about.
export function cancelToastDescription(paid: boolean): string {
  return paid
    ? "Your refund goes back to your original payment method. Banks usually take 5–7 working days to show it."
    : "You weren't charged for this order.";
}
