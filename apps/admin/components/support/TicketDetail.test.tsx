import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";

vi.mock("./TicketReplyForm", () => ({ TicketReplyForm: () => null }));
vi.mock("./TicketStatusStepper", () => ({ TicketStatusStepper: () => null }));

import { TicketDetail } from "./TicketDetail";

const base = {
  id: "t1",
  store_id: "s1",
  ticket_number: "TKT-00002",
  subject: "Help",
  description: "Body",
  status: "open" as const,
  priority: "medium" as const,
  replies: [],
  created_at: "2026-12-22T07:00:00Z",
  updated_at: "2026-12-22T07:00:00Z",
};

// F79: the header read "Opened on … by" with nothing after it.
describe("TicketDetail opener", () => {
  it("names who opened the ticket from the API's submitted_by fields", () => {
    render(<TicketDetail ticket={{ ...base, submitted_by_email: "owner@example.com" }} />);
    expect(screen.getByText(/by owner@example\.com/)).toBeInTheDocument();
  });

  it("drops the dangling 'by' when nobody is recorded", () => {
    render(<TicketDetail ticket={base} />);
    expect(screen.queryByText(/ by\s*$/)).toBeNull();
    expect(screen.getByText(/^Opened on/)).not.toHaveTextContent(/by/);
  });
});
