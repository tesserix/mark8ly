"use client";

// Returning-user sign-in for the admin app. Three paths:
//
//   1. Email + password — the signInWithPassword server action
//      (marketplace-api /auth/login, Cognito).
//   2. Continue with Google (when NEXT_PUBLIC_GOOGLE_SIGNIN=true) — a
//      full-page navigation to Google, returning at /auth/google/callback.
//   3. A passkey — the button or browser autofill, through the
//      begin/finishPasskeySignIn server actions.
//
// All paths land at /dashboard on success (or /pick-tenant when the user
// belongs to multiple stores).

import { useEffect, useEffectEvent, useRef, useState, useTransition } from "react";
import {
  browserSupportsWebAuthn,
  browserSupportsWebAuthnAutofill,
  startAuthentication,
  WebAuthnAbortService,
} from "@simplewebauthn/browser";
import { useHydrated } from "@/lib/use-hydrated";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Input } from "@tesserix/web";
import { Field } from "@repo/ui/field";
import { GoogleMark } from "@repo/ui/google-mark";

import { cognitoGoogleSignIn } from "@/lib/config";
import {
  signInWithPassword,
  confirmMFALogin,
  confirmEmailOTPLogin,
  resendEmailOTPCode,
  beginPasskeySignIn,
  finishPasskeySignIn,
} from "@/app/login/actions";
import { startCognitoGoogleSignIn } from "@/app/auth/idp/actions";
import { messageForCognitoGoogleError } from "@/lib/auth/google-sign-in-admin";
import { prepareCrossDomainNavigation } from "@/lib/auth/cross-domain-handoff";
import { classifyAdminHost } from "@/lib/auth/host-policy";
import { markPasskeyDone } from "@/lib/auth/passkey-offer";

const MARKETING_URL =
  process.env.NEXT_PUBLIC_MARKETING_URL ?? "http://localhost:4201";

const PASSKEY_FAILED = "That passkey didn't work. Try again or use your password.";
// Browsers report "closed" and "no passkey for this site" the same way, so say both.
const PASSKEY_NONE = "No passkey was used. If you haven't added one on this device or browser, sign in with your password.";

// Under the server's 5-minute challenge TTL, with room for the pick and finish.
const AUTOFILL_REFRESH_MS = 4 * 60 * 1000;

// Another ceremony replaced this one.
function passkeyAborted(err: unknown): boolean {
  return err instanceof Error && err.name === "AbortError";
}

// The user dismissed the prompt, or the browser had no passkey for this site.
function passkeyNotAllowed(err: unknown): boolean {
  return err instanceof Error && err.name === "NotAllowedError";
}

const schema = z.object({
  email: z
    .string()
    .min(1, "Email is required")
    .email("Enter a valid email address"),
  password: z.string().min(1, "Please enter your password"),
});

type FormValues = z.infer<typeof schema>;

interface SignInFormProps {
  onAuthenticated?: () => void | Promise<void>;
  /**
   * Where to redirect after a successful sign-in. Set by middleware on
   * per-tenant subdomains that bounce users here for authentication.
   * Must be pre-sanitized by the server (the /login page) — SignInForm
   * trusts this value and does a full-page navigation to it.
   */
  returnUrl?: string;
  /**
   * An outcome code from a rejected or interrupted Google sign-in — set by
   * app/login/page.tsx from `?error=` when app/auth/google/callback/route.ts
   * redirects back here. Mapped to copy via messageForCognitoGoogleError
   * rather than rendered directly, so an unknown code never echoes.
   */
  googleErrorCode?: string;
  /**
   * Set only when app/auth/google/callback/route.ts redirected here because
   * a Google sign-in hit a step-up. The form then OPENS on the code step
   * instead of the password fields: the pending cookie rode in on that
   * redirect, and confirmEmailOTPLogin / confirmMFALogin resume from that
   * cookie plus the typed code alone — nothing secret travels in the URL.
   */
  initialChallenge?: "email_otp" | "mfa";
  /**
   * Whether the account resolved to more than one store, carried across
   * the same redirect so the post-code landing is /pick-tenant rather
   * than /dashboard — the job `mfaMultipleTenants` does on the password
   * path, where it is remembered in state instead.
   */
  initialMultipleTenants?: boolean;
}

export function SignInForm({
  returnUrl,
  onAuthenticated,
  googleErrorCode,
  initialChallenge,
  initialMultipleTenants,
}: SignInFormProps = {}) {
  const router = useRouter();
  const hydrated = useHydrated();

  // Full-page navigation when returnUrl crosses origins (the common
  // case: signing in at admin.mark8ly.com → bouncing to
  // demo-store-admin.mark8ly.com). router.push only handles same-origin
  // client-side navigation, so we use window.location.assign for the
  // cross-subdomain case.
  //
  // If the returnUrl points at a custom admin domain
  // (admin.<merchant-tld>), the session cookie can't ride across TLDs;
  // we mint a short-lived handoff code and bounce through the handoff
  // route on the target host instead.
  async function goToDestination(defaultPath: string) {
    if (onAuthenticated) { await onAuthenticated(); return; }
    if (returnUrl) {
      const handoff = await prepareCrossDomainNavigation({ returnUrl });
      const dest = handoff.kind === "handoff" ? handoff.url : returnUrl;
      if (typeof window !== "undefined") {
        window.location.assign(dest);
      }
      return;
    }
    router.push(defaultPath);
  }

  const [submitError, setSubmitError] = useState<string | null>(
    googleErrorCode ? messageForCognitoGoogleError(googleErrorCode) : null,
  );
  const [pending, startTransition] = useTransition();
  const [googlePending, setGooglePending] = useState(false);

  // MFA challenge state — when the signIn server action reports
  // mfaRequired, we switch the form to a 6-digit challenge instead
  // of redirecting. `mfaMultipleTenants` is remembered from the
  // first step so the post-challenge redirect still respects
  // pick-tenant vs dashboard.
  // Which challenge the server asked for. "mfa" is an authenticator
  // app; "email_otp" is the new-device code auth-bff emails. Both leave
  // only a PENDING cookie, so neither may skip to goToDestination.
  //
  // `initialChallenge` seeds all three from a redirect arrival (the Google
  // email-OTP path) instead of from a server-action result, so the code
  // screen renders on first paint with no flash of the password form.
  const [challenge, setChallenge] = useState<"mfa" | "email_otp" | null>(
    initialChallenge ?? null,
  );
  const [resendNotice, setResendNotice] = useState<string | null>(null);
  const [mfaStep, setMfaStep] = useState(initialChallenge !== undefined);
  const [mfaCode, setMfaCode] = useState("");
  const [mfaPending, setMfaPending] = useState(false);
  const [mfaMultipleTenants, setMfaMultipleTenants] = useState(
    initialMultipleTenants ?? false,
  );

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    mode: "onTouched",
    reValidateMode: "onChange",
    defaultValues: { email: "", password: "" },
  });

  const disabled = !hydrated || pending || googlePending;

  // Back from Google restores this page frozen mid-redirect; without this the form stays disabled.
  useEffect(() => {
    const onShow = (e: PageTransitionEvent) => {
      if (e.persisted) setGooglePending(false);
    };
    window.addEventListener("pageshow", onShow);
    return () => window.removeEventListener("pageshow", onShow);
  }, []);

  // Passkeys are not offered on a custom admin domain (the relying party is
  // mark8ly's), nor once begin answered 404 (passkeys off on this stage).
  const [passkeysOff, setPasskeysOff] = useState(false);
  const passkeyOffered =
    hydrated &&
    !passkeysOff &&
    browserSupportsWebAuthn() &&
    classifyAdminHost(window.location.host).kind !== "custom_admin";

  // The live autofill request, or null when none is open. `at` is when its
  // challenge was requested; each run owns its object, so a replaced run
  // settling late cannot clear its successor.
  const autofillRun = useRef<{ at: number } | null>(null);

  // `autofill` is the conditional request: it stays silent unless the user
  // picked a passkey from the autofill list.
  async function signInWithPasskey(autofill: boolean) {
    const run = { at: Date.now() };
    if (autofill) {
      autofillRun.current = run;
    } else {
      // One WebAuthn request at a time: the button replaces the autofill one.
      WebAuthnAbortService.cancelCeremony();
      setSubmitError(null);
    }
    const settle = () => {
      if (autofillRun.current === run) autofillRun.current = null;
    };
    const begin = await beginPasskeySignIn();
    if (!begin.ok) {
      settle();
      if (begin.code === "not_found") setPasskeysOff(true);
      else if (!autofill) setSubmitError(begin.message);
      return;
    }
    let credential;
    try {
      credential = await startAuthentication({
        optionsJSON: begin.data.options,
        useBrowserAutofill: autofill,
      });
    } catch (err) {
      settle();
      // No immediate re-arm here: a setup error would loop. The next focus of the email field re-arms.
      if (passkeyAborted(err)) return;
      // The autofill request ends quietly; only a tapped button explains itself.
      if (passkeyNotAllowed(err)) {
        if (!autofill) setSubmitError(PASSKEY_NONE);
        return;
      }
      setSubmitError(PASSKEY_FAILED);
      return;
    }
    settle();
    startTransition(async () => {
      const r = await finishPasskeySignIn({ challengeId: begin.data.challengeId, credential });
      if (r.ok) markPasskeyDone();
      await afterSignIn(r);
      // The user picked a passkey and it was refused: offer the list again.
      if (!r.ok && autofill) void armAutofill();
    });
  }

  async function armAutofill() {
    if (await browserSupportsWebAuthnAutofill().catch(() => false)) {
      await signInWithPasskey(true);
    }
  }

  // Refresh on focus, never on a timer (that could abort a list the user has
  // open): the challenge dies after 5 minutes on the server.
  function onEmailFocus() {
    const run = autofillRun.current;
    if (passkeyOffered && !pending && (!run || Date.now() - run.at > AUTOFILL_REFRESH_MS)) {
      void armAutofill();
    }
  }

  const startAutofill = useEffectEvent(() => armAutofill());

  useEffect(() => {
    if (!passkeyOffered) return;
    void startAutofill();
    // Unmount (or the offer going away) ends any WebAuthn request still open.
    return () => WebAuthnAbortService.cancelCeremony();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- startAutofill is a useEffectEvent, which the shared config's eslint-plugin-react-hooks 5.2 does not recognise
  }, [passkeyOffered]);

  async function afterSignIn(
    r: Awaited<ReturnType<typeof signInWithPassword>>,
  ) {
    if (!r.ok) {
      if (r.code === "tenant_not_found") {
        setSubmitError(
          "We couldn't find a store for this account. Did you finish onboarding?",
        );
      } else {
        setSubmitError(r.message);
      }
      return;
    }
    const { data } = r;
    if (data.mfaRequired || data.emailOtpRequired) {
      setMfaMultipleTenants(data.multipleTenants);
      setChallenge(data.mfaRequired ? "mfa" : "email_otp");
      setMfaStep(true);
      return;
    }
    await goToDestination(data.multipleTenants ? "/pick-tenant" : "/dashboard");
  }

  function onValid(values: FormValues) {
    WebAuthnAbortService.cancelCeremony();
    setSubmitError(null);
    const trimmedEmail = values.email.trim().toLowerCase();

    startTransition(async () => {
      const r = await signInWithPassword({ email: trimmedEmail, password: values.password });
      await afterSignIn(r);
    });
  }

  /**
   * There is no popup/credential exchange: this asks marketplace-api (via
   * startCognitoGoogleSignIn) for a Google authUrl and does a full-page
   * navigation there. The browser leaves this page entirely and comes
   * back at app/auth/google/callback/route.ts, which mints the session and
   * redirects onward — there is nothing further for this function to do
   * on success.
   */
  async function handleGoogle() {
    setSubmitError(null);
    setGooglePending(true);
    try {
      const result = await startCognitoGoogleSignIn(returnUrl);
      if (!result.ok) {
        setSubmitError(result.message);
        setGooglePending(false);
        return;
      }
      if (typeof window !== "undefined") {
        window.location.assign(result.authUrl);
      }
      // Leave googlePending true — the page is navigating away.
    } catch {
      setSubmitError("Google sign-in failed. Please try again.");
      setGooglePending(false);
    }
  }

  async function handleMFA(e: React.FormEvent) {
    e.preventDefault();
    setSubmitError(null);
    setMfaPending(true);
    try {
      const r =
        challenge === "email_otp"
          ? await confirmEmailOTPLogin(mfaCode)
          : await confirmMFALogin(mfaCode);
      if (!r.ok) {
        setSubmitError(r.message);
        return;
      }
      await goToDestination(mfaMultipleTenants ? "/pick-tenant" : "/dashboard");
    } finally {
      setMfaPending(false);
    }
  }

  function cancelMFA() {
    setMfaStep(false);
    setChallenge(null);
    setMfaCode("");
    setSubmitError(null);
    setResendNotice(null);
  }

  async function handleResend() {
    setSubmitError(null);
    setResendNotice(null);
    setMfaPending(true);
    try {
      const r = await resendEmailOTPCode();
      setResendNotice(
        r.ok ? "We've sent a new code. It expires in 5 minutes." : r.message,
      );
    } finally {
      setMfaPending(false);
    }
  }

  if (mfaStep) {
    return (
      <div className="w-full max-w-md">
        <div className="space-y-2">
          <p className="eyebrow">mark8ly admin</p>
          <h1 className="font-serif text-4xl font-medium tracking-tight text-foreground">
            {challenge === "email_otp" ? "Check your email" : "Two-factor check"}
          </h1>
          <p className="text-base leading-7 text-foreground-secondary">
            {challenge === "email_otp"
              ? "We emailed you a 6-digit code because this is a new device. It expires in 5 minutes."
              : "Enter the 6-digit code from your authenticator app to finish signing in."}
          </p>
        </div>

        <form method="POST" onSubmit={handleMFA} className="mt-8 space-y-5">
          <Field
            id="mfa-code"
            label={challenge === "email_otp" ? "Sign-in code" : "Verification code"}
          >
            <Input
              id="mfa-code"
              type="text"
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              placeholder="000000"
              value={mfaCode}
              onChange={(e) => setMfaCode(e.target.value.replace(/\D/g, ""))}
              disabled={!hydrated || mfaPending}
              autoFocus
              className="font-mono text-lg tracking-[0.4em]"
            />
          </Field>

          {resendNotice && (
            <p aria-live="polite" className="text-sm text-foreground-secondary">
              {resendNotice}
            </p>
          )}

          {submitError && (
            <p role="alert" aria-live="polite" className="text-sm text-danger">
              {submitError}
            </p>
          )}

          <button
            type="submit"
            disabled={!hydrated || mfaPending || mfaCode.length !== 6}
            className="inline-flex h-12 w-full items-center justify-center rounded-md bg-primary px-6 text-base font-medium text-primary-foreground hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-ink-600"
          >
            {mfaPending ? "Verifying…" : "Verify and continue"}
          </button>

          {challenge === "email_otp" && (
            <button
              type="button"
              onClick={handleResend}
              disabled={!hydrated || mfaPending}
              className="inline-flex h-11 w-full items-center justify-center text-sm text-foreground-secondary underline underline-offset-4 decoration-border-subtle hover:text-foreground disabled:cursor-not-allowed disabled:opacity-60"
            >
              Send a new code
            </button>
          )}

          <button
            type="button"
            onClick={cancelMFA}
            disabled={!hydrated || mfaPending}
            className="inline-flex h-11 w-full items-center justify-center text-sm text-foreground-secondary underline underline-offset-4 decoration-border-subtle hover:text-foreground"
          >
            Use a different account
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="w-full max-w-md">
      <div className="space-y-2">
        <p className="eyebrow">mark8ly admin</p>
        <h1 className="font-serif text-4xl font-medium tracking-tight text-foreground">
          Welcome back
        </h1>
        <p className="text-base leading-7 text-foreground-secondary">
          Sign in to your store dashboard.
        </p>
      </div>

      <form method="POST" onSubmit={handleSubmit(onValid)} noValidate className="mt-8 space-y-5">
        {passkeyOffered && (
          <button
            type="button"
            onClick={() => void signInWithPasskey(false)}
            disabled={disabled}
            className="inline-flex h-11 w-full items-center justify-center rounded-md border border-border bg-background-elevated px-6 text-sm font-medium text-foreground hover:border-border-strong disabled:cursor-not-allowed disabled:opacity-50"
          >
            Sign in with a passkey
          </button>
        )}

        <Field id="email" label="Email address" error={errors.email?.message}>
          <Input
            id="email"
            type="email"
            placeholder="founder@yourbusiness.com"
            autoComplete={passkeyOffered ? "username webauthn" : "email"}
            onFocus={onEmailFocus}
            spellCheck={false}
            disabled={disabled}
            aria-invalid={errors.email ? true : undefined}
            aria-describedby={errors.email ? "email-error" : undefined}
            {...register("email")}
          />
        </Field>

        <Field id="password" label="Password" error={errors.password?.message}>
          <Input
            id="password"
            type="password"
            autoComplete="current-password"
            disabled={disabled}
            aria-invalid={errors.password ? true : undefined}
            aria-describedby={errors.password ? "password-error" : undefined}
            {...register("password")}
          />
        </Field>

        <div className="-mt-2 flex justify-end">
          <Link
            href={returnUrl ? `/forgot-password?returnUrl=${encodeURIComponent(returnUrl)}` : "/forgot-password"}
            className="text-xs text-foreground-secondary underline underline-offset-4 decoration-border-subtle transition-colors hover:text-foreground hover:decoration-foreground-tertiary"
          >
            Forgot password?
          </Link>
        </div>

        {submitError && (
          <p role="alert" aria-live="polite" className="text-sm text-danger">
            {submitError}
          </p>
        )}

        <button
          type="submit"
          disabled={disabled}
          className="inline-flex h-12 w-full items-center justify-center rounded-md bg-primary px-6 text-base font-medium text-primary-foreground hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-ink-600"
        >
          {pending ? "Signing in…" : "Sign in"}
        </button>

        {/* Google only when NEXT_PUBLIC_GOOGLE_SIGNIN=true (marketplace-api's own flow). */}
        {cognitoGoogleSignIn && (
          <>
            <div className="relative py-1">
              <div className="absolute inset-0 flex items-center" aria-hidden="true">
                <div className="w-full border-t border-border-subtle" />
              </div>
              <div className="relative flex justify-center">
                <span className="bg-background px-3 text-xs uppercase tracking-wider text-foreground-tertiary">
                  or
                </span>
              </div>
            </div>

            <button
              type="button"
              onClick={handleGoogle}
              disabled={disabled}
              className="inline-flex h-11 w-full items-center justify-center gap-3 rounded-md border border-border bg-background-elevated px-6 text-sm font-medium text-foreground hover:border-border-strong disabled:cursor-not-allowed disabled:opacity-50"
            >
              <GoogleMark />
              {googlePending ? "Opening Google…" : "Continue with Google"}
            </button>
          </>
        )}

        <p className="text-center text-xs text-foreground-tertiary">
          Don&apos;t have a store yet?{" "}
          <a
            href={MARKETING_URL}
            className="text-foreground underline decoration-moss-700 decoration-2 underline-offset-4 hover:text-moss-700"
          >
            Start a new one
          </a>
          .
        </p>
      </form>

    </div>
  );
}
