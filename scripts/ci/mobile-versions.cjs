// Expo 58.1.5 recommends React 19.3.0 and Sentry 8.28.x. Check the exact
// replacements here whenever the native SDK, its recommendations or our pins change.
const assert = require("node:assert/strict");
const { createRequire } = require("node:module");
const { dirname, resolve } = require("node:path");
const { readFileSync } = require("node:fs");

for (const app of ["mobile-admin", "mobile-storefront"]) {
  const load = createRequire(
    resolve(__dirname, "../../apps", app, "package.json"),
  );
  const manifest = load("./package.json");
  const sdk = JSON.parse(
    readFileSync(
      resolve(
        dirname(load.resolve("expo/package.json")),
        "bundledNativeModules.json",
      ),
      "utf8",
    ),
  );
  assert.equal(
    load("expo/package.json").version,
    "58.1.5",
    "Review mobile pins on Expo upgrades",
  );
  assert.equal(load("react-native/package.json").version, sdk["react-native"]);

  // Keep one React across native apps, their shared hooks and web workspaces.
  const pins = { react: "19.3.1", "react-dom": "19.3.1" };
  // The SDK default uses a private router-store module removed in Router 58.
  if (app === "mobile-admin") pins["@sentry/react-native"] = "8.40.2";

  for (const [name, version] of Object.entries(pins)) {
    const file = name + "/package.json";
    assert.equal(manifest.dependencies[name], version, app + ": pin " + name);
    assert.equal(load(file).version, version, app + ": installed " + name);
    assert.equal(
      load.resolve(file),
      require.resolve(file),
      app + ": duplicate " + name,
    );
  }
  assert.deepEqual(
    manifest.expo?.install?.exclude,
    Object.keys(pins).map((name) => name + "@" + sdk[name]),
  );
}
