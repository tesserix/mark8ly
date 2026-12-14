"use client";

// Reset password form — client component wired to the server action
// that proxies to platform-api. /forgot-password sends users here with
// their email prefilled; they type the code Cognito emailed them and the
// new password.

import { useEffect, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Input } from "@tesserix/web";
import { Field } from "@repo/ui/field";

import { confirmPasswordResetAction } from "@/app/reset-password/actions";
import {
  PASSWORD_REQUIREMENTS_TEXT,
  validateNewPassword,
} from "@/lib/auth/password-policy";
import { adminBaseDomain, resetSuccessSignInHref, signInHref } from "@/lib/auth/sign-in-href";

// The real policy (12 + upper/lower/number/symbol) is layered on below
// via superRefine. #695: this form previously claimed 8 and then
// repeated that number when the provider rejected an 8-character
// password, leaving the user no way forward.

const schema = z
  .object({
    password: z
      .string()
      // No min(8) here: it fired BEFORE the superRefine below and
      // reported "At least 8 characters" under a field whose helper text
      // says twelve — the same self-contradiction #695 fixed in the error
      // path but left in the resolver. min(1) keeps the empty-field
      // message; every other case is the policy's one complete sentence.
      .min(1, "Password is required")
      .max(128, "Password is too long"),
    confirm: z.string().min(1, "Please confirm your password"),
    // The address the code was sent to and the code itself.
    email: z.string(),
    code: z.string(),
  })
  .superRefine((v, ctx) => {
    if (!z.string().email().safeParse(v.email.trim()).success) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: "Enter a valid email address", path: ["email"] });
    }
    if (!v.code.trim()) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: "Enter the code we emailed you", path: ["code"] });
    }
    const err = validateNewPassword(v.password);
    if (err) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: err, path: ["password"] });
    }
  })
  .refine((v) => v.password === v.confirm, {
    message: "Passwords don't match",
    path: ["confirm"],
  });

type FormValues = z.infer<typeof schema>;

interface ResetPasswordFormProps {
  /** Prefills the code-entry form. */
  email?: string;
}

export function ResetPasswordForm({ email = "" }: ResetPasswordFormProps) {
  const router = useRouter();
  // Canonical /login 404s without a valid returnUrl, so only link when
  // the page carries one we can hand straight back. See signInHref.
  const returnUrl = useSearchParams().get("returnUrl");
  const backHref = signInHref(returnUrl);
  // Read after mount so the server render and hydration agree.
  const [host, setHost] = useState("");
  useEffect(() => setHost(window.location.hostname), []);
  const adminDomain = adminBaseDomain(host);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [passkeysRemoved, setPasskeysRemoved] = useState(0);
  // Success screen on the canonical host with no returnUrl: the user types
  // their store address (a pasted full URL works too) to get a sign-in link.
  const [storeAddress, setStoreAddress] = useState("");
  const typedSlug = storeAddress.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/-admin\..*$/, "");
  const typedHref = typedSlug ? signInHref(`https://${typedSlug}-admin.${adminDomain}/dashboard`) : null;
  const [pending, startTransition] = useTransition();

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    mode: "onTouched",
    defaultValues: { password: "", confirm: "", email, code: "" },
  });

  function onValid(values: FormValues) {
    setSubmitError(null);
    startTransition(async () => {
      const result = await confirmPasswordResetAction(values.code, values.password, values.email);
      if (result.ok) {
        setPasskeysRemoved(result.passkeysRemoved);
        setDone(true);
        // Only bounce when we have a sign-in target middleware accepts.
        // Bare /login 404s on the canonical host, so without a valid
        // returnUrl we leave the success screen up (it explains where to
        // sign in) rather than redirecting the user into a dead page.
        if (backHref) {
          setTimeout(() => router.push(backHref), 1500);
        }
        return;
      }
      // A policy rejection belongs on the password field, where the fix
      // is, not in the generic form-level alert — same handling as
      // AcceptInviteForm. platform-api answers `password_policy` with the
      // specific broken rule (#682); `weak_password` is this action's own
      // pre-check. Client validation and the server can drift, and the
      // server is authoritative, so render whatever rule it names.
      if (result.code === "password_policy" || result.code === "weak_password") {
        setError("password", { type: "server", message: result.message });
        return;
      }
      // platform-api's expired-code copy talks about a link; Cognito sent a code.
      if (result.code === "invalid_oob_code") {
        setError("code", {
          type: "server",
          message: "That code is wrong or has expired. Request a new one from the forgot-password page.",
        });
        return;
      }
      setSubmitError(result.message);
    });
  }

  if (done) {
    const doneHref = resetSuccessSignInHref(returnUrl, host);
    return (
      <div className="w-full space-y-6">
        <div className="space-y-3">
          <p className="eyebrow">All set</p>
          <h1 className="font-serif text-4xl font-medium leading-[1.1] tracking-tight text-foreground">
            Password updated.
          </h1>
          <p className="max-w-md text-[15px] leading-relaxed text-foreground-secondary">
            You can now sign in with your new password.
          </p>
          {passkeysRemoved > 0 && (
            <p className="max-w-md text-[15px] leading-relaxed text-foreground-secondary">
              For your safety, the passkeys on your account were removed. You can add a new one after you sign in.
            </p>
          )}
        </div>
        {doneHref ? (
          <Link href={doneHref} className="inline-flex h-10 items-center rounded-md bg-[color:var(--ink-900)] px-5 text-sm font-medium text-white transition-colors hover:bg-[color:var(--ink-800)]">
            Sign in
          </Link>
        ) : (
          <div className="max-w-md space-y-4">
            <Field
              id="store-address"
              label="Your store's admin address"
              hint={<>The one ending in <span className="whitespace-nowrap">-admin.{adminDomain}</span>.</>}
            >
              <Input
                id="store-address"
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder={`your-store-admin.${adminDomain}`}
                value={storeAddress}
                onChange={(e) => setStoreAddress(e.target.value)}
              />
            </Field>
            {typedHref && (
              <Link href={typedHref} className="inline-flex h-10 items-center rounded-md bg-[color:var(--ink-900)] px-5 text-sm font-medium text-white transition-colors hover:bg-[color:var(--ink-800)]">
                Sign in
              </Link>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="w-full space-y-8">
      <div className="space-y-3">
        <p className="eyebrow">Reset password</p>
        <h1 className="font-serif text-4xl font-medium leading-[1.1] tracking-tight text-foreground">
          Choose a new password.
        </h1>
        <p className="max-w-md text-[15px] leading-relaxed text-foreground-secondary">
          Enter the code we emailed you, then choose a new password.{" "}
          {PASSWORD_REQUIREMENTS_TEXT}
        </p>
      </div>

      <form
        onSubmit={handleSubmit(onValid)}
        noValidate
        className="space-y-5"
      >
        <Field id="email" label="Email address" error={errors.email?.message}>
          <Input
            id="email"
            type="email"
            autoComplete="email"
            disabled={pending}
            aria-invalid={errors.email ? true : undefined}
            {...register("email")}
          />
        </Field>

        <Field id="code" label="Reset code" error={errors.code?.message}>
          <Input
            id="code"
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            disabled={pending}
            aria-invalid={errors.code ? true : undefined}
            {...register("code")}
          />
        </Field>

        <Field
          id="password"
          label="New password"
          error={errors.password?.message}
        >
          <Input
            id="password"
            type="password"
            autoComplete="new-password"
            disabled={pending}
            aria-invalid={errors.password ? true : undefined}
            {...register("password")}
          />
        </Field>

        <Field
          id="confirm"
          label="Confirm new password"
          error={errors.confirm?.message}
        >
          <Input
            id="confirm"
            type="password"
            autoComplete="new-password"
            disabled={pending}
            aria-invalid={errors.confirm ? true : undefined}
            {...register("confirm")}
          />
        </Field>

        {submitError && (
          <p role="alert" aria-live="polite" className="text-sm text-danger">
            {submitError}
          </p>
        )}

        <button
          type="submit"
          disabled={pending}
          className="inline-flex h-12 w-full items-center justify-center rounded-md bg-primary px-6 text-base font-medium text-primary-foreground hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-ink-600"
        >
          {pending ? "Saving…" : "Save new password"}
        </button>

        <div className="flex justify-center">
          {backHref ? (
            <Link href={backHref} className="text-xs text-foreground-secondary underline underline-offset-4 decoration-border-subtle transition-colors hover:text-foreground hover:decoration-foreground-tertiary">
              Back to sign in
            </Link>
          ) : (
            <p className="max-w-md text-xs leading-relaxed text-foreground-secondary">Sign in from your store&rsquo;s own admin address &mdash; the one ending in <span className="whitespace-nowrap">-admin.{adminDomain}</span>.</p>
          )}
        </div>
      </form>
    </div>
  );
}
