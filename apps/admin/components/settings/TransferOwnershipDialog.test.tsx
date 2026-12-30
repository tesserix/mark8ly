import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";

vi.mock("@tesserix/web", () => ({
  Dialog: ({ open, children }: { open?: boolean; children: ReactNode }) =>
    open ? <div data-testid="dialog">{children}</div> : null,
  DialogContent: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  DialogHeader: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children: ReactNode }) => <h2>{children}</h2>,
  DialogDescription: ({ children }: { children: ReactNode }) => <p>{children}</p>,
  DialogFooter: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));

const startTransfer = vi.fn();
const confirmTransfer = vi.fn();
vi.mock("@/app/(admin)/settings/team/transfer-actions", () => ({
  startTransfer: (...a: unknown[]) => startTransfer(...a),
  confirmTransfer: (...a: unknown[]) => confirmTransfer(...a),
}));

import { TransferOwnershipDialog } from "./TransferOwnershipDialog";

describe("TransferOwnershipDialog", () => {
  beforeEach(() => {
    startTransfer.mockReset();
    confirmTransfer.mockReset();
  });

  it("explains what moves, then asks for the emailed code", async () => {
    startTransfer.mockResolvedValue({ ok: true });
    confirmTransfer.mockResolvedValue({ ok: true });
    const onDone = vi.fn();
    render(<TransferOwnershipDialog open targetEmail="admin@example.com" onClose={vi.fn()} onDone={onDone} />);

    const dialog = screen.getByTestId("dialog");
    expect(dialog.textContent).toMatch(/billing/i);
    expect(dialog.textContent).toMatch(/domains/i);
    expect(dialog.textContent).toMatch(/app credentials/i);
    expect(dialog.textContent).toMatch(/delete the account/i);
    expect(dialog.textContent).toMatch(/you become an admin/i);
    expect(dialog.textContent).toMatch(/payment and shipping accounts/i);

    await userEvent.click(screen.getByRole("button", { name: /email me a code/i }));
    expect(startTransfer).toHaveBeenCalledWith("admin@example.com");

    await userEvent.type(screen.getByLabelText(/code/i), "123456");
    await userEvent.click(screen.getByRole("button", { name: /send transfer/i }));
    expect(confirmTransfer).toHaveBeenCalledWith("123456");
    expect(onDone).toHaveBeenCalled();
  });

  it("shows the server's message for a wrong code and stays open", async () => {
    startTransfer.mockResolvedValue({ ok: true });
    confirmTransfer.mockResolvedValue({ ok: false, code: "code_invalid", message: "That code is not right." });
    const onDone = vi.fn();
    render(<TransferOwnershipDialog open targetEmail="admin@example.com" onClose={vi.fn()} onDone={onDone} />);
    await userEvent.click(screen.getByRole("button", { name: /email me a code/i }));
    await userEvent.type(screen.getByLabelText(/code/i), "000000");
    await userEvent.click(screen.getByRole("button", { name: /send transfer/i }));
    expect(screen.getByRole("alert").textContent).toBe("That code is not right.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("only accepts six digits", async () => {
    startTransfer.mockResolvedValue({ ok: true });
    render(<TransferOwnershipDialog open targetEmail="admin@example.com" onClose={vi.fn()} onDone={vi.fn()} />);
    await userEvent.click(screen.getByRole("button", { name: /email me a code/i }));
    await userEvent.type(screen.getByLabelText(/code/i), "12ab3");
    expect(screen.getByRole("button", { name: /send transfer/i })).toBeDisabled();
  });

  it("shows why the transfer cannot start", async () => {
    startTransfer.mockResolvedValue({ ok: false, code: "target_owns_another_store", message: "This admin already owns another store." });
    render(<TransferOwnershipDialog open targetEmail="admin@example.com" onClose={vi.fn()} onDone={vi.fn()} />);
    await userEvent.click(screen.getByRole("button", { name: /email me a code/i }));
    expect(screen.getByRole("alert").textContent).toBe("This admin already owns another store.");
    expect(screen.queryByLabelText(/code/i)).toBeNull();
  });
});
