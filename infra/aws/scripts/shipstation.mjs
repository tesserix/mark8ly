// The runtime narrows the assumed role to one exact parameter per request.
export function stationAccess(stage, { account, region }) {
  if (stage !== "development") return undefined;
  if (account !== "737498657979" || region !== "ap-south-1")
    throw new Error("Unexpected ShipStation development target");
  const resource = `arn:aws:ssm:${region}:${account}:parameter/mark8ly/development/tenants/*/shipping/*/shipstation/*/api-key`;
  const role = `arn:aws:iam::${account}:role/mark8ly-development-shipstation-`;
  const stripeResources = ["api_key", "webhook_secret"].map(field =>
    `arn:aws:ssm:${region}:${account}:parameter/mark8ly/development/tenants/*/payment/*/stripe/test/*/${field}`);
  const stripeRole = `arn:aws:iam::${account}:role/mark8ly-development-stripe-test-`;
  const policy = (action, condition = {}, paths = resource) => ({
    Version: "2012-10-17",
    Statement: [{ Effect: "Allow", Action: [action], Resource: paths, ...condition }],
  });
  return {
    stripe: {
      readerRole: stripeRole + "reader",
      writerRole: stripeRole + "writer",
      reader: policy("ssm:GetParameter", {}, stripeResources),
      writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }, stripeResources),
    },
    environment: { SHIPSTATION_DEV: "true" },
    readerRole: role + "reader",
    writerRole: role + "writer",
    resource,
    reader: policy("ssm:GetParameter"),
    writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }),
  };
}
