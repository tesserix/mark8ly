import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

// Pins SignInForm:
//   1. Submitting routes through signInWithPassword (marketplace-api, Cognito).
//   2. A step-up result opens the code step and mints no session.
//   3. Google (behind NEXT_PUBLIC_GOOGLE_SIGNIN) is a full-page bounce
//      through startCognitoGoogleSignIn.

const signInWithPassword = vi.fn();
const flags = vi.hoisted(() => ({ cognitoGoogle: false }));
const confirmEmailOTPLogin = vi.fn();
const resendEmailOTPCode = vi.fn();
const push = vi.fn();

const beginPasskeySignIn = vi.fn();
const finishPasskeySignIn = vi.fn();

vi.mock("@/app/login/actions", () => ({
  signInWithPassword: (...args: unknown[]) => signInWithPassword(...args),
  confirmMFALogin: vi.fn(),
  confirmEmailOTPLogin: (...args: unknown[]) => confirmEmailOTPLogin(...args),
  resendEmailOTPCode: (...args: unknown[]) => resendEmailOTPCode(...args),
  beginPasskeySignIn: (...args: unknown[]) => beginPasskeySignIn(...args),
  finishPasskeySignIn: (...args: unknown[]) => finishPasskeySignIn(...args),
}));

const webauthn = vi.hoisted(() => ({
  browserSupportsWebAuthn: vi.fn(),
  browserSupportsWebAuthnAutofill: vi.fn(),
  startAuthentication: vi.fn(),
  cancelCeremony: vi.fn(),
}));
vi.mock("@simplewebauthn/browser", () => ({
  browserSupportsWebAuthn: webauthn.browserSupportsWebAuthn,
  browserSupportsWebAuthnAutofill: webauthn.browserSupportsWebAuthnAutofill,
  startAuthentication: webauthn.startAuthentication,
  WebAuthnAbortService: { cancelCeremony: webauthn.cancelCeremony },
}));

const markPasskeyDone = vi.fn();
vi.mock("@/lib/auth/passkey-offer", () => ({
  markPasskeyDone: () => markPasskeyDone(),
}));

const startCognitoGoogleSignIn = vi.fn();
vi.mock("@/app/auth/idp/actions", () => ({
  startCognitoGoogleSignIn: (...args: unknown[]) => startCognitoGoogleSignIn(...args),
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
}));

vi.mock("@/lib/auth/cross-domain-handoff", () => ({
  prepareCrossDomainNavigation: vi.fn(async () => ({ kind: "same-origin" })),
}));

vi.mock("@/lib/config", () => ({
  get cognitoGoogleSignIn() {
    return flags.cognitoGoogle;
  },
}));

import { SignInForm } from "./SignInForm";

const assign = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  assign.mockReset();
  Object.defineProperty(window, "location", {
    writable: true,
    value: { assign, origin: "https://admin.mark8ly.com", host: "admin.mark8ly.com" },
  });
  webauthn.browserSupportsWebAuthn.mockReturnValue(true);
  webauthn.browserSupportsWebAuthnAutofill.mockResolvedValue(false);
});

async function fillAndSubmit() {
  await userEvent.type(screen.getByLabelText(/email address/i), "founder@example.com");
  await userEvent.type(screen.getByLabelText(/^password$/i), "correct-horse");
  await userEvent.click(screen.getByRole("button", { name: /^sign in$/i }));
}

describe("SignInForm — password submit", () => {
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
    expect(assign).not.toHaveBeenCalled();
  });

  it("an mfaRequired result renders the authenticator step and mints no session", async () => {
    signInWithPassword.mockResolvedValue({
      ok: true,
      data: { tenantId: "t1", multipleTenants: false, mfaRequired: true, emailOtpRequired: false },
    });

    render(<SignInForm />);
    await fillAndSubmit();

    await waitFor(() =>
      expect(screen.getByRole("heading", { name: /two-factor check/i })).toBeInTheDocument(),
    );
    expect(screen.queryByLabelText(/email address/i)).not.toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();
  });
});

// #686 — a Google sign-in that hits the email-OTP gate is redirected
// back to /login with ?challenge=email_otp instead of being refused. The
// form has to OPEN on the code step: the pending cookie rode in on that
// redirect, and there is no password submit to reach the step through.
describe("SignInForm — email-OTP challenge arriving by redirect", () => {
  it("renders the code step on first paint, not the password form", () => {
    render(<SignInForm initialChallenge="email_otp" />);

    expect(screen.getByLabelText(/sign-in code/i)).toBeTruthy();
    expect(screen.queryByLabelText(/^password$/i)).toBeNull();
    // The email-OTP copy, not the authenticator-app copy.
    expect(screen.getByRole("heading", { name: /check your email/i })).toBeTruthy();
  });

  it("keeps the password form when no initial challenge is supplied — the untouched default", () => {
    render(<SignInForm />);

    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
    expect(screen.queryByLabelText(/sign-in code/i)).toBeNull();
  });

  it("verifies through confirmEmailOTPLogin — the same resume path the password flow uses", async () => {
    confirmEmailOTPLogin.mockResolvedValue({ ok: true, data: { tenantId: "tenant-1" } });
    render(<SignInForm initialChallenge="email_otp" />);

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
    render(<SignInForm initialChallenge="email_otp" />);

    await userEvent.click(screen.getByRole("button", { name: /send a new code/i }));

    await waitFor(() => expect(resendEmailOTPCode).toHaveBeenCalled());
  });

  it("cancel just reveals the password form — no navigation", async () => {
    render(<SignInForm initialChallenge="email_otp" />);

    await userEvent.click(screen.getByRole("button", { name: /use a different account/i }));

    expect(assign).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
  });

  it("cancel on the PASSWORD email-OTP step still just reveals the form — no navigation", async () => {
    signInWithPassword.mockResolvedValue({
      ok: true,
      data: { multipleTenants: false, mfaRequired: false, emailOtpRequired: true },
    });
    render(<SignInForm />);

    await fillAndSubmit();
    await waitFor(() => expect(screen.getByLabelText(/sign-in code/i)).toBeTruthy());

    await userEvent.click(screen.getByRole("button", { name: /use a different account/i }));

    expect(assign).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^password$/i)).toBeTruthy();
  });
});

describe("SignInForm — Google (NEXT_PUBLIC_GOOGLE_SIGNIN)", () => {
  beforeEach(() => {
    flags.cognitoGoogle = true;
  });
  afterEach(() => {
    flags.cognitoGoogle = false;
  });

  it("hides the button when the flag is off", () => {
    flags.cognitoGoogle = false;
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
  });

  it("re-enables the form when the page is restored from the back/forward cache after leaving for Google", async () => {
    startCognitoGoogleSignIn.mockResolvedValue({ ok: true, authUrl: "https://accounts.google.com/o/oauth2/v2/auth?x=1" });
    render(<SignInForm />);
    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));
    await waitFor(() => expect(screen.getByRole("button", { name: /opening google/i })).toBeDisabled());

    fireEvent(window, Object.assign(new Event("pageshow"), { persisted: true }));

    await waitFor(() => expect(screen.getByRole("button", { name: /continue with google/i })).toBeEnabled());
    expect(screen.getByRole("button", { name: /^sign in$/i })).toBeEnabled();
  });

  it("shows a generic error and stays on the form when the start fails", async () => {
    startCognitoGoogleSignIn.mockResolvedValue({
      ok: false,
      message: "Sign-in is unavailable right now. Try again shortly.",
    });
    render(<SignInForm />);
    await userEvent.click(screen.getByRole("button", { name: /continue with google/i }));

    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/unavailable right now/i));
    expect(assign).not.toHaveBeenCalled();
  });

  it("offers no Apple button", () => {
    render(<SignInForm />);
    expect(screen.queryByRole("button", { name: /continue with apple/i })).not.toBeInTheDocument();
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

describe("SignInForm — passkey", () => {
  const passkeyButton = () => screen.queryByRole("button", { name: /sign in with a passkey/i });
  const assertion = { id: "cred-1", type: "public-key" };

  function beginOk() {
    beginPasskeySignIn.mockResolvedValue({
      ok: true,
      data: { challengeId: "ch-1", options: { challenge: "abc" } },
    });
  }

  it("shows the passkey button on a mark8ly host", () => {
    render(<SignInForm />);
    expect(passkeyButton()).toBeInTheDocument();
    expect(screen.getByLabelText(/email address/i)).toHaveAttribute("autocomplete", "username webauthn");
  });

  it("hides it on a custom admin domain", () => {
    Object.defineProperty(window, "location", {
      writable: true,
      value: { assign, origin: "https://admin.bondi.com.au", host: "admin.bondi.com.au" },
    });
    render(<SignInForm />);
    expect(passkeyButton()).toBeNull();
    expect(screen.getByLabelText(/email address/i)).toHaveAttribute("autocomplete", "email");
  });

  it("hides it when WebAuthn is unsupported", () => {
    webauthn.browserSupportsWebAuthn.mockReturnValue(false);
    render(<SignInForm />);
    expect(passkeyButton()).toBeNull();
    expect(screen.getByLabelText(/email address/i)).toHaveAttribute("autocomplete", "email");
  });

  it("signs in and routes like a password sign-in", async () => {
    beginOk();
    webauthn.startAuthentication.mockResolvedValue(assertion);
    finishPasskeySignIn.mockResolvedValue({
      ok: true,
      data: { tenantId: "t1", multipleTenants: true, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm />);
    await userEvent.click(passkeyButton()!);

    await waitFor(() => expect(push).toHaveBeenCalledWith("/pick-tenant"));
    expect(webauthn.startAuthentication).toHaveBeenCalledWith({
      optionsJSON: { challenge: "abc" },
      useBrowserAutofill: false,
    });
    expect(finishPasskeySignIn).toHaveBeenCalledWith({ challengeId: "ch-1", credential: assertion });
    expect(markPasskeyDone).toHaveBeenCalledOnce();
    expect(signInWithPassword).not.toHaveBeenCalled();
  });

  it("goes to the returnUrl after a passkey sign-in", async () => {
    beginOk();
    webauthn.startAuthentication.mockResolvedValue(assertion);
    finishPasskeySignIn.mockResolvedValue({
      ok: true,
      data: { tenantId: "t1", multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm returnUrl="https://bondi-admin.dev.mark8ly.com/orders" />);
    await userEvent.click(passkeyButton()!);

    await waitFor(() => expect(assign).toHaveBeenCalledWith("https://bondi-admin.dev.mark8ly.com/orders"));
  });

  it("a cancelled or empty prompt explains itself without failing", async () => {
    beginOk();
    webauthn.startAuthentication.mockRejectedValue(
      Object.assign(new Error("The operation either timed out or was not allowed."), { name: "NotAllowedError" }),
    );

    render(<SignInForm />);
    await userEvent.click(passkeyButton()!);

    expect(await screen.findByText(/No passkey was used/)).toBeInTheDocument();
    expect(finishPasskeySignIn).not.toHaveBeenCalled();
    expect(markPasskeyDone).not.toHaveBeenCalled();
  });

  it("any other failure shows the passkey message", async () => {
    beginOk();
    webauthn.startAuthentication.mockRejectedValue(
      Object.assign(new Error("boom"), { name: "UnknownError" }),
    );

    render(<SignInForm />);
    await userEvent.click(passkeyButton()!);

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toBe(
        "That passkey didn't work. Try again or use your password.",
      ),
    );
  });

  it("hides the button for good when passkeys are off on this stage", async () => {
    beginPasskeySignIn.mockResolvedValue({ ok: false, code: "not_found", message: "" });

    render(<SignInForm />);
    await userEvent.click(passkeyButton()!);

    await waitFor(() => expect(passkeyButton()).toBeNull());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(webauthn.startAuthentication).not.toHaveBeenCalled();
  });

  it("starts an autofill request on mount and cancels it on password submit", async () => {
    webauthn.browserSupportsWebAuthnAutofill.mockResolvedValue(true);
    beginOk();
    webauthn.startAuthentication.mockReturnValue(new Promise(() => {}));
    signInWithPassword.mockResolvedValue({
      ok: true,
      data: { tenantId: "t1", multipleTenants: false, mfaRequired: false, emailOtpRequired: false },
    });

    render(<SignInForm />);
    await waitFor(() =>
      expect(webauthn.startAuthentication).toHaveBeenCalledWith({
        optionsJSON: { challenge: "abc" },
        useBrowserAutofill: true,
      }),
    );

    await fillAndSubmit();
    expect(webauthn.cancelCeremony).toHaveBeenCalled();
    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
  });

  describe("autofill challenge refresh", () => {
    const autofillCalls = () =>
      webauthn.startAuthentication.mock.calls.filter(([o]) => o.useBrowserAutofill).length;

    async function mountWithAutofill() {
      webauthn.browserSupportsWebAuthnAutofill.mockResolvedValue(true);
      beginOk();
      webauthn.startAuthentication.mockReturnValue(new Promise(() => {}));
      render(<SignInForm />);
      await waitFor(() => expect(autofillCalls()).toBe(1));
    }

    beforeEach(() => {
      vi.useFakeTimers({ toFake: ["Date"] });
      vi.setSystemTime(0);
    });
    afterEach(() => vi.useRealTimers());

    it("focusing the email field after 4 minutes starts a fresh request", async () => {
      await mountWithAutofill();
      vi.setSystemTime(4 * 60_000 + 1_000);
      fireEvent.focus(screen.getByLabelText(/email address/i));
      await waitFor(() => expect(autofillCalls()).toBe(2));
      expect(beginPasskeySignIn).toHaveBeenCalledTimes(2);
    });

    it("focusing within the first minute keeps the open request", async () => {
      await mountWithAutofill();
      vi.setSystemTime(60_000);
      fireEvent.focus(screen.getByLabelText(/email address/i));
      await Promise.resolve();
      await new Promise((r) => setTimeout(r, 20));
      expect(beginPasskeySignIn).toHaveBeenCalledTimes(1);
      expect(autofillCalls()).toBe(1);
    });

    it("re-arms autofill after a picked passkey is refused", async () => {
      webauthn.browserSupportsWebAuthnAutofill.mockResolvedValue(true);
      beginOk();
      webauthn.startAuthentication
        .mockResolvedValueOnce(assertion)
        .mockReturnValue(new Promise(() => {}));
      finishPasskeySignIn.mockResolvedValue({
        ok: false,
        code: "challenge_expired",
        message: "That passkey didn't work. Try again or use your password.",
      });

      render(<SignInForm />);

      await waitFor(() => expect(autofillCalls()).toBe(2));
      expect(beginPasskeySignIn).toHaveBeenCalledTimes(2);
      expect(screen.getByRole("alert").textContent).toMatch(/passkey didn't work/i);
    });

    it("the button still cancels the autofill request", async () => {
      await mountWithAutofill();
      webauthn.cancelCeremony.mockClear();
      await userEvent.click(passkeyButton()!);
      expect(webauthn.cancelCeremony).toHaveBeenCalled();
      await waitFor(() =>
        expect(webauthn.startAuthentication).toHaveBeenLastCalledWith({
          optionsJSON: { challenge: "abc" },
          useBrowserAutofill: false,
        }),
      );
    });
  });

  it("does not start an autofill request without autofill support", async () => {
    render(<SignInForm />);
    await waitFor(() => expect(webauthn.browserSupportsWebAuthnAutofill).toHaveBeenCalled());
    expect(beginPasskeySignIn).not.toHaveBeenCalled();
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

describe("CLI continuation", () => {
  it("continues only after completed authentication and does not navigate to the dashboard", async () => {
    const connected = vi.fn();
    signInWithPassword.mockResolvedValue({ ok: true, data: { tenantId: "t1", multipleTenants: false, mfaRequired: false, emailOtpRequired: false } });
    render(<SignInForm onAuthenticated={connected} />);
    await fillAndSubmit();
    await waitFor(() => expect(connected).toHaveBeenCalledOnce());
    expect(push).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
  });
});

it.each([undefined, "mfa", "email_otp"] as const)(
  "keeps sign-in controls disabled before hydration (%s)",
  async (initialChallenge) => {
    const { renderToString } = await import("react-dom/server");
    const content = document.createElement("div");
    content.innerHTML = renderToString(
      <SignInForm initialChallenge={initialChallenge} />,
    );
    for (const control of content.querySelectorAll("input, button"))
      expect(control).toHaveAttribute("disabled");
  },
);
