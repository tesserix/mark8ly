"use client";

import { useState } from "react";
import { SignInForm, type SignedInIdentity } from "./SignInForm";
import { approveCLIConnection } from "@/app/cli/login/actions";
import {
  parseCLIBrowserRequest,
  submitCLIResponse,
  type CLIBrowserRequest,
} from "@/lib/auth/cli-browser";
import { sealCLIToken } from "@/lib/auth/cli-browser-crypto";

export function CLIConnect({ request: input }: { request: CLIBrowserRequest }) {
  const request = parseCLIBrowserRequest(input);
  const [identity, setIdentity] = useState<SignedInIdentity | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [storeName, setStoreName] = useState<string | null>(null);

  async function signedIn(value: SignedInIdentity) {
    setError(null);
    setPending(true);
    try {
      const result = await approveCLIConnection(request, value.idToken);
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setStoreName(result.store.name);
      setIdentity(value);
    } catch {
      setError("Could not check store access. Try signing in again.");
    } finally {
      setPending(false);
    }
  }

  async function connect() {
    if (!identity || pending) return;
    setPending(true);
    setError(null);
    try {
      const result = await approveCLIConnection(request, identity.idToken);
      if (!result.ok) {
        setIdentity(null);
        setError(result.message);
        return;
      }
      const payload = await sealCLIToken(request, identity.idToken);
      setIdentity(null);
      submitCLIResponse(request, { payload: JSON.stringify(payload) });
    } catch {
      setError(
        "Could not connect to the local CLI. Start login again from your terminal.",
      );
    } finally {
      setPending(false);
    }
  }

  function cancel() {
    setIdentity(null);
    submitCLIResponse(request, { error: "access_denied" });
  }

  return (
    <main id="main" className="mx-auto max-w-md px-6 py-12">
      <h1 className="mb-3 text-2xl font-semibold">Connect Mark8ly CLI</h1>
      <p className="mb-4 break-all text-sm text-foreground-secondary">
        {request.admin}
      </p>
      <p className="mb-6 text-sm">
        Sign in here, then approve the connection you started in your terminal.
        Your token is returned automatically to that local CLI. Only continue if
        you started this request.
      </p>
      {error && (
        <p role="alert" className="mb-4 text-sm text-danger">
          {error}
        </p>
      )}
      {!identity ? (
        <SignInForm onAuthenticated={signedIn} />
      ) : (
        <>
          <p className="mb-4">
            Connect the CLI to <strong>{storeName}</strong> using your signed-in
            account?
          </p>
          <p className="mb-4 text-sm">
            The CLI receives a short-lived account token with your existing
            permissions. Current CLI commands read store data; this is not a
            separate permission grant.
          </p>
          <button
            type="button"
            onClick={connect}
            disabled={pending}
            className="mb-4 w-full rounded-md bg-primary px-4 py-3 text-primary-foreground disabled:opacity-50"
          >
            {pending ? "Connecting…" : "Connect CLI"}
          </button>
        </>
      )}
      {pending && !identity && <p role="status">Checking store access…</p>}
      <button
        type="button"
        onClick={cancel}
        disabled={pending}
        className="mt-4 w-full rounded-md border border-border px-4 py-3 disabled:opacity-50"
      >
        Cancel connection
      </button>
    </main>
  );
}
