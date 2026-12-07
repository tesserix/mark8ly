import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";

vi.mock("next/link", () => ({
  default: ({ children, href }: { children: ReactNode; href: string }) => <a href={href}>{children}</a>,
}));

import { NotificationBell } from "./NotificationBell";

beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      new Response(
        JSON.stringify(
          url.includes("unread-count")
            ? { unread_count: 2 }
            : {
                notifications: [
                  { id: "n1", type: "new_order", title: "New order", message: null, is_read: false, created_at: "2026-12-01T00:00:00Z" },
                ],
              },
        ),
        { status: 200 },
      ),
    ),
  );
});

async function openBell(canMarkRead: boolean) {
  render(<NotificationBell storeId="s1" userId="u1" tenantId="t1" canMarkRead={canMarkRead} />);
  await waitFor(() => expect(screen.getByRole("button", { name: /2 unread/ })).toBeTruthy());
  await userEvent.click(screen.getByRole("button", { name: /2 unread/ }));
  await screen.findByText("New order");
}

describe("NotificationBell", () => {
  it("offers mark all read to staff", async () => {
    await openBell(true);
    expect(screen.getByRole("button", { name: /mark all read/i })).toBeTruthy();
  });

  // A viewer reads notifications but the API refuses mark-read (staff).
  it("hides mark all read from a viewer", async () => {
    await openBell(false);
    expect(screen.queryByRole("button", { name: /mark all read/i })).toBeNull();
  });
});
