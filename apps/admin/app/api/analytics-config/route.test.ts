import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.resetModules();
  vi.unstubAllEnvs();
});

describe("analytics config route", () => {
  it("is never prerendered, so it can read the pod env", async () => {
    const route = await import("./route");
    expect(route.dynamic).toBe("force-dynamic");
  });

  it("serves the PostHog key and host supplied at runtime", async () => {
    vi.stubEnv("POSTHOG_KEY", "phc_test");
    vi.stubEnv("POSTHOG_HOST", "https://eu.i.posthog.com");
    vi.stubEnv("POSTHOG_ENVIRONMENT", "development");

    const { GET } = await import("./route");
    await expect(GET().json()).resolves.toMatchObject({
      posthogKey: "phc_test",
      posthogHost: "https://eu.i.posthog.com",
      posthogEnvironment: "development",
    });
  });

  it("reports a null PostHog key when PostHog is not configured", async () => {
    vi.stubEnv("POSTHOG_KEY", "");

    const { GET } = await import("./route");
    await expect(GET().json()).resolves.toMatchObject({ posthogKey: null });
  });

  it("no longer serves OpenPanel config", async () => {
    const { GET } = await import("./route");
    const body = await GET().json();
    expect(body).not.toHaveProperty("clientId");
  });

  it("is never cached, so a redeploy takes effect immediately", async () => {
    const { GET } = await import("./route");
    expect(GET().headers.get("cache-control")).toContain("no-store");
  });
});
