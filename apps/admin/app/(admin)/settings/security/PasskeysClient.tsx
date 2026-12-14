"use client";

import { useEffect, useState } from "react";
import { startRegistration } from "@simplewebauthn/browser";
import { AlertDialog } from "@tesserix/web";

import { canonicalLoginOriginForHost } from "@/lib/auth/host-policy";
import { markPasskeyDone } from "@/lib/auth/passkey-offer";
import {
  beginPasskeyRegistration,
  finishPasskeyRegistration,
  removePasskeyAction,
  renamePasskeyAction,
  type PasskeySummary,
} from "./passkey-actions";

const MAX = 10;
const GENERIC = "Something went wrong. Try again later.";
// Formatted after mount in the browser's locale and timezone; the server's would differ and mismatch hydration.
function useDate() {
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);
  return (iso: string) => (mounted ? new Date(iso).toLocaleDateString() : "");
}
const btn = "rounded-md border border-border px-3 py-1.5 text-sm disabled:opacity-50";

export function PasskeysClient({
  initialPasskeys,
  customAdminHost,
  loadError = false,
  host = "",
}: {
  initialPasskeys: PasskeySummary[];
  customAdminHost: boolean;
  loadError?: boolean;
  host?: string;
}) {
  const date = useDate();
  const [passkeys, setPasskeys] = useState(initialPasskeys);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [reauth, setReauth] = useState(false);
  const [renaming, setRenaming] = useState<{ id: string; name: string } | null>(null);
  const [removing, setRemoving] = useState<PasskeySummary | null>(null);

  if (loadError) {
    return (
      <p role="alert" className="text-sm text-danger">
        Couldn&apos;t load your passkeys. Try again later.
      </p>
    );
  }

  if (customAdminHost) {
    return (
      <p className="text-sm text-foreground-secondary">
        Passkeys aren&apos;t available on this address. Use your mark8ly.com admin address to manage them.
      </p>
    );
  }

  // Runs one action; a thrown server action must never leave the section stuck busy.
  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    setReauth(false);
    try {
      await fn();
    } catch {
      setError(GENERIC);
    } finally {
      setBusy(false);
    }
  }

  const add = () =>
    run(async () => {
      const begin = await beginPasskeyRegistration();
      if (!begin.ok) {
        if (begin.code === "reauthentication_required") return setReauth(true);
        return setError(begin.message);
      }
      let credential;
      try {
        credential = await startRegistration({ optionsJSON: begin.data.options });
      } catch (err) {
        if (err instanceof Error && err.name === "InvalidStateError") {
          markPasskeyDone();
          return setError("You already have a passkey on this device.");
        }
        return; // cancelled or timed out
      }
      const finish = await finishPasskeyRegistration({ challengeId: begin.data.challengeId, credential });
      if (!finish.ok) {
        if (finish.code === "already_registered") markPasskeyDone();
        return setError(finish.message);
      }
      markPasskeyDone();
      setPasskeys((list) => [...list, finish.data]);
    });

  const rename = () =>
    run(async () => {
      if (!renaming) return;
      const name = renaming.name.trim();
      if (name.length < 1 || name.length > 60) return setError("Name must be 1 to 60 characters.");
      const r = await renamePasskeyAction(renaming.id, name);
      if (!r.ok) return setError(r.message);
      setPasskeys((list) => list.map((p) => (p.id === renaming.id ? { ...p, name } : p)));
      setRenaming(null);
    });

  const remove = () =>
    run(async () => {
      if (!removing) return;
      const r = await removePasskeyAction(removing.id);
      // not_found: already gone, so drop it from the list too.
      if (!r.ok && r.code !== "not_found") return setError(r.message);
      setPasskeys((list) => list.filter((p) => p.id !== removing.id));
      setRemoving(null);
    });

  // Canonical /login 404s without a returnUrl, so go via the canonical origin and come back here.
  const canonical = canonicalLoginOriginForHost(host);
  const signInUrl = canonical
    ? `${canonical}/login?returnUrl=${encodeURIComponent(`https://${host}/settings/security`)}`
    : "/login";

  const full = passkeys.length >= MAX;

  return (
    <div className="space-y-4">
      {passkeys.length === 0 && <p className="text-sm text-foreground-secondary">No passkeys yet.</p>}
      <ul className="divide-y divide-border-subtle">
        {passkeys.map((p) => (
          <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
            {renaming?.id === p.id ? (
              <form
                className="flex flex-wrap items-center gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  void rename();
                }}
              >
                <input
                  aria-label="Passkey name"
                  value={renaming.name}
                  maxLength={60}
                  autoFocus
                  onChange={(e) => setRenaming({ id: p.id, name: e.target.value })}
                  className="h-9 rounded-md border border-border bg-background px-2 text-sm"
                />
                <button type="submit" disabled={busy} className={btn}>
                  Save
                </button>
                <button type="button" disabled={busy} className={btn} onClick={() => setRenaming(null)}>
                  Cancel
                </button>
              </form>
            ) : (
              <>
                <div>
                  <p className="text-sm font-medium text-foreground">{p.name}</p>
                  <p className="text-sm text-foreground-secondary">
                    Added {date(p.createdAt)} · {p.lastUsedAt ? `Last used ${date(p.lastUsedAt)}` : "Not used yet"}
                  </p>
                </div>
                <div className="flex gap-2">
                  <button type="button" disabled={busy} className={btn} onClick={() => setRenaming({ id: p.id, name: p.name })}>
                    Rename
                  </button>
                  <button type="button" disabled={busy} className={btn} onClick={() => setRemoving(p)}>
                    Remove
                  </button>
                </div>
              </>
            )}
          </li>
        ))}
      </ul>
      <div>
        <button
          type="button"
          disabled={busy || full}
          onClick={() => void add()}
          className="rounded-md bg-primary px-4 py-2 text-sm text-primary-foreground disabled:opacity-50"
        >
          Add a passkey
        </button>
        {full && <p className="mt-2 text-sm text-foreground-secondary">You can have up to {MAX} passkeys.</p>}
      </div>
      {reauth && (
        <p role="alert" className="text-sm text-danger">
          For your security, sign in again to add a passkey.{" "}
          <a href={signInUrl} className="underline">
            Sign in again
          </a>
        </p>
      )}
      {error && (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}
      <AlertDialog
        isOpen={removing !== null}
        onClose={() => setRemoving(null)}
        title="Remove this passkey?"
        message="Any device signed in with it will be signed out."
        type="confirm"
        confirmLabel="Remove passkey"
        cancelLabel="Cancel"
        onConfirm={() => void remove()}
        onCancel={() => setRemoving(null)}
      />
    </div>
  );
}
