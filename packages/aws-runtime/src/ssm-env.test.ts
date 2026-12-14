import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { loadSsmEnv } from "./ssm-env";

function fakeFetch(values: Record<string, string>) {
  return vi.fn(async (input: string | URL | Request) => {
    const name = new URL(String(input)).searchParams.get("name") ?? "";
    if (!(name in values)) return new Response("not found", { status: 400 });
    return Response.json({ Parameter: { Value: values[name] } });
  });
}

describe("loadSsmEnv", () => {
  beforeEach(() => {
    process.env.AWS_SESSION_TOKEN = "tok";
    delete process.env.A_SECRET;
    delete process.env.B_SECRET;
  });
  afterEach(() => {
    delete process.env.A_SECRET;
    delete process.env.B_SECRET;
  });

  it("sets every listed variable from its parameter", async () => {
    const f = fakeFetch({ "/m/a": "alpha", "/m/b": "beta" });
    await loadSsmEnv("A_SECRET=/m/a,B_SECRET=/m/b", f);
    expect(process.env.A_SECRET).toBe("alpha");
    expect(process.env.B_SECRET).toBe("beta");
  });

  it("skips variables that are already set", async () => {
    process.env.A_SECRET = "preset";
    const f = fakeFetch({ "/m/a": "alpha" });
    await loadSsmEnv("A_SECRET=/m/a", f);
    expect(process.env.A_SECRET).toBe("preset");
    expect(f).not.toHaveBeenCalled();
  });

  it("encodes the path and sends the session token", async () => {
    const f = fakeFetch({ "/mark8ly/development/a b": "x" });
    await loadSsmEnv("A_SECRET=/mark8ly/development/a b", f);
    const [url, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toContain("withDecryption=true");
    expect(url).toContain("name=%2Fmark8ly%2Fdevelopment%2Fa%20b");
    expect(new Headers(init.headers).get("X-Aws-Parameters-Secrets-Token")).toBe("tok");
  });

  it("missing parameter throws with the path, not a value", async () => {
    const f = fakeFetch({});
    await expect(loadSsmEnv("A_SECRET=/m/missing", f)).rejects.toThrow("/m/missing");
  });

  it("rejects a parameter with no value", async () => {
    const f = vi.fn(async () => Response.json({ Parameter: {} }));
    await expect(loadSsmEnv("A_SECRET=/m/empty", f)).rejects.toThrow("/m/empty");
    expect(process.env.A_SECRET).toBeUndefined();
  });

  it("rejects a malformed entry", async () => {
    await expect(loadSsmEnv("FOO", fakeFetch({}))).rejects.toThrow();
  });

  it("does nothing for an empty spec", async () => {
    const f = fakeFetch({});
    await loadSsmEnv("", f);
    expect(f).not.toHaveBeenCalled();
  });
});

describe("Secrets Manager references", () => {
  afterEach(() => { delete process.env.MANAGER_TEST_SECRET; });
  it("reads a plain secret through the local extension without exposing its value", async () => {
    const arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:/shared/development/resend/api-key-test";
    const f = vi.fn(async () => Response.json({ SecretString: "synthetic-key" }));
    await loadSsmEnv(`MANAGER_TEST_SECRET=${arn}`, f);
    const [input, init] = f.mock.calls[0] as unknown as [string, RequestInit];
    const url = new URL(input);
    expect(url.pathname).toBe("/secretsmanager/get");
    expect(url.searchParams.get("secretId")).toBe(arn);
    expect(new Headers(init.headers).has("X-Aws-Parameters-Secrets-Token")).toBe(true);
    expect(process.env.MANAGER_TEST_SECRET).toBe("synthetic-key");
  });
  it("rejects an empty secret", async () => {
    const f = vi.fn(async () => Response.json({ SecretString: "" }));
    await expect(loadSsmEnv("MANAGER_TEST_SECRET=arn:aws:secretsmanager:ap-south-1:737498657979:secret:test", f)).rejects.toThrow();
  });
});

describe("paths relative to SSM_PREFIX", () => {
  afterEach(() => {
    delete process.env.SSM_PREFIX;
    delete process.env.A_SECRET;
    delete process.env.B_SECRET;
  });
  it("joins relative entries to SSM_PREFIX and leaves absolute ones alone", async () => {
    process.env.SSM_PREFIX = "/mark8ly/development";
    const f = fakeFetch({ "/mark8ly/development/auth/key": "alpha", "/other/b": "beta" });
    await loadSsmEnv("A_SECRET=auth/key,B_SECRET=/other/b", f);
    expect(process.env.A_SECRET).toBe("alpha");
    expect(process.env.B_SECRET).toBe("beta");
  });
  it("fails, naming SSM_PREFIX, when a relative entry has no prefix", async () => {
    const f = fakeFetch({ "auth/key": "wrong" });
    await expect(loadSsmEnv("A_SECRET=auth/key", f)).rejects.toThrow("SSM_PREFIX");
    expect(f).not.toHaveBeenCalled();
  });
});
