import { it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LinkDialog } from "./LinkDialog";

it("returns the trimmed URL, and empty to remove the link", async () => {
  const onSubmit = vi.fn();
  const user = userEvent.setup();
  render(<LinkDialog open initialUrl="https://old.example" onSubmit={onSubmit} onClose={vi.fn()} />);
  const input = screen.getByLabelText("URL");
  await user.clear(input);
  await user.type(input, "  https://example.com/a  ");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  expect(onSubmit).toHaveBeenLastCalledWith("https://example.com/a");
  await user.clear(input);
  await user.click(screen.getByRole("button", { name: "Save link" }));
  expect(onSubmit).toHaveBeenLastCalledWith("");
});

it("refuses a javascript: link", async () => {
  const onSubmit = vi.fn();
  const user = userEvent.setup();
  render(<LinkDialog open onSubmit={onSubmit} onClose={vi.fn()} />);
  await user.type(screen.getByLabelText("URL"), "javascript:alert(1)");
  expect(screen.getByRole("button", { name: "Save link" })).toBeDisabled();
  expect(screen.getByText(/Start with https/)).toBeInTheDocument();
  expect(onSubmit).not.toHaveBeenCalled();
});
