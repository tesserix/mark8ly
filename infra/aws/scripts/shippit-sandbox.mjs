const uuid = "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}";
const parameter = new RegExp(`^/mark8ly/development/tenants/(${uuid})/shipping/(${uuid})/(${uuid})/shippit/test/api-key$`);

export function shippitSandboxDeployment(stage, manifest, { region, account }) {
  if (!["development", "production"].includes(stage)) throw new Error("Unknown Shippit stage");
  const names = manifest[stage] ?? [];
  if (!Array.isArray(names) || names.length > 100 || (stage === "production" && names.length)) throw new Error("Shippit sandbox is development-only");
  const unique = new Set();
  for (const name of names) {
    const match = typeof name === "string" && name.match(parameter);
    if (!match || match.slice(1).includes("00000000-0000-0000-0000-000000000000") || unique.has(name)) throw new Error("Invalid or duplicate tenant pickup parameter");
    unique.add(name);
  }
  return {
    environment: {
      SHIPPIT_SANDBOX_STAGE: stage === "development" ? "development" : "disabled",
      SHIPPIT_SANDBOX_PARAMETERS: JSON.stringify(names),
    },
    permissions: names.length ? [{ actions: ["ssm:GetParameter"], resources: names.map(name => `arn:aws:ssm:${region}:${account}:parameter${name}`) }] : [],
  };
}
