"use client";
import { useState } from "react";
import { SignInForm } from "./SignInForm";
import {
  approveCLIConnection,
  prepareCLIConnection,
} from "@/app/cli/login/actions";
import {
  parseCLIBrowserRequest,
  submitCLIResponse,
  type CLIBrowserRequest,
} from "@/lib/auth/cli-browser";
import { sealCLIToken } from "@/lib/auth/cli-browser-crypto";
import type { CLIStore } from "@/lib/auth/cli-session";

import { useHydrated } from "@/lib/use-hydrated";

export function CLIConnect({
  request: input,
  initialStore,
  initialError = null,
}: {
  request: CLIBrowserRequest;
  initialStore: CLIStore | null;
  initialError?: string | null;
}) {
  const request = parseCLIBrowserRequest(input);
  const hydrated = useHydrated();
  const [storeOverride, setStore] = useState<CLIStore | null>();
  const store = storeOverride === undefined ? initialStore : storeOverride;
  const [manage, setManage] = useState(false);
  const [configure, setConfigure] = useState(false);
  const [pending, setPending] = useState(false);
  const [errorOverride, setError] = useState<string | null>();
  const error = errorOverride === undefined ? initialError : errorOverride;
  // Google navigates away; its existing callback returns to this exact connection.
  const returnUrl = `${process.env.NEXT_PUBLIC_ADMIN_URL ?? "https://admin.mark8ly.com"}/cli/login?${new URLSearchParams({ ...request })}`;
  async function signedIn() {
    setPending(true);
    setError(null);
    try {
      const result = await prepareCLIConnection(request);
      if (result.ok) setStore(result.store);
      else setError(result.message);
    } catch {
      setError("Could not check store access. Try signing in again.");
    } finally {
      setPending(false);
    }
  }
  async function connect() {
    if (!store || pending) return;
    setPending(true);
    setError(null);
    try {
      const result = await approveCLIConnection(request, configure, manage);
      if (!result.ok) {
        setStore(null);
        setError(result.message);
        return;
      }
      const payload = await sealCLIToken(request, result.token);
      submitCLIResponse(request, { payload: JSON.stringify(payload) });
    } catch {
      setError(
        "Could not connect to the local CLI. Start login again from your terminal.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <main id="main" className="mx-auto max-w-md px-6 py-12">
      <h1 className="mb-3 text-2xl font-semibold">Connect Mark8ly CLI</h1>
      <p className="mb-4 break-all text-sm">{request.admin}</p>
      <p className="mb-6 text-sm">
        Only continue if you started this connection in your terminal. Sign in,
        then approve automatic connection to your local CLI.
      </p>
      {error && (
        <p role="alert" className="mb-4 text-sm text-danger">
          {error}
        </p>
      )}
      {!store ? (
        <SignInForm onAuthenticated={signedIn} returnUrl={returnUrl} />
      ) : (
        <>
          <p className="mb-4">
            Connect the CLI to <strong>{store.name}</strong>?
          </p>
          <p className="mb-4 text-sm">
            Allow read access to this store for up to one hour, within your
            current permissions. No password or browser cookie is returned to
            the CLI. Sign in again after expiry.
          </p>
          <label className="mb-4 flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              checked={configure}
              onChange={(event) => setConfigure(event.target.checked)}
              disabled={!hydrated || pending}
            />
            Allow store configuration: create and update products, images,
            categories, pages, branding, warehouse, payment and delivery
            settings. This can publish store content. Backend role and
            subscription limits still apply.
          </label>
          <label className="mb-4 flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              checked={manage}
              onChange={(event) => setManage(event.target.checked)}
              disabled={!hydrated || pending}
            />
            Allow advanced store operations, including order and refund actions,
            customer messages, marketing, billing handoffs and deletion. Each
            command still requires your current backend role and store
            permissions.
          </label>
          <button
            type="button"
            onClick={connect}
            disabled={!hydrated || pending}
            className="mb-4 w-full rounded-md bg-primary px-4 py-3 text-primary-foreground disabled:opacity-50"
          >
            {pending ? "Connecting…" : "Connect CLI"}
          </button>
        </>
      )}
      {pending && !store && <p role="status">Checking store access…</p>}
      <button
        type="button"
        disabled={!hydrated || pending}
        onClick={() => submitCLIResponse(request, { error: "access_denied" })}
        className="mt-4 w-full rounded-md border border-border px-4 py-3 disabled:opacity-50"
      >
        Cancel connection
      </button>
    </main>
  );
}
