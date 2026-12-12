/** Checks the CloudFront-injected origin proof before any application route runs. */
export async function isTrustedOrigin(headers: Headers): Promise<boolean> {
  if (process.env.ORIGIN_GUARD_REQUIRED !== "true") return true;
  const expected = process.env.ORIGIN_GUARD_SECRET;
  const received = headers.get("x-mark8ly-origin");
  if (!expected || !received) return false;
  const encoder = new TextEncoder();
  const [a, b] = await Promise.all([
    crypto.subtle.digest("SHA-256", encoder.encode(expected)),
    crypto.subtle.digest("SHA-256", encoder.encode(received)),
  ]);
  const left = new Uint8Array(a),
    right = new Uint8Array(b);
  let difference = 0;
  for (let i = 0; i < left.length; i++) difference |= left[i]! ^ right[i]!;
  return difference === 0;
}
