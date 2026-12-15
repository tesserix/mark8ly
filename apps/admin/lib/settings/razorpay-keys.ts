// Client-side copy of the server's Razorpay key rules
// (services/marketplace-api/internal/payment/razorpay_keys.go). The server
// stays the authority; this only shows the problem while the seller types.

const KEY_ID = /^rzp_(live|test)_[A-Za-z0-9]{14}$/;
const KEY_SECRET = /^[A-Za-z0-9]{24}$/;

/** Message for a bad Key ID or a Key ID that disagrees with the mode; null when fine. */
export function checkRazorpayKeyId(value: string, mode: "test" | "live"): string | null {
  const id = value.trim();
  if (/^(pk|sk|rk)_/.test(id)) {
    return "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_.";
  }
  if (!KEY_ID.test(id)) return "Paste the Razorpay Key ID. It starts with rzp_live_ or rzp_test_.";
  if (id.startsWith("rzp_test_") && mode !== "test") {
    return "This is a test key. Switch to Test mode, or paste your Live keys.";
  }
  if (id.startsWith("rzp_live_") && mode !== "live") {
    return "This is a live key. Switch to Live mode, or paste your Test keys.";
  }
  return null;
}

/** Message for a bad Key Secret; null when fine or blank (blank keeps the stored one). */
export function checkRazorpayKeySecret(value: string): string | null {
  const secret = value.trim();
  if (!secret) return null;
  if (secret.startsWith("rzp_")) return "That is the Key ID. Paste the Key Secret in this box.";
  if (!KEY_SECRET.test(secret)) return "The Key Secret is 24 letters and numbers. Copy it again from Razorpay.";
  return null;
}

/**
 * The store's Razorpay webhook URL. The API lives at api.<marketing domain>
 * (MARKETPLACE_PUBLIC_API_BASE_URL in infra/aws/sst.config.ts).
 */
export function razorpayWebhookUrl(marketingUrl: string, storeSlug: string): string {
  const host = new URL(marketingUrl).host;
  return `https://api.${host}/api/v1/webhooks/${encodeURIComponent(storeSlug)}/razorpay`;
}
