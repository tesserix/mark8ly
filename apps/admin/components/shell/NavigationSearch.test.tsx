import { axe } from "jest-axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { NavigationSearch } from "./NavigationSearch";

it("opens with Ctrl+K, navigates by keyboard and resets on close", async () => {
  const user = userEvent.setup();
  render(<NavigationSearch role="viewer" inStoreEnabled={false} />);
  await user.keyboard("{Control>}k{/Control}");
  const input = await screen.findByRole("combobox");
  expect(input).toHaveFocus();
  await user.keyboard("support");
  const options = screen.getAllByRole("option");
  expect(options[0]).toHaveAttribute("aria-selected", "true");
  const click = vi.fn((e: Event) => e.preventDefault());
  options[1]!.addEventListener("click", click);
  await user.keyboard("{ArrowDown}{Enter}");
  expect(click).toHaveBeenCalledOnce();
  await user.click(screen.getByRole("button", { name: "Search admin" }));
  expect(screen.getByRole("combobox")).toHaveValue("");
  await user.keyboard("unfindable");
  expect(screen.getByText(/No results/)).toBeVisible();
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("links to related pages and rechecks permissions when the role changes", async () => {
  const user = userEvent.setup();
  const { rerender } = render(<NavigationSearch role="admin" inStoreEnabled={false} />);
  await user.keyboard("{Meta>}k{/Meta}support");
  expect(screen.getByRole("option", { name: /New ticket/ })).toHaveAttribute(
    "href",
    "/support/tickets/new",
  );
  rerender(<NavigationSearch role="viewer" inStoreEnabled={false} />);
  expect(screen.queryByRole("option", { name: /New ticket/ })).toBeNull();
  await user.click(screen.getByRole("option", { name: /Help Center/ }));
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("exposes the search input and results without accessibility violations", async () => {
  const user = userEvent.setup();
  render(<NavigationSearch role="admin" inStoreEnabled />);
  await user.click(screen.getByRole("button", { name: "Search admin" }));
  await user.keyboard("support");
  const report = await axe(screen.getByRole("dialog"));
  expect(report.violations.map((violation) => violation.id)).toEqual([]);
});
