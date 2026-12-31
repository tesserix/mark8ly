import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
vi.mock("@tesserix/web", () => ({
  Input: (p: Record<string, unknown>) => <input {...p} />,
  Select: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  SelectContent: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  SelectItem: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  SelectTrigger: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  SelectValue: () => null,
  Dialog: ({ open, children }: { open?: boolean; children: ReactNode }) =>
    open ? <div data-testid="dialog">{children}</div> : null,
  DialogContent: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  DialogHeader: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children: ReactNode }) => <h2>{children}</h2>,
  DialogDescription: ({ children }: { children: ReactNode }) => <p>{children}</p>,
  DialogFooter: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  AlertDialog: ({ isOpen, title, onConfirm }: { isOpen: boolean; title: string; onConfirm: () => void }) =>
    isOpen ? (
      <div role="alertdialog">
        {title}
        <button onClick={onConfirm}>Yes, cancel it</button>
      </div>
    ) : null,
}));
const removeMember = vi.fn();
vi.mock("@/app/(admin)/settings/team/actions", () => ({
  changeMemberRole: vi.fn(),
  inviteTeammate: vi.fn(),
  revokeInvite: vi.fn(),
  removeMember: (email: string) => removeMember(email),
}));
const cancelTransfer = vi.fn();
vi.mock("@/app/(admin)/settings/team/transfer-actions", () => ({
  startTransfer: vi.fn(),
  confirmTransfer: vi.fn(),
  cancelTransfer: () => cancelTransfer(),
  startCoOwner: (action: string, email: string) => startCoOwner(action, email),
  confirmCoOwner: vi.fn(),
}));
const startCoOwner = vi.fn();

import { TeamSettings } from "./TeamSettings";
import type { OwnershipTransfer, TeamMember } from "@/lib/api/platform-api";

const members: TeamMember[] = [
  { email: "owner@example.com", role: "owner", kind: "owner" },
  { email: "admin@example.com", role: "admin", kind: "invited" },
  { email: "staff@example.com", role: "staff", kind: "invited" },
];

function renderAs(role: string, email: string, transfer: OwnershipTransfer | null = null) {
  return render(
    <TeamSettings
      members={members}
      invitations={[]}
      canInvite
      currentRole={role}
      currentUserEmail={email}
      stores={[]}
      transfer={transfer}
    />,
  );
}

function row(email: string) {
  return screen.getByText(email).closest("li") as HTMLElement;
}

describe("TeamSettings ownership transfer", () => {
  beforeEach(() => cancelTransfer.mockReset());

  it("offers Make owner on admin rows to the owner only", () => {
    renderAs("owner", "owner@example.com");
    expect(within(row("admin@example.com")).getByRole("button", { name: /make owner/i })).toBeTruthy();
    expect(within(row("staff@example.com")).queryByRole("button", { name: /make owner/i })).toBeNull();
    expect(within(row("owner@example.com")).queryByRole("button", { name: /make owner/i })).toBeNull();
  });

  it("does not offer Make owner to an admin", () => {
    renderAs("admin", "admin@example.com");
    expect(screen.queryByRole("button", { name: /make owner/i })).toBeNull();
  });

  it("no longer tells the owner to contact support", () => {
    renderAs("owner", "owner@example.com");
    expect(screen.queryByText(/contact support/i)).toBeNull();
  });

  it("opens the transfer dialog for that admin", async () => {
    renderAs("owner", "owner@example.com");
    await userEvent.click(within(row("admin@example.com")).getByRole("button", { name: /make owner/i }));
    expect(screen.getByTestId("dialog").textContent).toContain("admin@example.com");
  });

  it("shows a pending transfer and cancels it after confirming", async () => {
    cancelTransfer.mockResolvedValue({ ok: true });
    renderAs("owner", "owner@example.com", {
      id: "tr-1", from_email: "owner@example.com", to_email: "admin@example.com",
      status: "pending", expires_at: "2027-01-07T10:00:00Z", created_at: "2026-12-31T10:00:00Z",
    });
    const banner = screen.getByRole("status");
    expect(banner.textContent).toContain("admin@example.com");
    expect(banner.textContent).toMatch(/7 January 2027|January 7, 2027|07\/01\/2027|1\/7\/2027/);
    expect(screen.queryByRole("button", { name: /make owner/i })).toBeNull();
    await userEvent.click(within(banner).getByRole("button", { name: /cancel transfer/i }));
    expect(cancelTransfer).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: /yes, cancel it/i }));
    expect(cancelTransfer).toHaveBeenCalled();
  });

  it("lets the owner finish entering the code for a transfer awaiting it", async () => {
    renderAs("owner", "owner@example.com", {
      id: "tr-1", from_email: "owner@example.com", to_email: "admin@example.com",
      status: "awaiting_code", created_at: "2026-12-31T10:00:00Z",
    });
    await userEvent.click(within(screen.getByRole("status")).getByRole("button", { name: /enter code/i }));
    expect(screen.getByLabelText(/code/i)).toBeTruthy();
  });

  it("tells an admin about a pending transfer without controls", () => {
    renderAs("admin", "admin@example.com", {
      id: "tr-1", from_email: "owner@example.com", to_email: "admin@example.com",
      status: "pending", expires_at: "2027-01-07T10:00:00Z", created_at: "2026-12-31T10:00:00Z",
    });
    expect(within(screen.getByRole("status")).queryByRole("button")).toBeNull();
  });
});

describe("TeamSettings remove from team", () => {
  beforeEach(() => removeMember.mockReset());

  it("offers Remove on every row the viewer may manage, never the owner or themselves", () => {
    renderAs("owner", "owner@example.com");
    expect(within(row("admin@example.com")).getByRole("button", { name: /remove admin@example.com/i })).toBeTruthy();
    expect(within(row("staff@example.com")).getByRole("button", { name: /remove staff@example.com/i })).toBeTruthy();
    expect(within(row("owner@example.com")).queryByRole("button", { name: /remove/i })).toBeNull();
  });

  it("lets an admin remove staff but not another admin", () => {
    renderAs("admin", "admin@example.com");
    expect(within(row("staff@example.com")).getByRole("button", { name: /remove staff@example.com/i })).toBeTruthy();
    expect(within(row("admin@example.com")).queryByRole("button", { name: /remove/i })).toBeNull();
  });

  it("asks before removing and removes only on yes", async () => {
    removeMember.mockResolvedValue({ ok: true });
    renderAs("owner", "owner@example.com");
    await userEvent.click(within(row("staff@example.com")).getByRole("button", { name: /remove staff@example.com/i }));
    expect(screen.getByRole("alertdialog").textContent).toMatch(/remove staff@example.com/i);
    expect(removeMember).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Yes, cancel it" }));
    expect(removeMember).toHaveBeenCalledWith("staff@example.com");
  });
});

describe("TeamSettings co-owners (#1565)", () => {
  const withCoOwner: TeamMember[] = [
    { email: "owner@example.com", role: "owner", kind: "owner" },
    { email: "co@example.com", role: "owner", kind: "invited" },
    { email: "admin@example.com", role: "admin", kind: "invited" },
    { email: "staff@example.com", role: "staff", kind: "invited" },
  ];
  function renderTeam(members: TeamMember[], role: string, email: string) {
    return render(
      <TeamSettings members={members} invitations={[]} canInvite currentRole={role} currentUserEmail={email} stores={[]} />,
    );
  }

  it("labels the main owner and co-owners", () => {
    renderTeam(withCoOwner, "owner", "owner@example.com");
    expect(row("owner@example.com").textContent).toMatch(/main owner/i);
    expect(row("co@example.com").textContent).toMatch(/co-owner/i);
  });

  it("any owner can make an admin a co-owner, through the code dialog", async () => {
    startCoOwner.mockResolvedValue({ ok: true });
    renderTeam(withCoOwner, "owner", "co@example.com");
    expect(within(row("staff@example.com")).queryByRole("button", { name: /make co-owner/i })).toBeNull();
    await userEvent.click(within(row("admin@example.com")).getByRole("button", { name: /make co-owner/i }));
    await userEvent.click(screen.getByRole("button", { name: /email me a code/i }));
    expect(startCoOwner).toHaveBeenCalledWith("grant", "admin@example.com");
    expect(screen.getByLabelText(/code/i)).toBeTruthy();
  });

  it("an admin sees no co-owner controls", () => {
    renderTeam(withCoOwner, "admin", "admin@example.com");
    expect(screen.queryByRole("button", { name: /co-owner|step down/i })).toBeNull();
  });

  it("a co-owner row has Remove co-owner, not Remove or a role picker", () => {
    renderTeam(withCoOwner, "owner", "owner@example.com");
    const co = row("co@example.com");
    expect(within(co).getByRole("button", { name: /remove co-owner/i })).toBeTruthy();
    expect(within(co).queryByRole("button", { name: /^remove co@example.com/i })).toBeNull();
  });

  it("a co-owner can step down but can't transfer ownership", () => {
    renderTeam(withCoOwner, "owner", "co@example.com");
    expect(within(row("co@example.com")).getByRole("button", { name: /step down/i })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /make owner/i })).toBeNull();
  });

  it("the main owner can hand ownership to a co-owner", () => {
    renderTeam(withCoOwner, "owner", "owner@example.com");
    expect(within(row("co@example.com")).getByRole("button", { name: /make owner/i })).toBeTruthy();
  });

  it("offers no more co-owners once there are three owners", () => {
    renderTeam(
      [...withCoOwner, { email: "co2@example.com", role: "owner", kind: "invited" }],
      "owner",
      "owner@example.com",
    );
    expect(screen.queryByRole("button", { name: /make co-owner/i })).toBeNull();
  });
});
