import { forwardWebhook } from "@repo/aws-runtime";
import { z } from "zod";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8088";
const identity = z.object({
  tracking_number: z.string().max(100).optional(),
  retailer_reference: z.string().max(200).nullish(),
});

export async function POST(
  request: Request,
  { params }: { params: Promise<{ connection: string }> },
) {
  const { connection } = await params;
  const proof = request.headers.get("x-mark8ly-shippit") ?? "";
  if (
    !z.uuid().safeParse(connection).success ||
    !/^[A-Za-z0-9_-]{43}$/.test(proof)
  )
    return new Response(null, { status: 401 });
  const max = 256 * 1024;
  if (Number(request.headers.get("content-length")) > max)
    return new Response(null, { status: 413 });
  const reader = request.body?.getReader();
  if (!reader) return new Response(null, { status: 400 });
  const data: Uint8Array[] = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.length;
    if (size > max) {
      await reader.cancel();
      return new Response(null, { status: 413 });
    }
    data.push(value);
  }
  let body;
  try {
    body = identity.parse(JSON.parse(Buffer.concat(data).toString("utf8")));
  } catch {
    return new Response(null, { status: 400 });
  }
  // Shippit sends account-wide events. Strip recipient information, products,
  // untrusted status and unrelated headers before the signed upstream hop.
  const event = new Request(request.url, {
    method: "POST",
    headers: { "content-type": "application/json", "x-mark8ly-shippit": proof },
    body: JSON.stringify(body),
  });
  return forwardWebhook(event, `${MARKETPLACE_API_URL}/webhooks/shippit/${connection}`);
}
