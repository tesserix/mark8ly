import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";

import { RazorpayGuide } from "./RazorpayGuide";

const url = "https://api.mark8ly.com/api/v1/webhooks/bondi/razorpay";

describe("RazorpayGuide", () => {
  it("walks through the five steps in order", () => {
    render(<RazorpayGuide webhookUrl={url} />);
    const headings = screen.getAllByRole("heading", { level: 4 }).map((h) => h.textContent);
    expect(headings).toEqual([
      "Create your Razorpay account",
      "Finish KYC in Razorpay",
      "Switch to Live mode",
      "Generate API keys",
      "Add the webhook",
    ]);
  });

  it("opens Razorpay in a new tab", () => {
    render(<RazorpayGuide webhookUrl={url} />);
    const link = screen.getByRole("link", { name: /razorpay\.com/i });
    expect(link).toHaveAttribute("href", "https://razorpay.com/");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("shows the webhook URL, a copy button and the three events", () => {
    render(<RazorpayGuide webhookUrl={url} />);
    const step = screen.getByRole("heading", { name: "Add the webhook" }).closest("li")!;
    expect(within(step).getByText(url)).toBeInTheDocument();
    expect(within(step).getByRole("button", { name: /copy/i })).toBeInTheDocument();
    for (const event of ["payment.captured", "payment.failed", "refund.created"]) {
      expect(within(step).getByText(event)).toBeInTheDocument();
    }
  });
});
