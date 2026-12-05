import { describe, expect, it } from "vitest";

import { adminBaseDomain, resetSuccessSignInHref, signInHref } from "./sign-in-href";

describe("signInHref", () => {
  it("builds a canonical /login link when the returnUrl is a real slug-admin URL", () => {
    expect(signInHref("https://the-bondi-store-admin.mark8ly.com/dashboard")).toBe(
      "/login?returnUrl=https%3A%2F%2Fthe-bondi-store-admin.mark8ly.com%2Fdashboard",
    );
  });

  it("returns null when there is no returnUrl", () => {
    // Canonical /login 404s without a valid returnUrl, so the caller must
    // render guidance instead of a dead link.
    expect(signInHref(null)).toBeNull();
    expect(signInHref("")).toBeNull();
  });

  it("returns null for a returnUrl the middleware would reject", () => {
    // Canonical host is not a valid bounce-back target.
    expect(signInHref("https://admin.mark8ly.com/dashboard")).toBeNull();
    // Off-platform host must never become a login redirect target.
    expect(signInHref("https://evil.example.com/")).toBeNull();
    expect(signInHref("http://the-bondi-store-admin.mark8ly.com/")).toBeNull();
  });
});

describe("resetSuccessSignInHref", () => {
  it("hands a valid returnUrl straight back", () => {
    expect(
      resetSuccessSignInHref("https://the-bondi-store-admin.dev.mark8ly.com/dashboard", "admin.dev.mark8ly.com"),
    ).toBe("/login?returnUrl=https%3A%2F%2Fthe-bondi-store-admin.dev.mark8ly.com%2Fdashboard");
  });

  it("falls back to the canonical login on the current base domain from a slug-admin host", () => {
    expect(resetSuccessSignInHref(null, "the-bondi-store-admin.dev.mark8ly.com")).toBe(
      "https://admin.dev.mark8ly.com/login?returnUrl=https%3A%2F%2Fthe-bondi-store-admin.dev.mark8ly.com%2Fdashboard",
    );
    expect(resetSuccessSignInHref("https://evil.example.com/", "bondi-admin.mark8ly.com")).toBe(
      "https://admin.mark8ly.com/login?returnUrl=https%3A%2F%2Fbondi-admin.mark8ly.com%2Fdashboard",
    );
  });

  it("returns null on the canonical host without a returnUrl (canonical /login would 404)", () => {
    expect(resetSuccessSignInHref(null, "admin.dev.mark8ly.com")).toBeNull();
  });
});

describe("adminBaseDomain", () => {
  it("derives the base domain from the current host", () => {
    expect(adminBaseDomain("admin.dev.mark8ly.com")).toBe("dev.mark8ly.com");
    expect(adminBaseDomain("admin.mark8ly.com")).toBe("mark8ly.com");
    expect(adminBaseDomain("bondi-admin.dev.mark8ly.com")).toBe("dev.mark8ly.com");
  });

  it("falls back to mark8ly.com off-platform", () => {
    expect(adminBaseDomain("admin.example.com")).toBe("mark8ly.com");
    expect(adminBaseDomain("")).toBe("mark8ly.com");
  });
});
