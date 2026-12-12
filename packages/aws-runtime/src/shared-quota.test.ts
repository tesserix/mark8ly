import { afterEach, expect, test, vi } from "vitest";
import { consumeSharedWindow } from "./shared-quota";
afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});
test("requires shared storage in deployed runtimes", async () => {
  vi.stubEnv("RATE_LIMIT_TABLE", "");
  vi.stubEnv("AWS_LAMBDA_FUNCTION_NAME", "synthetic");
  await expect(consumeSharedWindow("visitor", 600000, 12)).rejects.toThrow(
    "quota unavailable",
  );
});
test("denies exhausted shared windows without writing or leaking identity", async () => {
  vi.stubEnv("RATE_LIMIT_TABLE", "synthetic");
  vi.stubEnv("AWS_REGION", "ap-south-1");
  vi.stubEnv("AWS_ACCESS_KEY_ID", "synthetic");
  vi.stubEnv("AWS_SECRET_ACCESS_KEY", "synthetic");
  const now = Date.now();
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_input, init) => {
      calls.push(String(init?.body));
      return new Response(
        JSON.stringify({
          Item: {
            state: {
              S: JSON.stringify({
                version: "v1",
                events: Array(12).fill(now),
                expires: Math.ceil(now / 1000) + 600,
              }),
            },
          },
        }),
        { status: 200 },
      );
    }),
  );
  expect(await consumeSharedWindow("203.0.113.1", 600000, 12)).toBe(false);
  expect(calls).toHaveLength(1);
  expect(calls[0]).not.toContain("203.0.113.1");
});
test("quota backend outage never falls back to a local allowance", async () => {
  vi.stubEnv("RATE_LIMIT_TABLE", "synthetic");
  vi.stubEnv("AWS_REGION", "ap-south-1");
  vi.stubEnv("AWS_ACCESS_KEY_ID", "synthetic");
  vi.stubEnv("AWS_SECRET_ACCESS_KEY", "synthetic");
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () => new Response('{"message":"private data"}', { status: 503 }),
    ),
  );
  await expect(consumeSharedWindow("visitor", 600000, 12)).rejects.toThrow(
    "quota unavailable",
  );
});
