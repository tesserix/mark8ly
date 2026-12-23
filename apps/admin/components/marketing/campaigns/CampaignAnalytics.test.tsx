import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";

vi.mock("./CampaignActions", () => ({ CampaignActions: () => null }));

import { CampaignAnalytics } from "./CampaignAnalytics";
import type { AdminCampaign } from "@/lib/api/campaigns-api";

const base: AdminCampaign = {
  id: "c1", name: "Winter sale", type: "email", status: "paused",
  subject: "Sale", content: "<p>hi</p>", segment_id: null, coupon_id: null,
  scheduled_at: null, sent_at: null, total_recipients: 10, delivered: 4,
  opened: 0, clicked: 0, converted: 0, unsubscribed: 0, failed: 0,
  revenue: "0.00", created_at: "2026-12-01T00:00:00Z", updated_at: "2026-12-01T00:00:00Z",
};

describe("CampaignAnalytics paused reason", () => {
  it("shows why the platform paused the campaign", () => {
    render(<CampaignAnalytics campaign={{ ...base, paused_reason: "Paused automatically: too many spam complaints." }} />);
    expect(screen.getByRole("status")).toHaveTextContent("Paused automatically: too many spam complaints.");
  });

  it("shows nothing extra for a merchant's own pause", () => {
    render(<CampaignAnalytics campaign={base} />);
    expect(screen.queryByText(/Paused automatically/)).toBeNull();
  });
});
