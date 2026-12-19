// The runtime narrows the assumed role to one exact parameter per request.
export function stationAccess(stage, { account, region }) {
  if (stage !== "development" && stage !== "production") return undefined;
  const production = stage === "production";
  const mode = production ? "live" : "test";
  if (account !== (production ? "838547582458" : "737498657979") || region !== "ap-south-1")
    throw new Error("Unexpected merchant credential target");
  const resource = `arn:aws:ssm:${region}:${account}:parameter/mark8ly/${stage}/tenants/*/shipping/*/shipstation/*/api-key`;
  const role = `arn:aws:iam::${account}:role/mark8ly-${stage}-shipstation-`;
  const easyshipResource = resource.replace("/shipstation/", "/easyship/");
  const easyshipRole = role.replace("-shipstation-", "-easyship-");
  const stripeResources = ["api_key", "webhook_secret"].map(field =>
    `arn:aws:ssm:${region}:${account}:parameter/mark8ly/${stage}/tenants/*/payment/*/stripe/${mode}/*/${field}`);
  const stripeRole = `arn:aws:iam::${account}:role/mark8ly-${stage}-stripe-${mode}-`;
  const policy = (action, condition = {}, paths = resource) => ({
    Version: "2012-10-17",
    Statement: [{ Effect: "Allow", Action: [action], Resource: paths, ...condition }],
  });
  return {
    easyship: {
      readerRole: easyshipRole + "reader",
      writerRole: easyshipRole + "writer",
      reader: policy("ssm:GetParameter", {}, easyshipResource),
      writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }, easyshipResource),
    },
    stripe: {
      mode,
      readerRole: stripeRole + "reader",
      writerRole: stripeRole + "writer",
      reader: policy("ssm:GetParameter", {}, stripeResources),
      writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }, stripeResources),
    },
    environment: { SHIP_STAGE: stage },
    readerRole: role + "reader",
    writerRole: role + "writer",
    resource,
    reader: policy("ssm:GetParameter"),
    writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }),
  };
}

// Targeted migration and origin-proof passes leave MarketplaceAdmin untouched.
// SST's URL getter throws for resources outside the target that have no prior
// state. The full rollout must still resolve every configured IAM-only URL.
export function provisionerEnvironment(pass, station, shippit) {
  if (pass === "partial") return {};
  return {
    ...(station ? { SHIPSTATION_PROVISIONER_URL: station.url } : {}),
    ...(shippit ? { SHIPPIT_PROVISIONER_URL: shippit.url } : {}),
  };
}
