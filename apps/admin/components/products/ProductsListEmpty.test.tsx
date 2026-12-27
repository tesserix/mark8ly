import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";

vi.mock("@repo/ui/howto", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@repo/ui/howto")>();
  const recorded = actual.HOW_TO_VIDEOS.filter((v) => v.id === "add-product").map((v) => ({ ...v, recorded: true }));
  return {
    ...actual,
    videoFor: (p: string) => recorded.find((v) => v.placements.includes(p as never)),
    videoForChecklistKey: (k: string) => recorded.find((v) => v.checklistKeys.includes(k)),
  };
});

import { ProductsListEmpty } from "./ProductsListEmpty";

describe("ProductsListEmpty", () => {
  it("shows the watch-how link when add-product is recorded", () => {
    render(<ProductsListEmpty variant="no-products" />);
    expect(screen.getByRole("button", { name: /Watch how · 1 min/ })).toBeInTheDocument();
  });
});

describe("ProductsListEmpty assisted setup", () => {
  it("shows the offer when given a status", () => {
    render(<ProductsListEmpty variant="no-products" assistedStatus={{ status: "none", aiEnabled: false }} />);
    expect(screen.getByText("Ask us to set it up")).toBeInTheDocument();
  });
  it("shows the request status once one exists", () => {
    render(<ProductsListEmpty variant="no-products" assistedStatus={{ status: "requested", aiEnabled: false }} />);
    expect(screen.getByText("Setup request sent")).toBeInTheDocument();
  });
  it("shows nothing when the status is unknown or the role cannot open the page", () => {
    render(<ProductsListEmpty variant="no-products" />);
    expect(screen.queryByText("Ask us to set it up")).toBeNull();
  });
});
