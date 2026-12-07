import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

// Pins SignInForm's Zitadel flow:
//   1. Submitting routes through signInWithZitadel.
//   2. A totpRequired result renders the Zitadel TOTP screen and mints
//      no session (no navigation).
//   3. Google is a full-page bounce through startAdminGoogleSignIn.

const signInWithZitadel = vi.fn();
const signInWithPassword = vi.fn();
const authMode = vi.hoisted(() => ({ cognito: false, cognitoGoogle: false }));
const confirmZitadelTotp = vi.fn();
const confirmEmailOTPLogin = vi.fn();
const resendEmailOTPCode = vi.fn();
const push = vi.fn();

vi.mock("@/app/login/actions", () => ({
  signInWithZitadel: (...args: unknown[]) => signInWithZitadel(...args),
  signInWithPassword: (...args: unknown[]) => signInWithPassword(...args),
  confirmZitadelTotp: (...args: unknown[]) => confirmZitadelTotp(...args),
  confirmMFALogin: vi.fn(),
  confirmEmailOTPLogin: (...args: unknown[]) => confirmEmailOTPLogin(...args),
  resendEmailOTPCode: (...args: unknown[]) => resendEmailOTPCode(...args),
}));

const startAdminGoogleSignIn = vi.fn();
const startCognitoGoogleSignIn = vi.fn();
vi.mock("@/app/auth/idp/actions", () => ({
  startAdminGoogleSignIn: (...args: unknown[]) => startAdminGoogleSignIn(...args),
  startCognitoGoogleSignIn: (...args: unknown[]) => startCognitoGoogleSignIn(...args),
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
}));

vi.mock("@/lib/auth/cross-domain-handoff", () => ({
  prepareCrossDomainNavigation: vi.fn(async () => ({ kind: "same-origin" })),
}));

vi.mock("@/lib/config", () => ({
  publicConfig: { zitadelIssuer: "https://auth.tesserix.app" },
  get isCognito() {
    return authMode.cognito;
  },
  get cognitoGoogleSignIn() {
    return authMode.cognitoGoogle;
  },
}));

import { SignInForm } from "./SignInForm";

const assign = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  assign.mockReset();
  Object.defineProperty(window, "location", {
    writable: true,
    value: { assign, origin: "https://admin.mark8ly.com" },
  });
});

async function fillAndSubmit() {
  await userEvent.type(screen.getByLabelText(/email address/i), "founder@example.com");
  await userEvent.type(screen.getByLabelText(/^password$/i), "correct-horse");
  await userEvent.click(screen.getByRole("button", { name: /^sign in$/i }));
}

describe("SignInForm — password submit", () => {
  it("submits through signInWithZitadel", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    await waitFor(() => expect(signInWithZitadel).toHaveBeenCalledTimes(1));
    expect(signInWithZitadel).toHaveBeenCalledWith({
      email: "founder@example.com",
      password: "correct-horse",
      authRequestId: "req-1",
    });
  });

  it("a totpRequired result renders the TOTP screen and mints no session", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: {
        multipleTenants: false,
        mfaRequired: false,
        emailOtpRequired: false,
        totpRequired: true,
        zitadelSessionId: "sess-1",
        zitadelSessionToken: "tok-1",
        zitadelTenantCode: "code-1",
      },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    // The TOTP screen replaces the credential form.
    await waitFor(() =>
      expect(screen.getByText(/two-factor check/i)).toBeInTheDocument(),
    );
    expect(screen.queryByLabelText(/email address/i)).not.toBeInTheDocument();

    // No session was minted: no navigation, no cross-domain handoff call.
    expect(push).not.toHaveBeenCalled();
    expect(confirmZitadelTotp).not.toHaveBeenCalled();
  });

  it("shows Google and offers no Apple button — Apple was GIP-only", () => {
    render(<SignInForm authRequestId="req-1" />);
    expect(
      screen.getByRole("button", { name: /continue with google/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /continue with apple/i }),
    ).not.toBeInTheDocument();
  });
});

describe("SignInForm — Google through Zitadel", () => {
  it("clicking Google calls startAdminGoogleSignIn and navigates to the returned authUrl", async () => {
    startAdminGoogleSignIn.mockResolvedValue({
      ok: true,
      authUrl: "https://zitadel.example/idp/authorize?intent=1",
    });

    render(<SignInForm authRequestId="req-1" />);
    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));

    await waitFor(() => expect(startAdminGoogleSignIn).toHaveBeenCalledWith("req-1"));
    await waitFor(() =>
      expect(assign).toHaveBeenCalledWith("https://zitadel.example/idp/authorize?intent=1"),
    );
  });

  it("renders a truthful, distinct message for a no_admin_account error and never suggests retrying", () => {
    render(
      <SignInForm
        authRequestId="req-1"
        googleErrorCode="no_admin_account"
      />,
    );

    const message = screen.getByRole("alert").textContent ?? "";
    expect(message.toLowerCase()).toContain("no admin account");
    expect(message.toLowerCase()).not.toMatch(/try again|retry/);
  });

  it("shows a generic error and stays on the form when startAdminGoogleSignIn fails", async () => {
    startAdminGoogleSignIn.mockResolvedValue({
      ok: false,
      message: "Google sign-in is temporarily unavailable. Please try again shortly.",
    });

    render(<SignInForm authRequestId="req-1" />);
    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toMatch(/temporarily unavailable/i),
    );
    expect(assign).not.toHaveBeenCalled();
  });
});

describe("SignInForm — Zitadel callbackUrl handoff (Important 1)", () => {
  it("a complete outcome with a callbackUrl navigates there instead of straight to the dashboard", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: {
        multipleTenants: false,
        mfaRequired: false,
        emailOtpRequired: false,
        callbackUrl: "https://admin.mark8ly.com/auth/callback?state=abc",
      },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    await waitFor(() =>
      expect(assign).toHaveBeenCalledWith(
        "https://admin.mark8ly.com/auth/callback?state=abc",
      ),
    );
    expect(push).not.toHaveBeenCalled();
  });

  it("a complete outcome with no callbackUrl falls back to the existing destination logic", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
    expect(assign).not.toHaveBeenCalled();
  });

  it("refuses to navigate to a callbackUrl on a foreign origin, and still completes login via the normal destination", async () => {
    const hostileUrl = "https://evil.example.com/steal?state=abc";
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: {
        multipleTenants: false,
        mfaRequired: false,
        emailOtpRequired: false,
        callbackUrl: hostileUrl,
      },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    // Login still completes — the session is already valid, so a
    // rejected callbackUrl must not strand the merchant.
    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
    expect(assign).not.toHaveBeenCalledWith(hostileUrl);
    expect(assign).not.toHaveBeenCalled();
  });
});

describe("SignInForm — handoffUrl validation (Minor)", () => {
  it("navigates to a handoffUrl on Zitadel's own hosted-login origin", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: {
        multipleTenants: false,
        mfaRequired: false,
        emailOtpRequired: false,
        handoffUrl: "https://auth.tesserix.app/ui/v2/login",
      },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    await waitFor(() =>
      expect(assign).toHaveBeenCalledWith("https://auth.tesserix.app/ui/v2/login"),
    );
  });

  it("refuses to navigate to a handoffUrl on an untrusted origin", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: {
        multipleTenants: false,
        mfaRequired: false,
        emailOtpRequired: false,
        handoffUrl: "https://evil.example.com/steal",
      },
    });

    render(<SignInForm authRequestId="req-1" />);
    await fillAndSubmit();

    await waitFor(() => expect(signInWithZitadel).toHaveBeenCalledTimes(1));
    expect(assign).not.toHaveBeenCalled();
  });
});

// #686 — a Google sign-in that hits auth-bff's email-OTP gate is redirected
// back to /login with ?challenge=email_otp instead of being refused. The
// form has to OPEN on the code step: the pending cookie rode in on that
// redirect, and there is no password submit to reach the step through.
describe("SignInForm — email-OTP challenge arriving by redirect", () => {
  it("renders the code step on first paint, not the password form", () => {
    render(<SignInForm authRequestId="ar-1" initialChallenge="email_otp" />);

    expect(screen.getByLabelText(/sign-in code/i)).toBeTruthy();
    expect(screen.queryByLabelText(/^password$/i)).toBeNull();
    // The email-OTP copy, not the authenticator-app copy.
    expect(screen.getByRole("heading", { name: /check your email/i })).toBeTruthy();
  });

  it("keeps the password form when no initial challenge is supplied — the untouched default", () => {
    render(<SignInForm authRequestId="ar-1" />);

    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
    expect(screen.queryByLabelText(/sign-in code/i)).toBeNull();
  });

  it("verifies through confirmEmailOTPLogin — the same resume path the password flow uses", async () => {
    confirmEmailOTPLogin.mockResolvedValue({ ok: true, data: { tenantId: "tenant-1" } });
    render(<SignInForm authRequestId="ar-1" initialChallenge="email_otp" />);

    await userEvent.type(screen.getByLabelText(/sign-in code/i), "123456");
    await userEvent.click(screen.getByRole("button", { name: /verify and continue/i }));

    await waitFor(() => expect(confirmEmailOTPLogin).toHaveBeenCalledWith("123456"));
    // Nothing but the code: the pending cookie carries the rest.
    expect(confirmEmailOTPLogin.mock.calls[0]).toHaveLength(1);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
  });

  it("lands on /pick-tenant when the redirect flagged a multi-store account", async () => {
    confirmEmailOTPLogin.mockResolvedValue({ ok: true, data: { tenantId: "tenant-1" } });
    render(
      <SignInForm
                authRequestId="ar-1"
        initialChallenge="email_otp"
        initialMultipleTenants
      />,
    );

    await userEvent.type(screen.getByLabelText(/sign-in code/i), "123456");
    await userEvent.click(screen.getByRole("button", { name: /verify and continue/i }));

    await waitFor(() => expect(push).toHaveBeenCalledWith("/pick-tenant"));
  });

  it("offers the resend affordance the password email-OTP step has", async () => {
    resendEmailOTPCode.mockResolvedValue({ ok: true, data: null });
    render(<SignInForm authRequestId="ar-1" initialChallenge="email_otp" />);

    await userEvent.click(screen.getByRole("button", { name: /send a new code/i }));

    await waitFor(() => expect(resendEmailOTPCode).toHaveBeenCalled());
  });

  it("re-enters through /login/authorize on cancel, because this page's auth request is already spent", async () => {
    render(<SignInForm authRequestId="ar-1" initialChallenge="email_otp" />);

    await userEvent.click(screen.getByRole("button", { name: /use a different account/i }));

    expect(assign).toHaveBeenCalledWith("/login/authorize");
  });

  it("cancel on the PASSWORD email-OTP step still just reveals the form — no navigation", async () => {
    signInWithZitadel.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: false, emailOtpRequired: true },
    });
    render(<SignInForm authRequestId="ar-1" />);

    await fillAndSubmit();
    await waitFor(() => expect(screen.getByLabelText(/sign-in code/i)).toBeTruthy());

    await userEvent.click(screen.getByRole("button", { name: /use a different account/i }));

    expect(assign).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
  });
});

describe("SignInForm — Cognito (NEXT_PUBLIC_AUTH_PROVIDER=cognito)", () => {
  beforeEach(() => {
    authMode.cognito = true;
  });
  afterEach(() => {
    authMode.cognito = false;
  });

  it("submits through signInWithPassword, shows no Google button, and lands on the dashboard", async () => {
    signInWithPassword.mockResolvedValue({
      ok: true,
      data: { tenantId: "t1", multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm />);
    expect(screen.queryByRole("button", { name: /google/i })).toBeNull();
    await fillAndSubmit();

    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
    expect(signInWithPassword).toHaveBeenCalledWith({ email: "founder@example.com", password: "correct-horse" });
    expect(signInWithZitadel).not.toHaveBeenCalled();
  });
});

describe("SignInForm — Google on Cognito (NEXT_PUBLIC_GOOGLE_SIGNIN)", () => {
  beforeEach(() => {
    authMode.cognito = true;
    authMode.cognitoGoogle = true;
  });
  afterEach(() => {
    authMode.cognito = false;
    authMode.cognitoGoogle = false;
  });

  it("hides the button when the flag is off", () => {
    authMode.cognitoGoogle = false;
    render(<SignInForm />);
    expect(screen.queryByRole("button", { name: /google/i })).toBeNull();
  });

  it("starts through marketplace-api with the page's returnUrl and navigates to Google", async () => {
    startCognitoGoogleSignIn.mockResolvedValue({ ok: true, authUrl: "https://accounts.google.com/o/oauth2/v2/auth?x=1" });
    render(<SignInForm returnUrl="https://bondi-admin.dev.mark8ly.com/dashboard" />);

    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));

    await waitFor(() =>
      expect(startCognitoGoogleSignIn).toHaveBeenCalledWith("https://bondi-admin.dev.mark8ly.com/dashboard"),
    );
    await waitFor(() => expect(assign).toHaveBeenCalledWith("https://accounts.google.com/o/oauth2/v2/auth?x=1"));
    expect(startAdminGoogleSignIn).not.toHaveBeenCalled();
  });

  it.each([
    ["no_account", /no mark8ly seller account for this google email/i],
    ["account_disabled", /disabled\. contact support/i],
    ["email_not_verified", /email isn't verified/i],
    ["invalid_state", /link expired/i],
    ["google_failed", /didn't complete/i],
    ["unavailable", /unavailable right now/i],
    ["internal_error", /unavailable right now/i],
  ])("shows the message for %s", (code, copy) => {
    render(<SignInForm googleErrorCode={code} />);
    expect(screen.getByRole("alert").textContent).toMatch(copy);
  });

  it("opens on the authenticator step for a Google MFA arrival, and cancel just shows the form", async () => {
    render(<SignInForm initialChallenge="mfa" />);
    expect(screen.getByRole("heading", { name: /two-factor check/i })).toBeTruthy();

    await userEvent.click(screen.getByRole("button", { name: /use a different account/i }));

    expect(assign).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
  });
});

describe("SignInForm — Zitadel ignores the Cognito Google flag", () => {
  it("still starts Google through Zitadel when not Cognito", async () => {
    authMode.cognitoGoogle = true;
    startAdminGoogleSignIn.mockResolvedValue({ ok: true, authUrl: "https://zitadel.example/x" });
    render(<SignInForm authRequestId="req-1" />);

    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));

    await waitFor(() => expect(startAdminGoogleSignIn).toHaveBeenCalledWith("req-1"));
    expect(startCognitoGoogleSignIn).not.toHaveBeenCalled();
    authMode.cognitoGoogle = false;
  });
});

describe("SignInForm — forgot password link", () => {
  // The reset flow can only send the user back to their store's sign-in
  // when the returnUrl travels with them.
  it("carries the returnUrl to /forgot-password", () => {
    render(<SignInForm returnUrl="https://bondi-admin.dev.mark8ly.com/dashboard" />);
    expect(screen.getByRole("link", { name: /forgot password/i }).getAttribute("href")).toBe(
      "/forgot-password?returnUrl=https%3A%2F%2Fbondi-admin.dev.mark8ly.com%2Fdashboard",
    );
  });

  it("links to bare /forgot-password without a returnUrl", () => {
    render(<SignInForm />);
    expect(screen.getByRole("link", { name: /forgot password/i }).getAttribute("href")).toBe("/forgot-password");
  });
});
