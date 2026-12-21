import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/app/(admin)/support/actions", () => ({ createTicketAction: vi.fn() }));

import { TicketCreateForm } from "./TicketCreateForm";

const kindInput = (c: HTMLElement) => c.querySelector<HTMLInputElement>('input[name="kind"]');

describe("TicketCreateForm", () => {
  it("sends an ordinary ticket with a priority", () => {
    const { container } = render(<TicketCreateForm />);
    expect(kindInput(container)?.value).toBe("support");
    expect(screen.getByLabelText("Priority")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Create ticket" })).toBeInTheDocument();
  });

  it("asks feature-request questions and drops the priority", () => {
    const { container } = render(<TicketCreateForm kind="feature_request" />);
    expect(kindInput(container)?.value).toBe("feature_request");
    expect(screen.getByLabelText(/What would you like\?/)).toBeInTheDocument();
    expect(screen.getByLabelText(/How would it help your store\?/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Priority")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send request" })).toBeInTheDocument();
  });
});
