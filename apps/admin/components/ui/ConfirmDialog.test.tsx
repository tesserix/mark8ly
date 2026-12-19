import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { useConfirm } from "./ConfirmDialog";

function Harness({ onResult }: { onResult: (ok: boolean) => void }) {
  const { confirm, dialog } = useConfirm();
  return (
    <>
      <button onClick={async () => onResult(await confirm({ title: "Send it?", message: "This cannot be undone.", confirmLabel: "Send" }))}>ask</button>
      {dialog}
    </>
  );
}

describe("useConfirm", () => {
  it("resolves true when confirmed and false when cancelled", async () => {
    const results: boolean[] = [];
    render(<Harness onResult={(ok) => results.push(ok)} />);
    const user = userEvent.setup();

    await user.click(screen.getByText("ask"));
    expect(await screen.findByText("Send it?")).toBeTruthy();
    await act(async () => { await user.click(screen.getByRole("button", { name: "Send" })); });

    await user.click(screen.getByText("ask"));
    await act(async () => { await user.click(await screen.findByRole("button", { name: "Cancel" })); });

    expect(results).toEqual([true, false]);
  });
});
