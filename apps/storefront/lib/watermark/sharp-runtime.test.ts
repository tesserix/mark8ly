import { beforeAll, describe, expect, it } from "vitest";
import { mkdtempSync, readdirSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

// Gate test: sharp must render Noto Sans text (incl. Indic/Thai fallback) from the bundled fonts.
type Sharp = (typeof import("sharp"))["default"];
let sharp: Sharp;

async function render(text: string) {
  const svg = `<svg width="400" height="100"><text x="10" y="70" font-family="Noto Sans" font-size="48" fill="#000">${text}</text></svg>`;
  return sharp({ create: { width: 400, height: 100, channels: 3, background: "#fff" } })
    .composite([{ input: Buffer.from(svg) }])
    .raw()
    .toBuffer();
}

function nonWhite(raw: Buffer) {
  let n = 0;
  for (let i = 0; i < raw.length; i += 3) if ((raw[i] ?? 255) < 128) n++;
  return n;
}

beforeAll(async () => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "wm-fc-"));
  const conf = path.join(dir, "fonts.conf");
  writeFileSync(
    conf,
    `<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><dir>${path.resolve(__dirname, "../../assets/watermark-fonts")}</dir><cachedir>${dir}</cachedir></fontconfig>`,
  );
  process.env.FONTCONFIG_FILE = conf; // must precede first sharp import
  sharp = (await import("sharp")).default;
});

describe("sharp runtime", () => {
  it("bundles one SemiBold font per script plus the licence", () => {
    // Host system fonts can mask a missing bundle locally, so assert the files themselves.
    const files = readdirSync(path.resolve(__dirname, "../../assets/watermark-fonts"));
    expect(files.filter((f) => f.endsWith(".ttf")).length).toBeGreaterThanOrEqual(10);
    expect(files).toContain("OFL.txt");
    expect(files).toContain("fonts.conf");
  });

  it("sharp renders SVG text in Latin, Devanagari and Thai", async () => {
    for (const t of ["Sugarcoat", "सुगरकोट", "ชูก้าร์โค้ท"]) {
      expect(nonWhite(await render(t)), t).toBeGreaterThan(500);
    }
    const dev = await render("सुगरकोट");
    const tofu = await render("□□□");
    expect(Buffer.compare(dev, tofu)).not.toBe(0);
  });
});
