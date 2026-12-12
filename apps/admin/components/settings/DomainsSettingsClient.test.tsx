import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { DomainsSettingsClient } from "./DomainsSettingsClient";
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));
vi.mock("@/lib/analytics", () => ({ trackEvent: vi.fn() }));
vi.mock("@/app/(admin)/settings/actions", () => ({
  addDomainAction: vi.fn(),
  removeDomainAction: vi.fn(),
  verifyDomainAction: vi.fn(),
  refreshDomainStatusAction: vi.fn(),
  validateDomainAction: vi.fn(),
}));
it("starts with Cloudflare auto selected first and keeps manual DNS as the second option", async () => {
  render(<DomainsSettingsClient domains={[]} editable />);
  const auto = screen.getByRole("button", { name: "Cloudflare (auto)" });
  const manual = screen.getByRole("button", { name: "Manual (CNAME)" });
  expect(screen.getAllByRole("button").slice(0, 2)).toEqual([auto, manual]);
  expect(auto).toHaveAttribute("aria-pressed", "true");
  expect(screen.getByLabelText("Cloudflare API token")).toBeVisible();
  await userEvent.click(manual);
  expect(manual).toHaveAttribute("aria-pressed", "true");
  expect(
    screen.queryByLabelText("Cloudflare API token"),
  ).not.toBeInTheDocument();
  await userEvent.click(auto);
  expect(screen.getByLabelText("Cloudflare API token")).toBeVisible();
});
