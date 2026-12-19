import { describe, expect, it } from "vitest";

import { sentryOptions } from "./sentry-options";

describe("sentryOptions", () => {
  it("is off without a DSN", () => {
    expect(sentryOptions(undefined, "development")).toBeUndefined();
    expect(sentryOptions("", "development")).toBeUndefined();
  });

  it("never sends the request, the user, breadcrumbs or an email", () => {
    const options = sentryOptions("https://public@example.invalid/1", "production")!;
    expect(options).toMatchObject({ environment: "production", sendDefaultPii: false });
    const event = options.beforeSend({
      message: "no order for shopper@example.test",
      request: { url: "https://shop.example.test/orders/42?email=shopper@example.test", headers: { authorization: "Bearer synthetic" }, data: "{}" },
      user: { email: "shopper@example.test", ip_address: "192.0.2.1" },
      breadcrumbs: [{ message: "fetch /api/cart" }],
      exception: { values: [{ type: "Error", value: "lookup shopper@example.test failed" }] },
    });
    const sent = JSON.stringify(event);
    for (const secret of ["shopper@example.test", "synthetic", "192.0.2.1", "/orders/42", "/api/cart"]) {
      expect(sent).not.toContain(secret);
    }
    expect(event.message).toBe("no order for [email]");
    expect(event.exception?.values?.[0]?.value).toBe("lookup [email] failed");
  });
});
