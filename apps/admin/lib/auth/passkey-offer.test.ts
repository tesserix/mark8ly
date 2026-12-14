import { afterEach, describe, expect, it } from "vitest";

import { markPasskeyDone, readOfferState } from "./passkey-offer";

const KEY = "m8.passkeyOffer.v1";

afterEach(() => localStorage.clear());

describe("readOfferState", () => {
  it("defaults when nothing is stored", () => {
    expect(readOfferState()).toEqual({ dismissals: 0, lastDismissedAt: null, done: false });
  });

  it("defaults when the stored value is corrupt", () => {
    localStorage.setItem(KEY, "{not json");
    expect(readOfferState()).toEqual({ dismissals: 0, lastDismissedAt: null, done: false });
  });

  it("reads a stored state and ignores wrongly typed fields", () => {
    localStorage.setItem(KEY, JSON.stringify({ dismissals: 2, lastDismissedAt: 5, done: "yes" }));
    expect(readOfferState()).toEqual({ dismissals: 2, lastDismissedAt: null, done: false });
  });
});

describe("markPasskeyDone", () => {
  it("sets done and keeps the dismissal history", () => {
    localStorage.setItem(KEY, JSON.stringify({ dismissals: 1, lastDismissedAt: "2026-12-01T00:00:00Z", done: false }));
    markPasskeyDone();
    expect(readOfferState()).toEqual({ dismissals: 1, lastDismissedAt: "2026-12-01T00:00:00Z", done: true });
  });
});
