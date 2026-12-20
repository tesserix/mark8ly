"use client";

// The one-time "add a passkey" card after a non-passkey sign-in. The admin
// layout passes `offered` while its one-shot cookie is present; the card
// clears that cookie on mount. Clearing it from a server action re-renders
// the layout without the cookie, so `offered` is captured once and the card
// stays where it is.

import { useEffect, useState } from "react";
import { browserSupportsWebAuthn, startRegistration } from "@simplewebauthn/browser";

import {
  beginPasskeyRegistration,
  clearPasskeyOffer,
  finishPasskeyRegistration,
  listPasskeysAction,
} from "@/app/(admin)/settings/security/passkey-actions";
import { classifyAdminHost } from "@/lib/auth/host-policy";
import { markPasskeyDone, readOfferState, recordDismissal, shouldOfferPasskey } from "@/lib/auth/passkey-offer";

type Phase = "hidden" | "offer" | "busy" | "added" | "already";

const ALREADY = "You already have a passkey on this device.";

export function PasskeyOffer({ offered, host }: { offered: boolean; host: string }) {
  const [initiallyOffered] = useState(offered);
  const [phase, setPhase] = useState<Phase>("hidden");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!initiallyOffered) return;
    void clearPasskeyOffer();
    if (
      classifyAdminHost(host).kind === "custom_admin" ||
      !browserSupportsWebAuthn() ||
      !shouldOfferPasskey(readOfferState(), new Date())
    )
      return;
    let live = true;
    void listPasskeysAction().then((r) => {
      if (live && r.ok && r.data.eligible) setPhase("offer");
    });
    return () => {
      live = false;
    };
  }, [initiallyOffered, host]);

  async function setUp() {
    setPhase("busy");
    setError("");
    try {
      await register();
    } catch {
      // A server action that threw (network, deploy mid-session): never leave the card stuck busy.
      setError("Something went wrong. Try again later.");
      setPhase("offer");
    }
  }

  async function register() {
    const begin = await beginPasskeyRegistration();
    if (!begin.ok) {
      if (begin.code === "reauthentication_required") return setPhase("hidden");
      setError(begin.message);
      return setPhase("offer");
    }
    let credential;
    try {
      credential = await startRegistration({ optionsJSON: begin.data.options });
    } catch (err) {
      if (err instanceof Error && err.name === "InvalidStateError") {
        markPasskeyDone();
        return setPhase("already");
      }
      // Cancelled or timed out: leave the offer up.
      return setPhase("offer");
    }
    const finish = await finishPasskeyRegistration({ challengeId: begin.data.challengeId, credential });
    if (!finish.ok) {
      if (finish.code === "already_registered") {
        markPasskeyDone();
        return setPhase("already");
      }
      setError(finish.message);
      return setPhase("offer");
    }
    markPasskeyDone();
    setPhase("added");
  }

  if (phase === "hidden") return null;

  const button =
    "inline-flex h-10 items-center justify-center rounded-md px-4 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-60";
  const primary = `${button} bg-primary text-primary-foreground hover:bg-primary-hover`;
  const secondary = `${button} text-foreground-secondary hover:text-foreground`;

  return (
    <section
      aria-labelledby="passkey-offer-title"
      data-passkey-offer
      className="fixed bottom-4 right-4 z-50 w-[calc(100%-2rem)] max-w-sm rounded-lg border border-border-subtle bg-background p-5 shadow-lg"
    >
      {phase === "added" || phase === "already" ? (
        <>
          <p id="passkey-offer-title" role="status" className="text-sm text-foreground">
            {phase === "added" ? "Passkey added." : ALREADY}
          </p>
          <div className="mt-4 flex justify-end">
            <button type="button" className={secondary} onClick={() => setPhase("hidden")}>
              Close
            </button>
          </div>
        </>
      ) : (
        <>
          <h2 id="passkey-offer-title" className="text-base font-medium text-foreground">
            Sign in faster next time
          </h2>
          <p className="mt-1 text-sm text-foreground-secondary">
            Use Face ID or your fingerprint instead of your password.
          </p>
          {error && (
            <p role="alert" className="mt-2 text-sm text-danger">
              {error}
            </p>
          )}
          <div className="mt-4 flex justify-end gap-2">
            <button
              type="button"
              className={secondary}
              disabled={phase === "busy"}
              onClick={() => {
                recordDismissal(new Date());
                setPhase("hidden");
              }}
            >
              Not now
            </button>
            <button type="button" className={primary} disabled={phase === "busy"} onClick={() => void setUp()}>
              Set up
            </button>
          </div>
        </>
      )}
    </section>
  );
}
