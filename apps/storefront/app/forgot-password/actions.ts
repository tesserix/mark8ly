"use server";

// Shopper password reset under Cognito: email a code, then redeem it with a
// new password. Neither step signs the shopper in; they sign in afterwards.

import {
  requestCustomerPasswordReset,
  resetCustomerPassword,
} from "@/lib/auth/auth-bff-customer";
import { normalizeCustomerEmail } from "@/lib/auth/normalize-customer-email";
import { currentStoreName } from "@/lib/auth/current-store-name";

export type PasswordResetResult = { ok: true } | { ok: false; message: string };

const MESSAGES: Record<string, string> = {
  invalid_code: "That code is incorrect or has expired. Check your email and try again.",
  weak_password:
    "That password doesn't meet our security requirements. Try a longer password with a mix of letters, numbers, and symbols.",
  too_many_attempts: "Too many attempts. Please wait a few minutes and try again.",
};
const DEFAULT_MESSAGE = "Password reset is temporarily unavailable. Please try again shortly.";

function failed(code: string): PasswordResetResult {
  return { ok: false, message: MESSAGES[code] ?? DEFAULT_MESSAGE };
}

export async function requestPasswordReset(input: { email: string }): Promise<PasswordResetResult> {
  const email = normalizeCustomerEmail(input.email);
  if (!email) return { ok: false, message: "Email is required." };
  try {
    const outcome = await requestCustomerPasswordReset(email, await currentStoreName());
    return outcome.kind === "ok" ? { ok: true } : failed(outcome.code);
  } catch (err) {
    console.error("requestPasswordReset failed", err);
    return failed("unavailable");
  }
}

export async function confirmPasswordReset(input: {
  email: string;
  code: string;
  newPassword: string;
}): Promise<PasswordResetResult> {
  const email = normalizeCustomerEmail(input.email);
  const code = input.code.trim();
  if (!email || !code || !input.newPassword) {
    return { ok: false, message: "Enter the code and a new password." };
  }
  try {
    const outcome = await resetCustomerPassword({ email, code, newPassword: input.newPassword });
    return outcome.kind === "ok" ? { ok: true } : failed(outcome.code);
  } catch (err) {
    console.error("confirmPasswordReset failed", err);
    return failed("unavailable");
  }
}
