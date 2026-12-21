import { test } from "node:test";
import assert from "node:assert/strict";
import { shippingDeployment } from "./shipping-connections.mjs";

const context = { region: "ap-south-1", account: "737498657979" };
test("simulations need no carrier credentials or IAM secret grants", () => {
  const config = shippingDeployment(
    "development",
    {
      development: [
        {
          provider: "shipengine",
          countries: ["AU"],
          mode: "test",
          simulate: true,
        },
      ],
    },
    context,
  );
  assert.equal(
    JSON.parse(config.configuration.value)[0].simulate,
    true,
  );
  assert.equal(
    config.environment.MANAGED_SHIPPING_SSM_PREFIX,
    "/mark8ly/development",
  );
  assert.deepEqual(config.permissions, []);
  assert.equal(config.configuration.path, "shipping/connections");
  assert.equal(config.environment.MANAGED_SHIPPING_CONNECTIONS, undefined);
});
test("empty shipping configuration needs no parameter and oversized metadata fails closed", () => {
  const empty = shippingDeployment("development", {}, context);
  assert.equal(empty.configuration, undefined);
  assert.deepEqual(empty.environment, {});
  assert.throws(() => shippingDeployment("development", { development: [{
    provider: "shipengine", mode: "test", simulate: true, scenario: "x".repeat(4096),
  }] }, context), /Standard parameter/);
});
test("shipping metadata rejects credential fields before it can enter infrastructure state", () => {
  const connection = { provider: "shipengine", countries: ["AU"], mode: "test", simulate: true };
  for (const extra of [{ api_key: "fixture-only" }, { secret_key: "fixture-only" }, { countries: [{ api_key: "fixture-only" }] }, { provider: { api_key: "fixture-only" } }, { scenario: { secret_key: "fixture-only" } }]) {
    assert.throws(() => shippingDeployment("development", { development: [{ ...connection, ...extra }] }, context), /metadata/);
  }
});
test("production refuses simulations and development refuses live connections", () => {
  assert.throws(() =>
    shippingDeployment(
      "production",
      {
        production: [
          {
            provider: "shipengine",
            countries: ["AU"],
            mode: "test",
            simulate: true,
          },
        ],
      },
      context,
    ),
  );
  assert.throws(() =>
    shippingDeployment(
      "development",
      {
        development: [
          {
            provider: "shipengine",
            countries: ["AU"],
            mode: "live",
            api_key_parameter: "/mark8ly/development/shipping/key",
          },
        ],
      },
      context,
    ),
  );
});
test("real connections grant GetParameter on exact configured paths only", () => {
  const config = shippingDeployment(
    "development",
    {
      development: [
        {
          provider: "shipengine",
          countries: ["AU"],
          mode: "test",
          api_key_parameter: "/mark8ly/development/shipping/shipengine/api-key",
        },
      ],
    },
    context,
  );
  assert.deepEqual(config.permissions, [
    {
      actions: ["ssm:GetParameter"],
      resources: [
        "arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/shipping/shipengine/api-key",
      ],
    },
  ]);
  for (const path of [
    "/mark8ly/production/shipping/key",
    "/mark8ly/development/shipping/*",
    "/mark8ly/development/db/marketplace-migrator-url",
  ]) {
    assert.throws(() =>
      shippingDeployment(
        "development",
        {
          development: [
            {
              provider: "shipengine",
              countries: ["AU"],
              mode: "test",
              api_key_parameter: path,
            },
          ],
        },
        context,
      ),
    );
  }
});

test("no stage ships a shipping simulator", async () => {
  const { readFileSync } = await import("node:fs");
  const manifest = JSON.parse(readFileSync(new URL("../shipping-connections.json", import.meta.url)));
  assert.equal([...manifest.development, ...manifest.production].some(c => c.simulate), false);
});

test("a Shiprocket simulation stays India-only and development-only", () => {
  const entry = { provider: "shiprocket", countries: ["IN"], mode: "test", simulate: true, scenario: "happy" };
  assert.deepEqual(shippingDeployment("development", { development: [entry] }, context).permissions, []);
  for (const override of [{ countries: ["AU"] }, { countries: ["IN", "US"] }, { simulate: false, api_key_parameter: "/mark8ly/development/shipping/key" }]) {
    assert.throws(() => shippingDeployment("development", { development: [{ ...entry, ...override }] }, context));
  }
  assert.throws(() => shippingDeployment("production", { production: [entry] }, context));
});
