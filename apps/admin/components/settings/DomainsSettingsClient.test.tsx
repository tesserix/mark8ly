import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { DomainsSettingsClient } from "./DomainsSettingsClient";
const {routerRefresh}=vi.hoisted(()=>({routerRefresh:vi.fn()}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: routerRefresh }) }));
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

it("labels DNS verification separately while HTTPS is pending", () => {
  render(<DomainsSettingsClient editable domains={[{
    id: "domain-fixture", domain: "shop.example.test", dns_method: "cloudflare",
    status: "active", ssl_status: "pending", verified_at: null, created_at: "2026-12-12T00:00:00Z",
  }]} />);
  expect(screen.getByText("DNS verified")).toBeVisible();
  expect(screen.getByText("SSL pending")).toBeVisible();
});

it("shows certificate issuance as progress and confirms discarded credentials", () => {
 const {rerender}=render(<DomainsSettingsClient editable domains={[{
 id:"domain-fixture",domain:"shop.example.test",dns_method:"cloudflare",status:"active",ssl_status:"pending",cert_status:"issuing",error:"Certificate is being issued",verified_at:null,created_at:"2026-12-12T00:00:00Z",
 }]} />);
 expect(screen.queryByText("Verification failed")).not.toBeInTheDocument();
 expect(screen.getByText("Certificate is being issued")).toBeVisible();
 rerender(<DomainsSettingsClient editable domains={[{
 id:"domain-fixture",domain:"shop.example.test",dns_method:"cloudflare",status:"active",ssl_status:"active",cloudflare_token_stored:false,verified_at:null,created_at:"2026-12-12T00:00:00Z",
 }]} />);
 expect(screen.getByText(/Setup token removed/)).toBeVisible();
});

it("refreshes setup progress automatically and stops when unmounted", () => {
 vi.useFakeTimers();routerRefresh.mockClear();
 try {
  const {unmount}=render(<DomainsSettingsClient editable domains={[{id:"domain-poll",domain:"poll.example.test",dns_method:"cloudflare",status:"active",ssl_status:"pending",verified_at:null,created_at:"2026-12-12T00:00:00Z"}]} />);
  act(()=>vi.advanceTimersByTime(10000));
  expect(routerRefresh).toHaveBeenCalledTimes(1);
  unmount();
  act(()=>vi.advanceTimersByTime(10000));
  expect(routerRefresh).toHaveBeenCalledTimes(1);
 } finally { vi.useRealTimers() }
});
