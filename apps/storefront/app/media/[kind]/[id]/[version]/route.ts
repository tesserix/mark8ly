// GET /media/:kind/:id/:version?w= — watermarked product/mockup image.
// All logic lives in lib/watermark/handler.ts; this only wires real deps.

import { fetchBytes, handleWatermarkRequest, type WatermarkSource } from "@/lib/watermark/handler";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8080";
function internalSecret(): string {
  return process.env.MARKETPLACE_INTERNAL_AUTH_SECRET ?? "";
}

async function lookup(slug: string, kind: string, id: string): Promise<WatermarkSource | null> {
  const res = await fetch(
    `${MARKETPLACE_API_URL}/internal/watermark-source/${encodeURIComponent(slug)}/${encodeURIComponent(kind)}/${encodeURIComponent(id)}`,
    { headers: { "X-Internal-Auth": internalSecret() }, cache: "no-store", signal: AbortSignal.timeout(3000) },
  );
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`watermark-source ${res.status}`);
  return (await res.json()) as WatermarkSource;
}

export async function GET(
  req: Request,
  ctx: { params: Promise<{ kind: string; id: string; version: string }> },
): Promise<Response> {
  const { kind, id, version } = await ctx.params;
  return handleWatermarkRequest(
    { host: req.headers.get("host"), kind, id, version, w: new URL(req.url).searchParams.get("w") },
    { lookup, fetchBytes },
  );
}
