"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { confirmPasswordReset, requestPasswordReset } from "@/app/forgot-password/actions";

const inputClass =
  "w-full rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/20 bg-[color:var(--storefront-surface)] px-3 py-2.5 text-base text-[color:var(--storefront-text,var(--ink-900))] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]";
const labelClass = "block text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))]";
const buttonClass =
  "w-full rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-6 py-3 text-sm font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]";
const linkClass = "text-[color:var(--storefront-accent,var(--moss-700))] underline underline-offset-4";

/** Forgot password (Cognito): email -> code + new password -> done. */
export function ForgotPasswordForm() {
  const [step, setStep] = useState<"email" | "code" | "done">("email");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  function handleEmail(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    startTransition(async () => {
      const result = await requestPasswordReset({ email });
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setStep("code");
    });
  }

  function handleReset(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    startTransition(async () => {
      const result = await confirmPasswordReset({ email, code, newPassword: password });
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setStep("done");
    });
  }

  const errorLine = error && (
    <p role="alert" className="text-sm text-[color:var(--storefront-danger)]">
      {error}
    </p>
  );

  if (step === "done") {
    return (
      <p className="mt-8 text-sm text-[color:var(--storefront-text,var(--ink-900))]">
        Your password has been reset.{" "}
        <Link href="/sign-in" className={linkClass}>
          Sign in
        </Link>
      </p>
    );
  }

  if (step === "code") {
    return (
      <form onSubmit={handleReset} noValidate className="mt-8 space-y-5">
        <p className="text-sm text-[color:var(--storefront-text,var(--ink-900))]/80">
          If an account exists for <strong>{email.trim()}</strong>, we sent it a code. Enter it
          below with your new password.
        </p>
        <div className="space-y-1.5">
          <label htmlFor="reset-code" className={labelClass}>
            Code
          </label>
          <input
            id="reset-code"
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            placeholder="000000"
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
            className={`${inputClass} font-mono text-lg tracking-[0.4em]`}
          />
        </div>
        <div className="space-y-1.5">
          <label htmlFor="reset-password" className={labelClass}>
            New password
          </label>
          <input
            id="reset-password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className={inputClass}
          />
        </div>
        {errorLine}
        <button type="submit" disabled={pending} className={buttonClass}>
          {pending ? "Resetting..." : "Reset password"}
        </button>
      </form>
    );
  }

  return (
    <form onSubmit={handleEmail} noValidate className="mt-8 space-y-5">
      <div className="space-y-1.5">
        <label htmlFor="forgot-email" className={labelClass}>
          Email address
        </label>
        <input
          id="forgot-email"
          type="email"
          autoComplete="email"
          spellCheck={false}
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className={inputClass}
        />
      </div>
      {errorLine}
      <button type="submit" disabled={pending} className={buttonClass}>
        {pending ? "Sending..." : "Email me a code"}
      </button>
      <p className="text-center text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
        Remembered it?{" "}
        <Link href="/sign-in" className={linkClass}>
          Sign in
        </Link>
      </p>
    </form>
  );
}
