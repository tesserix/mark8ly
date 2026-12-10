import type { CLIBrowserRequest } from "./cli-browser";

function decode(value: string): ArrayBuffer {
  return Uint8Array.from(
    atob(value.replace(/-/g, "+").replace(/_/g, "/")),
    (char) => char.charCodeAt(0),
  ).buffer;
}

function encode(value: ArrayBuffer): string {
  return btoa(String.fromCharCode(...new Uint8Array(value)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
}

export async function sealCLIToken(request: CLIBrowserRequest, token: string) {
  const recipient = await crypto.subtle.importKey(
    "spki",
    decode(request.key),
    { name: "RSA-OAEP", hash: "SHA-256" },
    false,
    ["encrypt"],
  );
  const key = await crypto.subtle.generateKey(
    { name: "AES-GCM", length: 256 },
    true,
    ["encrypt"],
  );
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const body = new TextEncoder().encode(
    JSON.stringify({
      token,
      state: request.state,
      admin_url: request.admin,
      expires_at: Math.floor(Date.now() / 1000) + 60,
    }),
  );
  const ciphertext = await crypto.subtle.encrypt(
    {
      name: "AES-GCM",
      iv: nonce,
      additionalData: new TextEncoder().encode(request.state),
    },
    key,
    body,
  );
  const encryptedKey = await crypto.subtle.encrypt(
    {
      name: "RSA-OAEP",
      label: new TextEncoder().encode("mark8ly-cli-browser-v1"),
    },
    recipient,
    await crypto.subtle.exportKey("raw", key),
  );
  return {
    version: 1,
    key: encode(encryptedKey),
    nonce: encode(nonce.buffer),
    ciphertext: encode(ciphertext),
  };
}
