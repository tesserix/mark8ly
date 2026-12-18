// The runtime narrows the assumed role to one exact parameter per request.
export function stationAccess(stage, { account, region }) {
  if (stage !== "development") return undefined;
  if (account !== "737498657979" || region !== "ap-south-1")
    throw new Error("Unexpected ShipStation development target");
  const resource = `arn:aws:ssm:${region}:${account}:parameter/mark8ly/development/tenants/*/shipping/*/shipstation/*/api-key`;
  const role = `arn:aws:iam::${account}:role/mark8ly-development-shipstation-`;
  const policy = (action, condition = {}) => ({
    Version: "2012-10-17",
    Statement: [{ Effect: "Allow", Action: [action], Resource: resource, ...condition }],
  });
  return {
    environment: { SHIPSTATION_DEV: "true" },
    readerRole: role + "reader",
    writerRole: role + "writer",
    resource,
    reader: policy("ssm:GetParameter"),
    writer: policy("ssm:PutParameter", { Condition: { Bool: { "ssm:Overwrite": "false" } } }),
  };
}
