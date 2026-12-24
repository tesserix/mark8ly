// Pure display helpers for shipping rates and tracking, kept out of the
// components because storefront vitest only runs lib/** and app/** in node.

export function humanizeService(service: string): string {
  const map: Record<string, string> = {
    ground: "Standard Ground",
    express: "Express",
    priority: "Priority",
    economy: "Economy",
    overnight: "Overnight",
    two_day: "2-Day Shipping",
    standard: "Standard Shipping",
  };
  const key = service.toLowerCase().replace(/[\s-]+/g, "_");
  return (
    map[key] ??
    service.charAt(0).toUpperCase() + service.slice(1).replace(/_/g, " ")
  );
}

export function deliveryNote(rate: {provider?: string; international?: boolean}) {
  return rate.provider === "easyship" && rate.international
    ? "Import duties may apply separately."
    : null;
}

export function customerCarrier(carrier: string) {
  const names: Record<string,string> = {
    shippit: "Delivery", easyship: "Delivery", aramexaunz: "Aramex",
    couriersplease: "CouriersPlease", alliedexpressovernight: "Allied Express Overnight",
    tnt: "TNT", tntovernightexpress: "TNT Overnight Express",
  };
  return names[carrier.toLowerCase()] ?? carrier;
}

export function rateLabel(rate: {
  carrier?: string;
  service: string;
  name?: string;
  service_name?: string;
  simulation?: boolean;
  provider?: string;
  tier?: string;
}): string {
  const label = rate.name || humanizeService(rate.service_name || rate.service);
  if (rate.tier && rate.name) return rate.simulation ? `Simulation · ${rate.name}` : rate.name;
  if (rate.provider === "mark8ly_mock_shiprocket") return `Simulation · Shiprocket · ${label}`;
  if (rate.provider === "easyship") return rate.name || rate.service_name || "Delivery";
  if (rate.provider === "shippit") {
    const courier = customerCarrier(rate.carrier || "Delivery");
    return rate.name || rate.service_name ? `${courier} · ${label}` : courier;
  }
  if (rate.provider === "mark8ly_mock_shipengine") return `Simulation · ShipStation · ${label}`;
  return rate.simulation ? `Simulation · ${label}` : label;
}

export function rateEstimate(rate: {
  estimate?: string;
  estimated_days?: number;
  tier?: string;
  provider?: string;
  carrier?: string;
  service_name?: string;
}): string | null {
  if (rate.estimate) return rate.estimate;
  const d = rate.estimated_days ?? 0;
  if (!rate.tier) return d > 0 ? `Est. ${d} business day${d !== 1 ? "s" : ""}` : null;
  const days = d > 0 ? (d === 1 ? "Next business day" : `${d} business days`) : null;
  // Grouped by speed: say which courier carries it, under the speed.
  const courier = rate.provider === "shippit"
    ? customerCarrier(rate.carrier || "")
    : rate.service_name?.includes(" · ")
      ? rate.service_name.split(" · ")[0]!
      : customerCarrier(rate.carrier || "");
  return [days, courier].filter(Boolean).join(" · ") || null;
}

export function trackingHref(shipment: {
  tracking_url?: string;
}): string | null {
  const u = shipment.tracking_url;
  return u && u.startsWith("https://") ? u : null;
}

/** A rate that costs nothing, e.g. once the free-shipping threshold is met. */
export function isFreeRate(rate: { price: string }): boolean {
  return /^0+(?:\.0+)?$/.test(rate.price.trim());
}

/**
 * True for a store in Own delivery mode: /shipping-options then returns one
 * "own" entry listing the seller's option names, and checkout must not talk
 * about carriers or live rates.
 */
export function isOwnDelivery(
  options: readonly { carrier: string }[],
): boolean {
  return options.length > 0 && options.every((o) => o.carrier === "own");
}

// prettyCarrier maps a lowercase carrier slug (shipengine, delhivery, …)
// to the display name the carrier uses in its own marketing. Falls
// back to a capitalized version for unknown providers.
export function prettyCarrier(slug: string): string {
  if (slug === "mark8ly_mock_shiprocket") return "Shiprocket (simulation)";
  if (slug === "mark8ly_mock_shipengine") return "ShipStation (simulation)";
  if (slug.startsWith("mark8ly_")) return "Mark8ly shipping";
  const map: Record<string, string> = {
    own: "Store delivery",
    shipengine: "ShipStation",
    delhivery: "Delhivery",
    ninjavan: "Ninja Van",
    fedex: "FedEx",
    dhl: "DHL",
    ups: "UPS",
    usps: "USPS",
    auspost: "Australia Post",
    australia_post: "Australia Post",
  };
  if (map[slug]) return map[slug];
  return slug.charAt(0).toUpperCase() + slug.slice(1);
}
