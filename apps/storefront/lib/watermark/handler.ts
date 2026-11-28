import type { WatermarkPlacement, WatermarkSize } from "@repo/ui/watermark";

import { resolveStoreSlug } from "@/lib/slug";

import { pickMarkText, prepareLogo, renderWatermarked } from "./render";
import { snapWidth } from "./widths";

/** GET /internal/watermark-source/:slug/:kind/:id (marketplace-api internalsvc/watermark_source.go). */
export type WatermarkSource = {
  version: string;
  source_url: string;
  placement: WatermarkPlacement;
  opacity: number;
  size: WatermarkSize;
  mark_kind: "logo" | "name";
  logo_url?: string;
  store_name: string;
  store_slug: string;
};

export type WatermarkDeps = {
  /** null on 404; throws on anything else. */
  lookup(slug: string, kind: string, id: string): Promise<WatermarkSource | null>;
  fetchBytes(url: string, maxBytes: number, timeoutMs: number): Promise<Buffer>;
};

export const LOGO_HOSTS = ["storage.googleapis.com", "cdn.mark8ly.com"];
const DEV_LOGO_HOSTS = ["localhost", "fake-gcs-server"];

const SOURCE_MAX_BYTES = 25_000_000;
const SOURCE_TIMEOUT_MS = 5000;
const LOGO_MAX_BYTES = 2_000_000;
const LOGO_TIMEOUT_MS = 3000;
const KINDS = new Set(["p", "m"]);
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/; // lowercase only, as marketplace-api emits
const VERSION = /^[0-9a-f]{12}$/; // watermark.Version: 12 hex chars of a sha256

export function isAllowedLogoUrl(u: string): boolean {
  let url: URL;
  try {
    url = new URL(u);
  } catch {
    return false;
  }
  if (url.username || url.password) return false;
  const h = url.hostname;
  if (url.protocol === "https:" && !url.port && (LOGO_HOSTS.includes(h) || h.endsWith(".storage.googleapis.com"))) return true;
  return process.env.NODE_ENV !== "production" && (url.protocol === "http:" || url.protocol === "https:") && DEV_LOGO_HOSTS.includes(h);
}

/** Fetch with a byte cap enforced while streaming and a whole-request timeout. Rejects non-2xx. */
export async function fetchBytes(url: string, maxBytes: number, timeoutMs: number): Promise<Buffer> {
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(new Error("fetch timeout")), timeoutMs);
  try {
    const res = await fetch(url, { signal: ac.signal, cache: "no-store", redirect: "error" });
    if (!res.ok || !res.body) throw new Error(`fetch ${res.status}`);
    if (Number(res.headers.get("content-length")) > maxBytes) throw new Error("fetch too large");
    const chunks: Uint8Array[] = [];
    let total = 0;
    for await (const chunk of res.body) {
      total += chunk.byteLength;
      if (total > maxBytes) throw new Error("fetch too large");
      chunks.push(chunk);
    }
    return Buffer.concat(chunks);
  } finally {
    clearTimeout(timer);
    ac.abort(); // releases the connection when we bailed mid-stream
  }
}

const empty = (status: number, maxAge: number, extra: Record<string, string> = {}) =>
  new Response(null, { status, headers: { "Cache-Control": `public, max-age=${maxAge}`, ...extra } });

export async function handleWatermarkRequest(
  r: { host: string | null; kind: string; id: string; version: string; w: string | null },
  deps: WatermarkDeps,
): Promise<Response> {
  // Validate before any network call: an id like ".." would otherwise reshape the internal lookup URL.
  if (!KINDS.has(r.kind) || !UUID.test(r.id) || !VERSION.test(r.version)) return empty(404, 60);
  // Only the four bucket widths are served, so raw srcset widths cannot multiply cache variants.
  const w = snapWidth(r.w);
  if (r.w !== String(w)) return empty(302, 300, { Location: `/media/${r.kind}/${r.id}/${r.version}?w=${w}` });
  try {
    const slug = await resolveStoreSlug(r.host);
    const src = await deps.lookup(slug, r.kind, r.id);
    if (!src) return empty(404, 60);

    if (r.version !== src.version) {
      const loc = `/media/${r.kind}/${r.id}/${encodeURIComponent(src.version)}?w=${w}`;
      return empty(302, 300, { Location: loc });
    }

    let mark: { kind: "logo"; png: Buffer } | { kind: "text"; text: string };
    if (src.mark_kind === "logo") {
      // A disallowed logo is an error, not a fallback to the name mark.
      if (!src.logo_url || !isAllowedLogoUrl(src.logo_url)) throw new Error("logo url not allowed");
      mark = { kind: "logo", png: await prepareLogo(await deps.fetchBytes(src.logo_url, LOGO_MAX_BYTES, LOGO_TIMEOUT_MS)) };
    } else {
      mark = { kind: "text", text: pickMarkText(src.store_name, src.store_slug) };
    }

    const bytes = await deps.fetchBytes(src.source_url, SOURCE_MAX_BYTES, SOURCE_TIMEOUT_MS);
    const out = await renderWatermarked(bytes, {
      width: w,
      placement: src.placement,
      size: src.size,
      opacity: src.opacity,
      mark,
    });
    return new Response(new Uint8Array(out.body), {
      status: 200,
      headers: {
        "Content-Type": out.contentType,
        "X-Content-Type-Options": "nosniff",
        "Cache-Control": "public, max-age=31536000, immutable",
      },
    });
  } catch {
    // Fail closed: never serve unmarked bytes.
    return empty(503, 30);
  }
}
