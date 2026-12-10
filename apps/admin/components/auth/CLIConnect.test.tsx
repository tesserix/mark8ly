import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
const mocks = vi.hoisted(() => ({
  prepare: vi.fn(),
  approve: vi.fn(),
  submit: vi.fn(),
  seal: vi.fn(),
}));
vi.mock("@/app/cli/login/actions", () => ({
  prepareCLIConnection: mocks.prepare,
  approveCLIConnection: mocks.approve,
}));
vi.mock("@/lib/auth/cli-browser", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/auth/cli-browser")>()),
  submitCLIResponse: mocks.submit,
}));
vi.mock("@/lib/auth/cli-browser-crypto", () => ({ sealCLIToken: mocks.seal }));
vi.mock("./SignInForm", () => ({
  SignInForm: ({ onAuthenticated }: { onAuthenticated: () => void }) => (
    <button onClick={onAuthenticated}>Complete sign-in</button>
  ),
}));
import { CLIConnect } from "./CLIConnect";
const request = {
  admin: "https://wear-your-art-admin.mark8ly.com",
  state: "s".repeat(43),
  key: "k".repeat(392),
  callback: "http://127.0.0.1:12345/callback",
};
const store = { id: "store-a", name: "Wear Your Art", slug: "wear-your-art" };
beforeEach(() => {
  vi.clearAllMocks();
  mocks.prepare.mockResolvedValue({ ok: true, store });
  mocks.approve.mockResolvedValue({ ok: true, token: "synthetic-cli-grant" });
  mocks.seal.mockResolvedValue({ ciphertext: "encrypted" });
});
describe("CLI connection approval", () => {
  it("requires explicit approval after sign-in and returns only the encrypted grant", async () => {
    render(<CLIConnect request={request} initialStore={null} />);
    await userEvent.click(screen.getByText("Complete sign-in"));
    expect(await screen.findByText("Wear Your Art")).toBeVisible();
    expect(mocks.approve).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Connect CLI" }));
    expect(mocks.approve).toHaveBeenCalledWith(request);
    expect(mocks.seal).toHaveBeenCalledWith(request, "synthetic-cli-grant");
    expect(mocks.submit).toHaveBeenCalledWith(request, {
      payload: '{"ciphertext":"encrypted"}',
    });
  });
  it("does not return a credential after access is revoked or the user cancels", async () => {
    mocks.approve.mockResolvedValue({ ok: false, message: "Access revoked" });
    render(<CLIConnect request={request} initialStore={store} />);
    await userEvent.click(screen.getByRole("button", { name: "Connect CLI" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Access revoked",
    );
    expect(mocks.seal).not.toHaveBeenCalled();
    await userEvent.click(
      screen.getByRole("button", { name: "Cancel connection" }),
    );
    expect(mocks.submit).toHaveBeenCalledWith(request, {
      error: "access_denied",
    });
  });
});
