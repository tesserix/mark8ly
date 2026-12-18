import path from "node:path";

const metadataFields = new Set(["provider", "countries", "mode", "simulate", "scenario", "api_key_parameter", "secret_key_parameter"]);

// Only metadata enters Lambda/ECS configuration. Credential values stay in SSM.
export function shippingDeployment(stage, manifest, { region, account }) {
  if (!["development", "production"].includes(stage))
    throw new Error("Unknown shipping stage");
  const connections = manifest[stage] ?? [];
  if (!Array.isArray(connections))
    throw new Error("Shipping connections must be a list");
  const prefix = `/mark8ly/${stage}`;
  const resources = new Set();
  for (const connection of connections) {
    if (!connection || typeof connection !== "object" || Array.isArray(connection) ||
      Object.keys(connection).some(key => !metadataFields.has(key)) ||
      Object.entries(connection).some(([key, value]) => key !== "countries" &&
        typeof value !== (key === "simulate" ? "boolean" : "string")) ||
      (connection.countries !== undefined && (!Array.isArray(connection.countries) ||
        connection.countries.some(country => typeof country !== "string" || !/^[A-Z]{2}$/.test(country)))))
      throw new Error("Shipping configuration must contain only connection metadata");
    if (stage === "development" && connection.mode !== "test")
      throw new Error("Development shipping must use test mode");
    if (connection.provider === "shiprocket" &&
        (stage !== "development" || !connection.simulate ||
         connection.countries?.length !== 1 || connection.countries[0] !== "IN"))
      throw new Error("Shiprocket requires the India development simulation");
    if (connection.simulate) {
      if (
        stage === "production" ||
        connection.api_key_parameter ||
        connection.secret_key_parameter
      )
        throw new Error(
          "Simulations are development-only and cannot read credentials",
        );
      continue;
    }
    if (!connection.api_key_parameter)
      throw new Error("Shipping API key parameter is required");
    for (const name of [
      connection.api_key_parameter,
      connection.secret_key_parameter,
    ].filter(Boolean)) {
      if (
        !name.startsWith(`${prefix}/shipping/`) ||
        path.posix.normalize(name) !== name ||
        /[*?\s]/.test(name)
      )
        throw new Error(
          "Shipping parameter must be an exact path in this stage",
        );
      resources.add(`arn:aws:ssm:${region}:${account}:parameter${name}`);
    }
  }
  const value = JSON.stringify(connections);
  if (Buffer.byteLength(value, "utf8") > 4096)
    throw new Error("Shipping metadata exceeds a free Standard parameter");
  return {
    configuration: connections.length
      ? { path: "shipping/connections", value }
      : undefined,
    environment: connections.length
      ? { MANAGED_SHIPPING_SSM_PREFIX: prefix }
      : {},
    permissions: resources.size
      ? [{ actions: ["ssm:GetParameter"], resources: [...resources] }]
      : [],
  };
}
