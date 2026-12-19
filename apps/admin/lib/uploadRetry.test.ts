import { describe, expect, it, vi } from "vitest";
import { MAX_ATTEMPTS, UploadError, backoffMs, parseRetryAfter, withRetry } from "./uploadRetry";

const noSleep = () => Promise.resolve();

describe("uploadRetry", () => {
  it("backs off exponentially and honours Retry-After", () => {
    expect(backoffMs(1, 0, () => 1)).toBe(1000);
    expect(backoffMs(3, 0, () => 1)).toBe(4000);
    expect(backoffMs(10, 0, () => 1)).toBe(30000);
    expect(backoffMs(1, 9000, () => 0)).toBe(9000);
  });

  it("parses Retry-After seconds", () => {
    expect(parseRetryAfter("3")).toBe(3000);
    expect(parseRetryAfter(null)).toBe(0);
    expect(parseRetryAfter("soon")).toBe(0);
  });

  it("retries transient failures then succeeds", async () => {
    const step = vi.fn().mockRejectedValueOnce(new UploadError("net", 0)).mockRejectedValueOnce(new UploadError("busy", 429)).mockResolvedValue("ok");
    expect(await withRetry(step, { sleep: noSleep })).toBe("ok");
    expect(step).toHaveBeenCalledTimes(3);
  });

  it("does not retry validation errors", async () => {
    const step = vi.fn().mockRejectedValue(new UploadError("too big", 413));
    await expect(withRetry(step, { sleep: noSleep })).rejects.toThrow("too big");
    expect(step).toHaveBeenCalledTimes(1);
  });

  it("gives up after the attempt limit", async () => {
    const step = vi.fn().mockRejectedValue(new UploadError("down", 503));
    await expect(withRetry(step, { sleep: noSleep })).rejects.toThrow("down");
    expect(step).toHaveBeenCalledTimes(MAX_ATTEMPTS);
  });
});
