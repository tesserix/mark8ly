import { afterEach, expect, it, vi } from "vitest";
import { POST } from "./route";
afterEach(() => vi.unstubAllGlobals());
const id = "33333333-3333-4333-8333-333333333333";
const token = "a".repeat(43);
function send(connection: string, proof: string) {
  return POST(
    new Request(
      "https://admin.dev.mark8ly.com/webhooks/shippit/" + connection,
      {
        method: "POST",
        headers: {
          "x-mark8ly-shippit": proof,
          "x-tenant-id": "wrong",
          cookie: "s=1",
        },
        body: JSON.stringify({
          tracking_number: "PP123",
          retailer_reference: id,
          delivery_address: "private address",
          current_state: "completed",
        }),
      },
    ),
    { params: Promise.resolve({ connection }) },
  );
}
it("forwards only the tracking identity and connection proof", async () => {
  const f = vi.fn().mockResolvedValue(new Response(null, { status: 200 }));
  vi.stubGlobal("fetch", f);
  expect((await send(id, token)).status).toBe(200);
  const [url, options] = f.mock.calls[0]!;
  expect(String(url)).toMatch(new RegExp("/webhooks/shippit/" + id + "$"));
  const headers = new Headers(options.headers);
  expect(headers.get("x-mark8ly-shippit")).toBe(token);
  expect(headers.has("x-tenant-id")).toBe(false);
  expect(headers.has("cookie")).toBe(false);
  expect(JSON.parse(new TextDecoder().decode(options.body))).toEqual({
    tracking_number: "PP123",
    retailer_reference: id,
  });
});
it("rejects invalid connection paths and absent authentication", async () => {
  const f = vi.fn();
  vi.stubGlobal("fetch", f);
  expect((await send(id, "")).status).toBe(401);
  expect((await send("../admin", token)).status).toBe(401);
  expect(f).not.toHaveBeenCalled();
});
