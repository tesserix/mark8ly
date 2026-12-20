import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";

import { OrdersPausedNotice, ORDERS_PAUSED_MESSAGE } from "@/components/OrdersPausedNotice";

describe("OrdersPausedNotice", () => {
  const html = renderToStaticMarkup(<OrdersPausedNotice />);

  it("is announced as an alert", () => {
    expect(html).toContain('role="alert"');
  });

  it("tells the shopper about the glitch, that support is on it, and that they are not charged", () => {
    expect(html).toContain("technical glitch");
    expect(html).toContain("support team is working");
    expect(html).toContain("will not be charged");
    expect(ORDERS_PAUSED_MESSAGE).toContain("Your cart is saved");
  });

  it("never mentions billing or subscriptions to a shopper", () => {
    expect(html.toLowerCase()).not.toMatch(/billing|subscription|payment method|trial/);
  });
});
