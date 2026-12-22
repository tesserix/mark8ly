import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { DashboardHero } from "./DashboardHero";
import type { DashboardStats } from "@/lib/api/marketplace-api";

const stats = (over: Partial<DashboardStats>): DashboardStats => ({
  revenue_today: 0,
  revenue_week: 0,
  revenue_month: 0,
  revenue_change_pct: 0,
  revenue_trend: [0, 0, 0, 0, 0, 0, 0],
  orders_today: 0,
  orders_pending: 0,
  orders_fulfilled: 0,
  orders_cancelled: 0,
  customers_total: 0,
  customers_new_this_week: 0,
  pending_reviews: 0,
  ...over,
});

describe("DashboardHero month comparison", () => {
  it("does not claim 'no change' when last month had no sales", () => {
    render(<DashboardHero stats={stats({ revenue_month: 2530, revenue_last_month: 0 })} currencyCode="INR" />);
    expect(screen.queryByText("No change vs last month")).toBeNull();
    expect(screen.getByText("No sales this time last month to compare")).toBeInTheDocument();
  });

  it("shows the change when there is a baseline", () => {
    render(<DashboardHero stats={stats({ revenue_month: 150, revenue_last_month: 100, revenue_change_pct: 50 })} currencyCode="INR" />);
    expect(screen.getByText("50.0%")).toBeInTheDocument();
    expect(screen.getByText("vs last month")).toBeInTheDocument();
  });
});
