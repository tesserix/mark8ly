import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusBadge, type StatusTone } from "./StatusBadge";

const TONES: StatusTone[] = ["success", "pending", "warning", "danger", "neutral", "info"];

describe("StatusBadge", () => {
  it("renders its text with an aria-hidden dot", () => {
    render(<StatusBadge tone="success">Paid</StatusBadge>);
    const chip = screen.getByText("Paid");
    expect(chip.querySelector("span")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("gives every tone a distinct class string", () => {
    const classes = TONES.map((tone) => {
      const { container, unmount } = render(<StatusBadge tone={tone}>x</StatusBadge>);
      const cls = `${container.firstElementChild!.className} ${container.querySelector("span span")!.className}`;
      unmount();
      return cls;
    });
    expect(new Set(classes).size).toBe(TONES.length);
  });
});
