// Contains only infrastructure metadata. Keys never enter Pulumi or Lambda environment values.
export function shippitManualDeployment(stage, manifest, { region, account }) {
  const config = manifest[stage];
  if (
    !config ||
    typeof config.enabled !== "boolean" ||
    typeof config.fulfilment_enabled !== "boolean"
  )
    throw new Error("Invalid Shippit manual setup configuration");
  if (config.fulfilment_enabled && !config.enabled)
    throw new Error("Fulfilment requires secure setup");
  if (
    config.enabled &&
    (stage !== "development" ||
      account !== "737498657979" ||
      region !== "ap-south-1")
  )
    throw new Error(
      "Shippit manual setup is development-only pending provider acceptance",
    );
  if (config.enabled && !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(config.store_id))
    throw new Error("A single development pilot store is required");
  const prefix = `/mark8ly/${stage}`;
  const credentialARN = `arn:aws:ssm:${region}:${account}:parameter${prefix}/tenants/*/shipping/${config.store_id}/*/shippit/test/*/api-key`;
  const readerRole = `arn:aws:iam::${account}:role/mark8ly-${stage}-shippit-reader`;
  const writerRole = `arn:aws:iam::${account}:role/mark8ly-${stage}-shippit-writer`;
  return {
    enabled: config.enabled,
    fulfilment: config.fulfilment_enabled,
    readerRole,
    writerRole,
    credentialARN,
    environment: config.enabled ? { SHIPPIT_READER_ROLE: readerRole, SHIPPIT_STORE_ID: config.store_id } : {},
    readerPermissions: config.enabled
      ? [{ actions: ["sts:AssumeRole"], resources: [readerRole] }]
      : [],
    writerPolicy: {
      Version: "2012-10-17",
      Statement: [
        {
          Effect: "Allow",
          Action: ["ssm:PutParameter"],
          Resource: credentialARN,
          Condition: { Bool: { "ssm:Overwrite": "false" } },
        },
      ],
    },
    readerPolicy: {
      Version: "2012-10-17",
      Statement: [
        {
          Effect: "Allow",
          Action: ["ssm:GetParameter"],
          Resource: credentialARN,
        },
      ],
    },
  };
}
