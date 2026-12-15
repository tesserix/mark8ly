import { describe, expect, it } from "vitest";

import { checkRazorpayKeyId, checkRazorpayKeySecret, razorpayWebhookUrl } from "./razorpay-keys";

// Same rules and copy as the server (internal/payment/razorpay_keys.go), so a
// seller sees the problem as they type instead of after pressing Save.
describe("checkRazorpayKeyId", () => {
  it.each([
    ["  rzp_live_aaaaaaaaaaaaaa\n", "live", null],
    ["rzp_test_aaaaaaaaaaaaaa", "test", null],
    ["rzp_test_aaaaaaaaaaaaaa", "live", "This is a test key. Switch to Test mode, or paste your Live keys."],
    ["rzp_live_aaaaaaaaaaaaaa", "test", "This is a live key. Switch to Live mode, or paste your Test keys."],
    ["pk_live_51AbCdEf", "live", "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."],
    ["sk_live_51AbCdEf", "live", "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."],
    ["hello", "live", "Paste the Razorpay Key ID. It starts with rzp_live_ or rzp_test_."],
  ] as const)("%j in %s mode", (value, mode, want) => {
    expect(checkRazorpayKeyId(value, mode)).toBe(want);
  });
});

describe("checkRazorpayKeySecret", () => {
  it.each([
    ["ssssssssssssssssssssssss", null],
    [" ssssssssssssssssssssssss\n", null],
    ["", null],
    ["sssssssssssssssssssssss", "The Key Secret is 24 letters and numbers. Copy it again from Razorpay."],
    ["rzp_live_aaaaaaaaaaaaaa", "That is the Key ID. Paste the Key Secret in this box."],
  ] as const)("%j", (value, want) => {
    expect(checkRazorpayKeySecret(value)).toBe(want);
  });
});

describe("razorpayWebhookUrl", () => {
  it("is the store's webhook on the API host of the marketing domain", () => {
    expect(razorpayWebhookUrl("https://dev.mark8ly.com", "bondi")).toBe(
      "https://api.dev.mark8ly.com/api/v1/webhooks/bondi/razorpay",
    );
    expect(razorpayWebhookUrl("https://mark8ly.com/", "bondi")).toBe(
      "https://api.mark8ly.com/api/v1/webhooks/bondi/razorpay",
    );
  });
});
