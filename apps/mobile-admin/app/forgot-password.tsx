import { useState } from "react";
import { Pressable, TextInput, View } from "react-native";
import { router, useLocalSearchParams } from "expo-router";
import { createPasswordReset, meetsPasswordRule, PASSWORD_RULE } from "@repo/mobile-shared/auth/password-reset";
import { ZitadelAuthError } from "@repo/mobile-shared/auth/zitadel-client";
import { useEnvironment } from "@repo/mobile-shared/config/env";
import { theme } from "@/lib/theme";
import { AuthScreen } from "@/components/ui/AuthScreen";
import { Text } from "@/components/ui/Text";

const INPUT =
  "min-h-touch rounded border border-border bg-paper-elevated px-4 font-sans text-body text-ink";

/** Copy for the server's codes. Never the raw message: it may change under us. */
function messageFor(e: unknown): string {
  if (!(e instanceof ZitadelAuthError)) return "Something went wrong. Please try again.";
  switch (e.code) {
    case "invalid_code":
      return "That code isn't right, or it has expired. Request a new one.";
    case "weak_password":
      return PASSWORD_RULE;
    case "rate_limited":
      return "Too many attempts. Try again in a few minutes.";
    case "network":
      return "No connection. Check your network and try again.";
    default:
      return "Password reset is temporarily unavailable. Try again shortly.";
  }
}

/**
 * Forgot password, in two steps on one screen: ask for a code, then set a
 * new password with it. Reached from the sign-in form's link, and from a
 * sign-in the server refused with reset_required (prefilled email).
 */
export default function ForgotPasswordScreen() {
  const env = useEnvironment();
  const params = useLocalSearchParams<{ email?: string; reason?: string }>();
  const [email, setEmail] = useState(params.email ?? "");
  const [step, setStep] = useState<"request" | "reset" | "done">("request");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const api = createPasswordReset(env.apiBaseUrl);

  async function requestCode() {
    if (busy) return;
    if (!email.trim()) {
      setError("Enter the email you sign in with.");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await api.requestCode(email);
      setStep("reset");
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  async function reset() {
    if (busy) return;
    if (!code.trim()) {
      setError("Enter the code from the email.");
      return;
    }
    if (!meetsPasswordRule(password)) {
      setError(PASSWORD_RULE);
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await api.reset(email, code, password);
      setStep("done");
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthScreen>
      <Text preset="eyebrow" className="text-moss">
        Merchant admin
      </Text>
      <Text preset="display" className="mt-2">
        {step === "done" ? "Password changed" : "Reset password"}
      </Text>
      <Text preset="body" className="mt-2 text-ink-muted">
        {step === "request"
          ? params.reason === "reset_required"
            ? "Your account needs a new password before you can sign in. We'll email you a code."
            : "We'll email you a code to set a new password."
          : step === "reset"
            ? `If ${email.trim()} has an account, a code is on its way. Enter it with your new password.`
            : "Sign in with your new password."}
      </Text>

      {step === "request" ? (
        <View className="mt-8 gap-3">
          <TextInput
            accessibilityLabel="Email"
            className={INPUT}
            placeholder="Email"
            placeholderTextColor={theme.colors.textTertiary}
            autoCapitalize="none"
            keyboardType="email-address"
            textContentType="emailAddress"
            autoComplete="email"
            value={email}
            onChangeText={setEmail}
          />
        </View>
      ) : null}

      {step === "reset" ? (
        <View className="mt-8 gap-3">
          <TextInput
            accessibilityLabel="Code from the email"
            className={INPUT}
            placeholder="Code"
            placeholderTextColor={theme.colors.textTertiary}
            keyboardType="number-pad"
            textContentType="oneTimeCode"
            autoComplete="one-time-code"
            value={code}
            onChangeText={setCode}
          />
          <TextInput
            accessibilityLabel="New password"
            className={INPUT}
            placeholder="New password"
            placeholderTextColor={theme.colors.textTertiary}
            secureTextEntry
            textContentType="newPassword"
            autoComplete="new-password"
            value={password}
            onChangeText={setPassword}
          />
          <Text preset="caption" className="text-ink-muted">
            {PASSWORD_RULE}
          </Text>
        </View>
      ) : null}

      {error ? (
        <Text preset="caption" className="mt-3 text-danger" accessibilityRole="alert" accessibilityLiveRegion="polite">
          {error}
        </Text>
      ) : null}

      <Pressable
        accessibilityRole="button"
        accessibilityLabel={step === "request" ? "Email me a code" : step === "reset" ? "Set new password" : "Back to sign in"}
        disabled={busy}
        onPress={step === "request" ? requestCode : step === "reset" ? reset : () => router.replace("/login")}
        className="mt-6 min-h-touch items-center justify-center rounded bg-ink active:opacity-90"
      >
        <Text preset="bodyEmphasis" className="text-paper">
          {busy ? "Please wait…" : step === "request" ? "Email me a code" : step === "reset" ? "Set new password" : "Back to sign in"}
        </Text>
      </Pressable>

      {step !== "done" ? (
        <Pressable
          accessibilityRole="link"
          accessibilityLabel={step === "reset" ? "Send a new code" : "Back to sign in"}
          onPress={step === "reset" ? requestCode : () => router.back()}
          className="mt-4 min-h-touch items-center justify-center"
        >
          <Text preset="caption" className="underline">
            {step === "reset" ? "Send a new code" : "Back to sign in"}
          </Text>
        </Pressable>
      ) : null}
    </AuthScreen>
  );
}
