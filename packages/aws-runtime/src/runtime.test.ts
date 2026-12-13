import { afterEach, describe, expect, it, vi } from "vitest";

describe("ensureAwsRuntime", () => {
  afterEach(() => {
    vi.resetModules();
    vi.doUnmock("./ssm-env");
  });

  it("retries after a failed load instead of failing forever", async () => {
    let calls = 0;
    vi.doMock("./ssm-env", () => ({
      loadSsmEnv: async () => {
        calls += 1;
        if (calls === 1) throw new Error("ssm-env: /m/a: 503");
      },
    }));
    const { ensureAwsRuntime } = await import("./runtime");
    await expect(ensureAwsRuntime()).rejects.toThrow("aws-runtime startup failed");
    await expect(ensureAwsRuntime()).resolves.toBeUndefined();
    expect(calls).toBe(2);
  });

  it("rethrows a getter-only error as a plain Error whose message can be rewritten", async () => {
    vi.doMock("./ssm-env", () => ({
      loadSsmEnv: async () => {
        throw new DOMException("The operation was aborted due to timeout", "TimeoutError");
      },
    }));
    const { ensureAwsRuntime } = await import("./runtime");
    const err = (await ensureAwsRuntime().catch((e: unknown) => e)) as Error;
    expect(err.message).toBe("aws-runtime startup failed");
    expect(() => {
      err.message = `prefix: ${err.message}`;
    }).not.toThrow();
  });
});

describe("runtime initialization privacy",()=>{
 afterEach(()=>{vi.resetModules();vi.doUnmock("./ssm-env");vi.restoreAllMocks();});
 it("does not disclose provider details through logs, messages or error causes",async()=>{
  vi.doMock("./ssm-env",()=>({loadSsmEnv:async()=>{throw new Error("synthetic-private-person@example.invalid secret-token");}}));
  const errorLog=vi.spyOn(console,"error").mockImplementation(()=>{});
  const {ensureAwsRuntime}=await import("./runtime");
  const error=await ensureAwsRuntime().catch((value:unknown)=>value) as Error;
  expect(error.message).toBe("aws-runtime startup failed");
  expect(error.cause).toBeUndefined();
  expect(JSON.stringify(errorLog.mock.calls)).not.toMatch(/synthetic-private|secret-token|example\.invalid/);
 });
});
