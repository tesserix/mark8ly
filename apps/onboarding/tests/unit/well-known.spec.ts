import { test, expect } from "@playwright/test";

import { GET as aasa } from "../../app/.well-known/apple-app-site-association/route";
import { GET as assetlinks } from "../../app/.well-known/assetlinks.json/route";

/**
 * Passkeys for the mobile admin need mark8ly.com to vouch for the app on both
 * platforms. A redirect or a wrong content type makes the OS reject the file.
 */

test("AASA lists the admin app under webcredentials", async () => {
  const res = aasa();
  expect(res.status).toBe(200);
  expect(res.headers.get("content-type")).toContain("application/json");
  expect(await res.json()).toEqual({
    webcredentials: { apps: ["2CRHRRYBPL.com.mark8ly.admin"] },
  });
});

test("assetlinks grants get_login_creds to com.mark8ly.admin", async () => {
  const prev = process.env.ANDROID_ADMIN_CERT_SHA256;
  process.env.ANDROID_ADMIN_CERT_SHA256 = "AA:BB, CC:DD,,";
  try {
    const res = assetlinks();
    expect(res.status).toBe(200);
    expect(res.headers.get("content-type")).toContain("application/json");
    expect(await res.json()).toEqual([
      {
        relation: ["delegate_permission/common.get_login_creds"],
        target: {
          namespace: "android_app",
          package_name: "com.mark8ly.admin",
          sha256_cert_fingerprints: ["AA:BB", "CC:DD"],
        },
      },
    ]);
  } finally {
    if (prev === undefined) delete process.env.ANDROID_ADMIN_CERT_SHA256;
    else process.env.ANDROID_ADMIN_CERT_SHA256 = prev;
  }
});

test("assetlinks is empty without fingerprints", async () => {
  const prev = process.env.ANDROID_ADMIN_CERT_SHA256;
  process.env.ANDROID_ADMIN_CERT_SHA256 = "";
  try {
    expect(await assetlinks().json()).toEqual([]);
  } finally {
    if (prev === undefined) delete process.env.ANDROID_ADMIN_CERT_SHA256;
    else process.env.ANDROID_ADMIN_CERT_SHA256 = prev;
  }
});
