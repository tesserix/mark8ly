export function shippingConnectionName(provider: string): string {
  if (provider === "mark8ly_mock_shiprocket") return "Shiprocket · Simulation";
  if (provider.startsWith("mark8ly_mock_"))
    return "Mark8ly shipping · Simulation";
  if (provider.startsWith("mark8ly_")) return "Mark8ly shipping";
  return (
    (
      {
        shippit: "Shippit",
 shipengine: "ShipStation",
        delhivery: "Delhivery",
        ninjavan: "Ninja Van",
      } as Record<string, string>
    )[provider] || provider
  );
}

export function shippingServiceName(service: string): string {
  if (!service.startsWith("ship:v1:")) return service.replace(/_/g, " ");
  try {
    const decoded: unknown = JSON.parse(
      atob(service.slice(8).replace(/-/g, "+").replace(/_/g, "/")),
    );
    if (
      Array.isArray(decoded) &&
      decoded.length === 3 &&
      typeof decoded[2] === "string"
    )
      return decoded[2].replace(/_/g, " ");
  } catch {
    /* Opaque or legacy selections must never leak into display copy. */
  }
  return "Selected shipping service";
}
