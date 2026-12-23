import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { HOW_TO_VIDEOS, type HowToVideo } from "@repo/ui/howto";

import { setupStepKeys } from "@/components/dashboard/SetupChecklist";

// The catalogue ships with nothing recorded; pretend "add-product" is.
vi.mock("@repo/ui/howto", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@repo/ui/howto")>();
  const recorded = actual.HOW_TO_VIDEOS.filter((v) => v.id === "add-product").map((v) => ({ ...v, recorded: true }));
  return {
    ...actual,
    videoFor: (p: string) => recorded.find((v) => v.placements.includes(p as never)),
    videoForChecklistKey: (k: string) => recorded.find((v) => v.checklistKeys.includes(k)),
  };
});

import { WatchHowLink } from "./WatchHowLink";

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("WatchHowLink", () => {
  it("renders nothing without a recorded video", () => {
    const { container } = render(<WatchHowLink placement="product-page" />);
    expect(container).toBeEmptyDOMElement();
  });

  it('shows "Watch how · 1 min" and opens the dialog', async () => {
    const user = userEvent.setup();
    render(<WatchHowLink placement="empty-products" />);
    await user.click(screen.getByRole("button", { name: /Watch how · 1 min/ }));
    expect(await screen.findByRole("dialog", { name: "Add your first product" })).toBeInTheDocument();
    expect(screen.getByText("Add a photo, a name and a price, then save.")).toBeInTheDocument();
  });

  it("Watch how link plays from the admin's own origin", async () => {
    vi.stubEnv("NEXT_PUBLIC_MARKETING_URL", "https://marketing.test");
    const user = userEvent.setup();
    render(<WatchHowLink checklistKey="has_product" />);
    await user.click(screen.getByRole("button", { name: /Watch how/ }));
    const dialog = await screen.findByRole("dialog");
    await waitFor(() => expect(dialog.querySelector("source")).not.toBeNull());
    expect(dialog.querySelector("source")!.getAttribute("src")).toMatch(/^\/video\/howto\/add-product\.mp4$/);
  });

  it("shows a play icon, not a video thumbnail", () => {
    const { container } = render(<WatchHowLink placement="empty-products" />);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("svg")).not.toBeNull();
  });

  it("Escape closes and returns focus", async () => {
    const user = userEvent.setup();
    render(<WatchHowLink placement="empty-products" />);
    const trigger = screen.getByRole("button", { name: /Watch how/ });
    await user.click(trigger);
    await screen.findByRole("dialog");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(trigger).toHaveFocus();
  });

  it("dialog video is full-width", async () => {
    const user = userEvent.setup();
    render(<WatchHowLink placement="empty-products" />);
    await user.click(screen.getByRole("button", { name: /Watch how/ }));
    const dialog = await screen.findByRole("dialog");
    await waitFor(() => expect(dialog.querySelector("video")).not.toBeNull());
    expect(dialog.querySelector("video")).toHaveClass("w-full");
  });

  it("dialog has a close button and the video is reachable by Tab", async () => {
    const user = userEvent.setup();
    render(<WatchHowLink placement="empty-products" />);
    await user.click(screen.getByRole("button", { name: /Watch how/ }));
    const dialog = await screen.findByRole("dialog");
    expect(screen.getByRole("button", { name: /close/i })).toBeInTheDocument();
    await waitFor(() => expect(dialog.querySelector("video")).not.toBeNull());
    expect(dialog.querySelector("video")).toHaveAttribute("tabindex", "0");
  });

  it("the HowToVideo type stays importable from @repo/ui/howto", () => {
    const v: HowToVideo = HOW_TO_VIDEOS[0]!;
    expect(v.id).toBe("add-product");
  });

  it("every checklist key a video names exists in the checklist", () => {
    for (const video of HOW_TO_VIDEOS) {
      for (const key of video.checklistKeys) expect(setupStepKeys).toContain(key);
    }
  });
});
