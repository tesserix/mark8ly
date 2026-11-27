import { beforeAll, describe, expect, it } from "vitest";
import { mkdtempSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

type Sharp = (typeof import("sharp"))["default"];
type Render = typeof import("./render");
let sharp: Sharp;
let r: Render;

beforeAll(async () => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "wm-fc-"));
  const conf = path.join(dir, "fonts.conf");
  writeFileSync(
    conf,
    `<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><dir>${path.resolve(__dirname, "../../assets/watermark-fonts")}</dir><cachedir>${dir}</cachedir></fontconfig>`,
  );
  process.env.FONTCONFIG_FILE = conf; // must precede first sharp import
  sharp = (await import("sharp")).default;
  r = await import("./render");
});

const opts = { placement: "bottom-right", size: "large", opacity: 1 } as const;
const text = { kind: "text", text: "Sugarcoat" } as const;

describe("snapWidth", () => {
  it.each([
    [null, 1600],
    ["abc", 1600],
    ["0", 1600],
    ["100", 256],
    ["256", 256],
    ["700", 1080],
    ["5000", 1600],
  ])("%s -> %s", (w, want) => expect(r.snapWidth(w)).toBe(want));
});

describe("pickMarkText", () => {
  it("keeps supported scripts, falls back to slug otherwise", () => {
    expect(r.pickMarkText("सुगरकोट", "slug")).toBe("सुगरकोट");
    expect(r.pickMarkText("ชูก้าร์โค้ท", "slug")).toBe("ชูก้าร์โค้ท");
    expect(r.pickMarkText("Café Noël", "slug")).toBe("Café Noël");
    expect(r.pickMarkText("糖衣", "slug")).toBe("slug");
    expect(r.pickMarkText("   ", "slug")).toBe("slug");
    expect(r.pickMarkText("", "slug")).toBe("slug");
  });
});

describe("renderWatermarked", () => {
  it("PNG stays PNG with alpha", async () => {
    const src = await sharp({ create: { width: 2000, height: 1000, channels: 4, background: { r: 0, g: 0, b: 0, alpha: 0 } } }).png().toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 1600, mark: text });
    expect(out.contentType).toBe("image/png");
    const m = await sharp(out.body).metadata();
    expect(m.hasAlpha).toBe(true);
    expect(m.width).toBe(1600);
  });

  it("JPEG capped and marked", async () => {
    const src = await sharp({ create: { width: 3000, height: 2000, channels: 3, background: "#808080" } }).jpeg().toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 640, mark: text });
    expect(out.contentType).toBe("image/jpeg");
    const plain = await sharp(src).resize({ width: 640, height: 640, fit: "inside" }).jpeg().toBuffer();
    const m = await sharp(out.body).metadata();
    expect(Math.max(m.width!, m.height!)).toBe(640);
    const region = { left: Math.floor(m.width! * 0.55), top: Math.floor(m.height! * 0.8), width: Math.floor(m.width! * 0.4), height: Math.floor(m.height! * 0.18) };
    const a = await sharp(out.body).extract(region).raw().toBuffer();
    const b = await sharp(plain).extract(region).raw().toBuffer();
    let d = 0;
    for (let i = 0; i < a.length; i++) d += Math.abs(a[i]! - b[i]!);
    expect(d / a.length).toBeGreaterThan(2);
  });

  it("no upscaling", async () => {
    const src = await sharp({ create: { width: 300, height: 200, channels: 3, background: "#fff" } }).png().toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 1600, mark: text });
    expect((await sharp(out.body).metadata()).width).toBe(300);
  });

  it("throws on garbage", async () => {
    await expect(r.renderWatermarked(Buffer.from("not an image"), { ...opts, width: 640, mark: text })).rejects.toThrow();
  });

  it("logo mark renders from an SVG logo", async () => {
    const png = await r.prepareLogo(Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="red"/></svg>'));
    expect((await sharp(png).metadata()).format).toBe("png");
    const src = await sharp({ create: { width: 800, height: 600, channels: 3, background: "#fff" } }).jpeg().toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 640, mark: { kind: "logo", png } });
    expect(out.contentType).toBe("image/jpeg");
  });

  it("flattens transparent non-PNG sources onto white", async () => {
    const src = await sharp({ create: { width: 400, height: 300, channels: 4, background: { r: 0, g: 0, b: 0, alpha: 0 } } }).webp().toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 400, mark: { kind: "text", text: " " } });
    expect(out.contentType).toBe("image/jpeg");
    const { data } = await sharp(out.body).extract({ left: 0, top: 0, width: 50, height: 50 }).raw().toBuffer({ resolveWithObject: true });
    expect(data[0]).toBeGreaterThan(240);
  });

  it("portrait is capped on height too", async () => {
    const src = await sharp({ create: { width: 1000, height: 3000, channels: 3, background: "#888" } }).jpeg().toBuffer();
    const m = await sharp((await r.renderWatermarked(src, { ...opts, width: 640, mark: text })).body).metadata();
    expect(m.height).toBe(640);
  });

  it("encodes JPEG once (output equals a single mozjpeg q82 encode of the resized pixels)", async () => {
    const noise = Buffer.alloc(800 * 600 * 3);
    for (let i = 0; i < noise.length; i++) noise[i] = (i * 2654435761) >>> 24;
    const src = await sharp(noise, { raw: { width: 800, height: 600, channels: 3 } }).jpeg({ quality: 95 }).toBuffer();
    const out = await r.renderWatermarked(src, { ...opts, width: 800, mark: { kind: "text", text: " " } });
    // Top-left is far from the bottom-right mark: compare against a single-encode reference.
    const ref = await sharp(src).jpeg({ quality: 82, mozjpeg: true }).toBuffer();
    const region = { left: 0, top: 0, width: 200, height: 150 };
    const a = await sharp(out.body).extract(region).raw().toBuffer();
    const b = await sharp(ref).extract(region).raw().toBuffer();
    let d = 0;
    for (let i = 0; i < a.length; i++) d += Math.abs(a[i]! - b[i]!);
    expect(d / a.length).toBeLessThan(1);
  });
});

describe("prepareLogo safety", () => {
  const svg = (attrs: string, body = "") => Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ${attrs}>${body}</svg>`);

  it("rejects an oversize SVG before rasterising", async () => {
    await expect(r.prepareLogo(svg('width="16000" height="16000"', '<rect width="10" height="10"/>'))).rejects.toThrow();
  });

  it("rejects external references and entities", async () => {
    for (const body of ['<image href="file:///etc/hosts" width="10" height="10"/>', '<image xlink:href="http://example.invalid/x.png" width="10" height="10"/>']) {
      await expect(r.prepareLogo(svg('width="20" height="20"', body))).rejects.toThrow("unsafe logo svg");
    }
    await expect(r.prepareLogo(Buffer.from('<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/hosts">]><svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"/>'))).rejects.toThrow("unsafe logo svg");
  });

  it("rejects a gzipped SVG (svgz) so compression cannot hide an external ref", async () => {
    const { gzipSync } = await import("node:zlib");
    const gz = gzipSync(svg('width="20" height="20"', '<image href="http://example.invalid/x.png" width="10" height="10"/>'));
    await expect(r.prepareLogo(gz)).rejects.toThrow("unsafe logo svg");
  });

  it("rejects logos over 2,000,000 bytes so padding cannot push a ref past the scan", async () => {
    const pad = `<!--${"x".repeat(2_000_000)}-->`;
    const big = svg('width="20" height="20"', `${pad}<image href="http://example.invalid/x.png" width="10" height="10"/>`);
    expect(big.length).toBeGreaterThan(2_000_000);
    await expect(r.prepareLogo(big)).rejects.toThrow("unsafe logo svg");
  });

  it("allows fragment refs", async () => {
    await expect(r.prepareLogo(svg('width="20" height="20"', '<defs><rect id="a" width="5" height="5"/></defs><use href="#a"/>'))).resolves.toBeInstanceOf(Buffer);
  });
});
