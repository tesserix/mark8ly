import { afterEach, describe, expect, it, vi } from "vitest";

import {
  MAINTENANCE_DEFAULT_MESSAGE,
  fetchMaintenance,
  maintenanceBlocks,
  maintenanceReader,
  type MaintenanceState,
} from "@repo/ui/maintenance";
import { maintenancePageResponse } from "./maintenance-page";

const now = new Date("2026-12-24T12:00:00Z");
const on = (over: Partial<MaintenanceState> = {}): MaintenanceState => ({
  active: true,
  surfaces: ["storefront"],
  message: null,
  ends_at: null,
  ...over,
});

describe("storefront back-soon page", () => {
  it("is a 503 with Retry-After, no-store and the maintenance marker", () => {
    const res = maintenancePageResponse(on(), now);
    expect(res.status).toBe(503);
    expect(res.headers.get("Retry-After")).toBe("120");
    expect(res.headers.get("Cache-Control")).toBe("no-store");
    expect(res.headers.get("x-mark8ly-maintenance")).toBe("1");
    expect(res.headers.get("Content-Type")).toContain("text/html");
  });

  it("shows the default copy when there is no message", async () => {
    const html = await maintenancePageResponse(on(), now).text();
    expect(html).toContain(MAINTENANCE_DEFAULT_MESSAGE.replace("'", "&#39;"));
  });

  it("shows the operator's message, escaped", async () => {
    const html = await maintenancePageResponse(on({ message: "Upgrading <b>tills</b>" }), now).text();
    expect(html).toContain("Upgrading &#60;b&#62;tills&#60;/b&#62;");
    expect(html).not.toContain("<b>tills");
  });

  it("says when it should be back", async () => {
    const html = await maintenancePageResponse(on({ ends_at: "2026-12-24T14:00:00Z" }), now).text();
    expect(html).toContain("Expected back around Dec 24, 2:00 PM UTC.");
  });

  it("says it is running late once ends_at has passed, and stays closed", async () => {
    const state = on({ ends_at: "2026-12-24T11:00:00Z" });
    const html = await maintenancePageResponse(state, now).text();
    expect(html).toContain("taking a little longer than expected");
    expect(maintenanceBlocks(state, "storefront")).toBe(true);
  });

  it("sends no body to HEAD", async () => {
    expect(await maintenancePageResponse(on(), now, true).text()).toBe("");
  });
});

describe("maintenance state fails open", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("on a network error, a non-200 and a bad body", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("down")));
    expect((await fetchMaintenance("http://x/m")).active).toBe(false);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 500 })));
    expect((await fetchMaintenance("http://x/m")).active).toBe(false);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("not json")));
    expect((await fetchMaintenance("http://x/m")).active).toBe(false);
  });

  it("blocks only the surfaces named", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ ...on(), surfaces: ["admin"] })));
    const state = await fetchMaintenance("http://x/m");
    expect(maintenanceBlocks(state, "admin")).toBe(true);
    expect(maintenanceBlocks(state, "storefront")).toBe(false);
  });

  it("caches for the reader's TTL", async () => {
    const f = vi.fn().mockResolvedValue(Response.json(on()));
    vi.stubGlobal("fetch", f);
    const read = maintenanceReader("http://x/m", 30_000);
    await read();
    await read();
    expect(f).toHaveBeenCalledTimes(1);
  });
});
