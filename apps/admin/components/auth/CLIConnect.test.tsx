import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { CLIConnect } from "./CLIConnect";

const mocks = vi.hoisted(() => ({
  approve: vi.fn(),
  seal: vi.fn(),
  submit: vi.fn(),
}));
vi.mock("@/app/cli/login/actions", () => ({
  approveCLIConnection: mocks.approve,
}));
vi.mock("@/lib/auth/cli-browser-crypto", () => ({ sealCLIToken: mocks.seal }));
vi.mock("@/lib/auth/cli-browser", async (original) => ({
  ...(await original<object>()),
  submitCLIResponse: mocks.submit,
}));
vi.mock("./SignInForm", () => ({
  SignInForm: ({
    onAuthenticated,
  }: {
    onAuthenticated: (identity: {
      idToken: string;
      uid: string;
    }) => Promise<void>;
  }) => (
    <button
      onClick={() =>
        onAuthenticated({ idToken: "synthetic-token", uid: "user-a" })
      }
    >
      Complete browser sign-in
    </button>
  ),
}));
const request = {
  callback: "http://127.0.0.1:54321/callback",
  state: "s".repeat(43),
  key: "k".repeat(392),
  admin: "https://wear-your-art-admin.mark8ly.com",
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.approve.mockResolvedValue({
    ok: true,
    store: { id: "store-a", name: "Wear Your Art", slug: "wear-your-art" },
  });
  mocks.seal.mockResolvedValue({
    version: 1,
    key: "encrypted-key",
    nonce: "nonce",
    ciphertext: "encrypted-token",
  });
});

describe("CLI browser consent", () => {
  it("waits for sign-in and explicit approval, then posts only the encrypted response", async () => {
    render(<CLIConnect request={request} />);
    expect(mocks.submit).not.toHaveBeenCalled();
    fireEvent.click(
      screen.getByRole("button", { name: "Complete browser sign-in" }),
    );
    await screen.findByRole("button", { name: "Connect CLI", exact: true });
    expect(mocks.seal).not.toHaveBeenCalled();
    expect(document.body.innerHTML).not.toContain("synthetic-token");
    fireEvent.click(
      screen.getByRole("button", { name: "Connect CLI", exact: true }),
    );
    await waitFor(() =>
      expect(mocks.submit).toHaveBeenCalledWith(request, {
        payload: JSON.stringify({
          version: 1,
          key: "encrypted-key",
          nonce: "nonce",
          ciphertext: "encrypted-token",
        }),
      }),
    );
    expect(mocks.approve).toHaveBeenCalledTimes(2);
  });
  it("does not return a token when access is denied", async () => {
    mocks.approve.mockResolvedValue({ ok: false, message: "Access denied" });
    render(<CLIConnect request={request} />);
    fireEvent.click(
      screen.getByRole("button", { name: "Complete browser sign-in" }),
    );
    await screen.findByRole("alert");
    expect(mocks.submit).not.toHaveBeenCalled();
    expect(mocks.seal).not.toHaveBeenCalled();
    expect(
      screen.queryByRole("button", { name: "Connect CLI", exact: true }),
    ).not.toBeInTheDocument();
  });
  it("returns cancellation without a credential", () => {
    render(<CLIConnect request={request} />);
    fireEvent.click(screen.getByRole("button", { name: "Cancel connection" }));
    expect(mocks.submit).toHaveBeenCalledWith(request, {
      error: "access_denied",
    });
    expect(mocks.seal).not.toHaveBeenCalled();
  });
});
