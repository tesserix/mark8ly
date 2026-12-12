"use client";

import { useState, useTransition } from "react";
import {
  LinkedProvidersPanel,
  type LinkedProvider,
} from "@repo/ui/auth/linked-providers-panel";
import { startGoogleOnlyAction } from "./actions";

interface SecurityClientProps {
  initialProviders: LinkedProvider[];
  loadError: string | null;
  passwordRemovalPending?: boolean;
  canLinkGoogle?: boolean;
  linkError?: string | null;
  linked?: boolean;
  cancelled?: boolean;
}

export function SecurityClient({
  initialProviders,
  loadError,
  passwordRemovalPending = false,
  canLinkGoogle = true,
  linkError = null,
  linked = false,
  cancelled = false,
}: SecurityClientProps) {
  const [error, setError] = useState(loadError ?? linkError);
  const [confirm, setConfirm] = useState(false);
  const [reauthUrl, setReauthUrl] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const googleOnly =
    initialProviders.some((p) => p.providerId === "google.com") &&
    !initialProviders.some((p) => p.providerId === "password");
  function begin() {
    setError(null);
    startTransition(async () => {
      try {
        const result = await startGoogleOnlyAction();
        if (!result.ok) {
          setError(result.message);
          setReauthUrl(
            result.reauthenticationRequired
              ? (result.reauthenticationUrl ?? "/login")
              : null,
          );
          return;
        }
        window.location.assign(result.authUrl);
      } catch {
        setError("Could not open Google. Try again.");
      }
    });
  }
  return (
    <div className="space-y-4">
      <LinkedProvidersPanel
        providers={initialProviders}
        onLinkGoogle={() => setConfirm(true)}
        onUnlink={async () => {
          setError("Contact support to change your sign-in method.");
        }}
        pending={pending || !!loadError}
        canLinkGoogle={canLinkGoogle && !loadError}
        variant="admin"
      />
      {cancelled && (
        <p role="status" className="text-sm text-foreground-secondary">
          Google linking was cancelled. Your sign-in methods are unchanged.
        </p>
      )}
      {linked && googleOnly && !passwordRemovalPending && (
        <p role="status" className="text-sm text-foreground-secondary">
          Google is linked. Your previous password no longer grants access.
        </p>
      )}
      {googleOnly && (
        <p className="text-sm text-foreground-secondary">
          Password sign-in is disabled. Use your linked Google account to sign
          in.
        </p>
      )}
      {passwordRemovalPending && (
        <div role="status" className="space-y-2 text-sm">
          <p>
            Google is linked and password sign-in is disabled. Verify Google
            again to finish removing the old credential.
          </p>
          <button
            type="button"
            disabled={pending}
            className="underline"
            onClick={() => setConfirm(true)}
          >
            Finish switching to Google
          </button>
        </div>
      )}
      {confirm && (
        <div
          role="group"
          aria-label="Switch to Google-only sign-in"
          className="space-y-4 rounded-md border border-border p-5"
        >
          <p className="text-sm text-foreground-secondary">
            Use the Google account with the same email as this account. After
            verification, password sign-in and password reset will be disabled.
            Future sign-ins will use Google; your authenticator verification
            stays enabled.
          </p>
          <div className="flex flex-wrap gap-3">
            <button
              type="button"
              disabled={pending}
              onClick={begin}
              className="rounded-md bg-primary px-4 py-2 text-primary-foreground disabled:opacity-50"
            >
              {pending ? "Opening Google…" : "Continue with Google"}
            </button>
            <button
              type="button"
              disabled={pending}
              onClick={() => {
                setConfirm(false);
                setError(null);
              }}
              className="rounded-md border border-border px-4 py-2"
            >
              Cancel
            </button>
          </div>
        </div>
      )}
      {error && (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}
      {reauthUrl && (
        <a href={reauthUrl} className="text-sm underline">
          Sign in again
        </a>
      )}
    </div>
  );
}
