import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { StoreBranding } from "@/lib/api/marketplace-api";

const updateBrandingAction = vi.fn();
vi.mock("@/app/(admin)/settings/themes/actions", () => ({
  updateBrandingAction: (...a: unknown[]) => updateBrandingAction(...a),
}));
let tabQuery = "tab=watermark";
vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(tabQuery),
}));
const success = vi.fn();
vi.mock("@/components/feedback/Toaster", () => ({
  useToast: () => ({ toast: { success, error: vi.fn() } }),
}));

import { BrandingSettingsClient } from "./BrandingSettingsClient";

const branding = {
  id: "b1",
  store_id: "st1",
  logo_url: null,
  updated_at: "2026-11-28T00:00:00Z",
  watermark_enabled: false,
  watermark_mark: "name",
  watermark_placement: "bottom-right",
  watermark_size: "medium",
  watermark_opacity: 30,
  watermark_color: "original",
  watermark_direction: "diagonal",
} as unknown as StoreBranding;

function renderClient() {
  return render(
    <BrandingSettingsClient
      branding={branding}
      editable
      store={{ name: "Bondi", slug: "bondi", countryCode: "AU" }}
    />,
  );
}

function beforeUnloadBlocked(): boolean {
  const e = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(e);
  return e.defaultPrevented;
}

beforeEach(() => {
  tabQuery = "tab=watermark";
  vi.clearAllMocks();
  updateBrandingAction.mockResolvedValue({ ok: true });
});

describe("BrandingSettingsClient save", () => {
  it("one click saves the watermark changes, opacity as a number, and leaves the form clean", async () => {
    renderClient();
    const save = screen.getByRole("button", { name: "Save changes" });
    expect(save).toBeDisabled();

    await userEvent.click(screen.getByRole("switch", { name: "Watermark product images" }));
    await userEvent.click(screen.getByRole("radio", { name: "Repeated" }));
    fireEvent.change(screen.getByLabelText("Opacity"), { target: { value: "40" } });
    expect(beforeUnloadBlocked()).toBe(true);

    await userEvent.click(save);
    await waitFor(() => expect(success).toHaveBeenCalledWith("Branding saved", "Changes appear on your storefront within a few minutes."));
    expect(updateBrandingAction).toHaveBeenCalledTimes(1);
    expect(updateBrandingAction).toHaveBeenCalledWith({
      watermark_enabled: true,
      watermark_placement: "repeated",
      watermark_opacity: 40,
    });

    // Clean: no leave-site prompt, Save disabled, no Reset. The toast fires inside the
    // transition, so the button can still read "Saving..." for a render: wait it out.
    expect(await screen.findByRole("button", { name: /saved|save changes/i })).toBeDisabled();
    expect(beforeUnloadBlocked()).toBe(false);
    expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
  });

  it("a later edit diffs against what was saved, not the page's first load", async () => {
    renderClient();
    await userEvent.click(screen.getByRole("switch", { name: "Watermark product images" }));
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(success).toHaveBeenCalled());

    fireEvent.change(screen.getByLabelText("Opacity"), { target: { value: "50" } });
    await userEvent.click(await screen.findByRole("button", { name: /saved|save changes/i }));
    await waitFor(() => expect(updateBrandingAction).toHaveBeenCalledTimes(2));
    expect(updateBrandingAction).toHaveBeenLastCalledWith({ watermark_opacity: 50 });
  });

  it("stays dirty when the save fails", async () => {
    updateBrandingAction.mockResolvedValue({ ok: false, message: "Nope." });
    renderClient();
    await userEvent.click(screen.getByRole("switch", { name: "Watermark product images" }));
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Nope.");
    // The alert can render while the transition is still pending, and the guard is off while pending.
    await screen.findByRole("button", { name: "Save changes" });
    expect(beforeUnloadBlocked()).toBe(true);
  });
});

// Radix Select needs these in jsdom.
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
Element.prototype.scrollIntoView ??= () => {};

it("clearing a long-text field sends an empty string so the server clears it", async () => {
  // The API reads null as "leave unchanged", so a cleared field must go as "".
  tabQuery = "tab=seo";
  render(
    <BrandingSettingsClient
      branding={{ ...branding, seo_json_ld: "{not json" } as StoreBranding}
      editable
      store={{ name: "Bondi", slug: "bondi", countryCode: "AU" }}
    />,
  );
  await userEvent.clear(screen.getByLabelText("JSON-LD"));
  await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(updateBrandingAction).toHaveBeenCalledWith({ seo_json_ld: "" }));
});

it("clearing a social link sends an empty string so the server clears it", async () => {
  tabQuery = "tab=footer";
  render(
    <BrandingSettingsClient
      branding={{ ...branding, social_instagram: "https://instagram.com/golive_test_store" } as StoreBranding}
      editable
      store={{ name: "Bondi", slug: "bondi", countryCode: "AU" }}
    />,
  );
  await userEvent.clear(screen.getByLabelText("Instagram"));
  await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(updateBrandingAction).toHaveBeenCalledWith({ social_instagram: "" }));
});

it("follows a search deep link while branding is already open", () => {
  const { rerender } = renderClient();
  expect(screen.getByRole("switch", { name: "Watermark product images" })).toBeVisible();
  tabQuery = "tab=pages";
  rerender(<BrandingSettingsClient branding={branding} editable pagesContent={<p>Store pages</p>}
    store={{ name: "Bondi", slug: "bondi", countryCode: "AU" }} />);
  expect(screen.getByText("Store pages")).toBeVisible();
});

it("saves announcement alignment without changing the hero or custom CSS", async () => {
  tabQuery = "tab=homepage";
  const hero = { enabled: true, heading: "Our collection" };
  render(
    <BrandingSettingsClient
      branding={{ ...branding, announcement_active: true, homepage_content: { hero } }}
      editable
      store={{ name: "Bondi", slug: "bondi", countryCode: "AU" }}
    />,
  );
  const alignment = screen.getByRole("combobox", { name: "Announcement alignment" });
  expect(alignment).toHaveTextContent("Left");
  await userEvent.click(alignment);
  await userEvent.click(await screen.findByRole("option", { name: "Centre" }));
  await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(updateBrandingAction).toHaveBeenCalledWith({
    homepage_content: { hero, announcement_alignment: "center" },
  }));
});
