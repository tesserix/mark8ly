import type { ComponentProps, ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { renderToString } from "react-dom/server";
import { SignInForm } from "./SignInForm";

const mocks = vi.hoisted(() => ({
  signIn: vi.fn(),
  password: vi.fn(),
  mfa: vi.fn(),
  email: vi.fn(),
  push: vi.fn(),
}));
vi.mock("@/lib/auth/cross-domain-handoff", () => ({
  prepareCrossDomainNavigation: vi.fn(),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: mocks.push }) }));
vi.mock("@/lib/gip/signup", () => ({
  signInWithPassword: mocks.password,
  signInWithGoogle: vi.fn(),
  signInWithApple: vi.fn(),
  GIPError: class extends Error {},
}));
vi.mock("@/app/login/actions", () => ({
  signIn: mocks.signIn,
  confirmMFALogin: mocks.mfa,
  confirmEmailLogin: mocks.email,
}));
vi.mock("@tesserix/web", () => ({
  Input: (props: ComponentProps<"input">) => <input {...props} />,
}));
vi.mock("@repo/ui/field", () => ({
  Field: ({
    id,
    label,
    children,
  }: {
    id: string;
    label: string;
    children: ReactNode;
  }) => (
    <div>
      <label htmlFor={id}>{label}</label>
      {children}
    </div>
  ),
}));

beforeEach(() => {
  vi.clearAllMocks();
  mocks.password.mockResolvedValue({
    idToken: "synthetic-token",
    uid: "user-a",
  });
  mocks.mfa.mockResolvedValue({ ok: true, data: { tenantId: "tenant-a" } });
  mocks.email.mockResolvedValue({ ok: true, data: { tenantId: "tenant-a" } });
});

async function submit() {
  fireEvent.change(screen.getByLabelText("Email address"), {
    target: { value: "synthetic@example.test" },
  });
  fireEvent.change(screen.getByLabelText("Password"), {
    target: { value: "synthetic-password" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in", exact: true }));
  await waitFor(() => expect(mocks.signIn).toHaveBeenCalled());
}

describe("CLI sign-in continuation", () => {
  it.each(["none", "totp", "email"])(
    "returns the fresh token only after completed %s verification",
    async (kind) => {
      mocks.signIn.mockResolvedValue({
        ok: true,
        data: {
          multipleTenants: false,
          mfaRequired: kind === "totp",
          emailOtpRequired: kind === "email",
        },
      });
      const completed = vi.fn();
      render(<SignInForm onAuthenticated={completed} />);
      await submit();
      if (kind !== "none") {
        expect(completed).not.toHaveBeenCalled();
        await screen.findByLabelText("Verification code");
        fireEvent.change(screen.getByLabelText("Verification code"), {
          target: { value: "123456" },
        });
        fireEvent.click(
          screen.getByRole("button", { name: "Verify and continue" }),
        );
      }
      await waitFor(() =>
        expect(completed).toHaveBeenCalledWith({
          idToken: "synthetic-token",
          uid: "user-a",
        }),
      );
      expect(mocks.push).not.toHaveBeenCalled();
    },
  );
  it("does not return a token after failed MFA", async () => {
    mocks.signIn.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: true },
    });
    mocks.mfa.mockResolvedValue({ ok: false, message: "Invalid code" });
    const completed = vi.fn();
    render(<SignInForm onAuthenticated={completed} />);
    await submit();
    fireEvent.change(await screen.findByLabelText("Verification code"), {
      target: { value: "123456" },
    });
    fireEvent.click(
      screen.getByRole("button", { name: "Verify and continue" }),
    );
    await screen.findByText("Invalid code");
    expect(completed).not.toHaveBeenCalled();
  });
  it("keeps normal admin sign-in navigation when no CLI continuation is supplied", async () => {
    mocks.signIn.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: false },
    });
    render(<SignInForm />);
    await submit();
    await waitFor(() => expect(mocks.push).toHaveBeenCalledWith("/dashboard"));
  });
});

it("keeps sign-in controls disabled in server HTML and prevents credential GET submissions", () => {
  const fragment = document.createElement("div");
  fragment.innerHTML = renderToString(<SignInForm />);
  expect(fragment.querySelector("button[type=submit]")).toHaveAttribute(
    "disabled",
  );
  expect(fragment.querySelector("form")).toHaveAttribute("method", "post");
});
