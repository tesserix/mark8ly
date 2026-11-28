import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import http from "node:http";
import type { AddressInfo } from "node:net";
import sharp from "sharp";

vi.mock("./render", async (orig) => {
  const actual = await orig<typeof import("./render")>();
  return { ...actual, renderWatermarked: vi.fn(actual.renderWatermarked) };
});

vi.mock("@/lib/slug", async (orig) => {
  const actual = await orig<typeof import("@/lib/slug")>();
  return { ...actual, resolveStoreSlug: vi.fn(actual.resolveStoreSlug) };
});

import { resolveStoreSlug } from "@/lib/slug";
import { renderWatermarked } from "./render";
import { fetchBytes, handleWatermarkRequest, isAllowedLogoUrl, type WatermarkDeps, type WatermarkSource } from "./handler";

const ID = "11111111-1111-4111-8111-111111111111";
let jpeg: Buffer;

beforeAll(async () => {
  jpeg = await sharp({ create: { width: 64, height: 48, channels: 3, background: "#3366cc" } }).jpeg().toBuffer();
});

const source = (o: Partial<WatermarkSource> = {}): WatermarkSource => ({
  version: "aaaaaaaaaaa2",
  source_url: "https://storage.googleapis.com/bucket/a.jpg",
  placement: "bottom-right",
  opacity: 40,
  size: "medium",
  mark_kind: "name",
  store_name: "Sugarcoat",
  store_slug: "sugarcoat",
  ...o,
});

function deps(src: WatermarkSource | null, bytes: Record<string, Buffer> = {}) {
  const fetched: { url: string; maxBytes: number; timeoutMs: number }[] = [];
  const d: WatermarkDeps = {
    lookup: vi.fn(async () => src),
    fetchBytes: vi.fn(async (url: string, maxBytes: number, timeoutMs: number) => {
      fetched.push({ url, maxBytes, timeoutMs });
      const b = bytes[url] ?? (url === src?.source_url ? jpeg : undefined);
      if (!b) throw new Error("not found");
      return b;
    }),
  };
  return { d, fetched };
}

const req = (o: Partial<Parameters<typeof handleWatermarkRequest>[0]> = {}) => ({
  host: "sugarcoat.mark8ly.com",
  kind: "p",
  id: ID,
  version: "aaaaaaaaaaa2",
  w: "640",
  ...o,
});

describe("handleWatermarkRequest", () => {
  it("200 immutable on current version", async () => {
    const { d, fetched } = deps(source());
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(200);
    expect(res.headers.get("cache-control")).toBe("public, max-age=31536000, immutable");
    expect(res.headers.get("content-type")).toBe("image/jpeg");
    expect(res.headers.get("x-content-type-options")).toBe("nosniff");
    expect((await res.arrayBuffer()).byteLength).toBeGreaterThan(0);
    expect(d.lookup).toHaveBeenCalledWith("sugarcoat", "p", ID);
    expect(fetched).toEqual([{ url: source().source_url, maxBytes: 25_000_000, timeoutMs: 5000 }]);
  });

  it("302 on stale version keeps w", async () => {
    const { d, fetched } = deps(source());
    const res = await handleWatermarkRequest(req({ version: "aaaaaaaaaaa1", w: "640" }), d);
    expect(res.status).toBe(302);
    expect(res.headers.get("location")).toBe(`/media/p/${ID}/aaaaaaaaaaa2?w=640`);
    expect(res.headers.get("cache-control")).toBe("public, max-age=300");
    expect(fetched).toEqual([]);
  });

  it.each([
    ["missing", null, 1600],
    ["off-bucket", "700", 1080],
    ["oversize", "5000", 1600],
    ["padded", "0640", 640],
    ["garbage", "abc", 1600],
  ])("302 a %s w to the canonical width before any lookup", async (_, w, want) => {
    const { d, fetched } = deps(source());
    const res = await handleWatermarkRequest(req({ w }), d);
    expect(res.status).toBe(302);
    expect(res.headers.get("location")).toBe(`/media/p/${ID}/aaaaaaaaaaa2?w=${want}`);
    expect(res.headers.get("cache-control")).toBe("public, max-age=300");
    expect(d.lookup).not.toHaveBeenCalled();
    expect(fetched).toEqual([]);
  });

  it("404 when lookup returns null", async () => {
    const { d } = deps(null);
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("public, max-age=60");
    expect((await res.arrayBuffer()).byteLength).toBe(0);
  });

  it("404 on a bad kind without a lookup", async () => {
    const { d } = deps(source());
    const res = await handleWatermarkRequest(req({ kind: "x" }), d);
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("public, max-age=60");
    expect(d.lookup).not.toHaveBeenCalled();
  });

  it.each([
    ["dot-dot id", { id: ".." }],
    ["dot id", { id: "." }],
    ["non-uuid id", { id: "abc" }],
    ["uppercase id", { id: "AAAAAAAA-1111-4111-8111-11111111111A" }],
    ["short version", { version: "aaaa" }],
    ["uppercase version", { version: "AAAAAAAAAAA2" }],
    ["traversal version", { version: ".." }],
  ])("404 on %s before any network call", async (_, o) => {
    vi.mocked(resolveStoreSlug).mockClear();
    const { d, fetched } = deps(source());
    const res = await handleWatermarkRequest(req(o), d);
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("public, max-age=60");
    expect(resolveStoreSlug).not.toHaveBeenCalled();
    expect(d.lookup).not.toHaveBeenCalled();
    expect(fetched).toEqual([]);
  });

  it("503 when lookup throws", async () => {
    const { d } = deps(source());
    d.lookup = vi.fn(async () => {
      throw new Error("500");
    });
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(503);
    expect(res.headers.get("cache-control")).toBe("public, max-age=30");
  });

  it("503 and short cache when render throws", async () => {
    const { d } = deps(source(), { [source().source_url]: Buffer.from("not an image") });
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(503);
    expect(res.headers.get("cache-control")).toBe("public, max-age=30");
    expect((await res.arrayBuffer()).byteLength).toBe(0);
  });

  it("logo on a foreign host fails closed", async () => {
    const bad = "http://169.254.169.254/x.png";
    const { d, fetched } = deps(source({ mark_kind: "logo", logo_url: bad }));
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(503);
    expect((await res.arrayBuffer()).byteLength).toBe(0);
    expect(fetched.map((f) => f.url)).not.toContain(bad);
  });

  it("logo over 2 MB fails closed", async () => {
    const logo = "https://cdn.mark8ly.com/logo.png";
    const { d, fetched } = deps(source({ mark_kind: "logo", logo_url: logo }), { [logo]: Buffer.alloc(2_000_001) });
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(503);
    expect(fetched.find((f) => f.url === logo)).toEqual({ url: logo, maxBytes: 2_000_000, timeoutMs: 3000 });
  });

  it("logo mark renders from an allowed host", async () => {
    const logo = "https://cdn.mark8ly.com/logo.png";
    const png = await sharp({ create: { width: 20, height: 10, channels: 4, background: "#f00" } }).png().toBuffer();
    const { d } = deps(source({ mark_kind: "logo", logo_url: logo }), { [logo]: png });
    const res = await handleWatermarkRequest(req(), d);
    expect(res.status).toBe(200);
  });

  it("name mark uses slug for uncovered script", async () => {
    vi.mocked(renderWatermarked).mockClear();
    const { d } = deps(source({ store_name: "甜蜜外衣" }));
    const res = await handleWatermarkRequest(req({ w: "640" }), d);
    expect(res.status).toBe(200);
    expect(vi.mocked(renderWatermarked).mock.calls[0]![1]).toMatchObject({
      width: 640,
      placement: "bottom-right",
      size: "medium",
      opacity: 40,
      mark: { kind: "text", text: "sugarcoat" },
    });
  });
});

describe("isAllowedLogoUrl", () => {
  afterEach(() => vi.unstubAllEnvs());

  it.each([
    ["https://storage.googleapis.com/b/x.png", true],
    ["https://bucket.storage.googleapis.com/x.png", true],
    ["https://cdn.mark8ly.com/x.png", true],
    ["http://cdn.mark8ly.com/x.png", false],
    ["https://cdn.mark8ly.com:8443/x.png", false],
    ["https://evilstorage.googleapis.com/x.png", false],
    ["https://storage.googleapis.com@evil.test/x.png", false],
    ["http://169.254.169.254/x.png", false],
    ["not a url", false],
  ])("%s -> %s", (u, want) => expect(isAllowedLogoUrl(u)).toBe(want));

  it("allows local dev hosts only outside production", () => {
    vi.stubEnv("NODE_ENV", "development");
    expect(isAllowedLogoUrl("http://localhost:4443/x.png")).toBe(true);
    expect(isAllowedLogoUrl("http://fake-gcs-server:4443/x.png")).toBe(true);
    vi.stubEnv("NODE_ENV", "production");
    expect(isAllowedLogoUrl("http://localhost:4443/x.png")).toBe(false);
    expect(isAllowedLogoUrl("http://fake-gcs-server:4443/x.png")).toBe(false);
  });
});

describe("fetchBytes", () => {
  let server: http.Server;
  let base: string;
  beforeAll(async () => {
    server = http.createServer((q, s) => {
      if (q.url === "/missing") return void s.writeHead(404).end("nope");
      if (q.url === "/hang") return void s.writeHead(200).write("x");
      s.writeHead(200);
      // Stream far past any cap; a buffered reader would wait for all of it.
      const chunk = Buffer.alloc(64 * 1024);
      let n = 0;
      const pump = () => {
        while (n++ < 1000) if (!s.write(chunk)) return void s.once("drain", pump);
        s.end();
      };
      pump();
    });
    await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
    base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  });
  afterAll(() => {
    server.closeAllConnections();
    server.close();
  });

  it("returns bytes under the cap", async () => {
    await expect(fetchBytes(`${base}/big`, 100_000_000, 5000)).resolves.toHaveLength(64 * 1024 * 1000);
  });
  it("rejects once the cap is exceeded", async () => {
    await expect(fetchBytes(`${base}/big`, 100_000, 5000)).rejects.toThrow("too large");
  });
  it("rejects non-2xx", async () => {
    await expect(fetchBytes(`${base}/missing`, 1000, 5000)).rejects.toThrow("404");
  });
  it("rejects on timeout", async () => {
    await expect(fetchBytes(`${base}/hang`, 1000, 100)).rejects.toThrow();
  });
});
