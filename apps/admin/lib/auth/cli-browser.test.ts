import { webcrypto } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import { parseCLIBrowserRequest } from "./cli-browser";
import { sealCLIToken } from "./cli-browser-crypto";

const query = {
  callback: "http://127.0.0.1:54321/callback",
  state: "s".repeat(43),
  key: "k".repeat(392),
  admin: "https://wear-your-art-admin.mark8ly.com",
};

describe("CLI browser handoff", () => {
  it("sends only the ephemeral port through the edge and server actions", () => {
    const request = parseCLIBrowserRequest({ ...query, callback: "54321" });
    expect(request.callback).toBe("54321");
    expect(parseCLIBrowserRequest(query)).toEqual(request);
    for (const callback of ["0", "80", "65536", "5000/path", " 5000", "5e4", ["5000"]]) {
      expect(() => parseCLIBrowserRequest({ ...query, callback })).toThrow();
    }
  });

  it("accepts only an exact loopback callback and a tenant admin target", () => {
    expect(parseCLIBrowserRequest(query).admin).toBe(query.admin);
    for (const callback of [
      "https://attacker.example/callback",
      "http://localhost:54321/callback",
      "http://127.0.0.1.evil.example:54321/callback",
      "http://127.0.0.1:54321/other",
      "http://user@127.0.0.1:54321/callback",
      "http://127.0.0.1:54321/callback?token=x",
    ]) {
      expect(() => parseCLIBrowserRequest({ ...query, callback })).toThrow();
    }
    expect(() =>
      parseCLIBrowserRequest({ ...query, admin: "https://attacker.example" }),
    ).toThrow();
    expect(() =>
      parseCLIBrowserRequest({ ...query, state: [query.state, "other"] }),
    ).toThrow();
  });

  it("encrypts the token for the requesting CLI and binds state/admin/expiry", async () => {
    vi.stubGlobal("crypto", webcrypto);
    const pair = await crypto.subtle.generateKey(
      {
        name: "RSA-OAEP",
        modulusLength: 2048,
        publicExponent: new Uint8Array([1, 0, 1]),
        hash: "SHA-256",
      },
      true,
      ["encrypt", "decrypt"],
    );
    const key = Buffer.from(
      await crypto.subtle.exportKey("spki", pair.publicKey),
    ).toString("base64url");
    const request = parseCLIBrowserRequest({ ...query, key });
    const payload = await sealCLIToken(request, "synthetic-browser-token");
    expect(JSON.stringify(payload)).not.toContain("synthetic-browser-token");
    const rawKey = await crypto.subtle.decrypt(
      {
        name: "RSA-OAEP",
        label: new TextEncoder().encode("mark8ly-cli-browser-v1"),
      },
      pair.privateKey,
      Buffer.from(payload.key, "base64url"),
    );
    const aesKey = await crypto.subtle.importKey(
      "raw",
      rawKey,
      "AES-GCM",
      false,
      ["decrypt"],
    );
    const plain = await crypto.subtle.decrypt(
      {
        name: "AES-GCM",
        iv: Buffer.from(payload.nonce, "base64url"),
        additionalData: new TextEncoder().encode(request.state),
      },
      aesKey,
      Buffer.from(payload.ciphertext, "base64url"),
    );
    const result = JSON.parse(new TextDecoder().decode(plain));
    expect(result).toMatchObject({
      token: "synthetic-browser-token",
      state: query.state,
      admin_url: query.admin,
    });
    expect(result.expires_at).toBeGreaterThan(Date.now() / 1000);
    vi.unstubAllGlobals();
  });
});
