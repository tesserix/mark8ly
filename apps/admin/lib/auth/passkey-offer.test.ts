import { afterEach, describe, expect, it } from "vitest";

import { markPasskeyDone, readOfferState, recordDismissal, shouldOfferPasskey } from "./passkey-offer";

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

describe("shouldOfferPasskey", () => {
  const now = new Date("2026-12-14T00:00:00Z");
  const daysAgo = (d: number) => new Date(now.getTime() - d * 86_400_000).toISOString();

  it("offers on a fresh device", () => {
    expect(shouldOfferPasskey({ dismissals: 0, lastDismissedAt: null, done: false }, now)).toBe(true);
  });

  it("waits 30 days after the first dismissal", () => {
    expect(shouldOfferPasskey({ dismissals: 1, lastDismissedAt: daysAgo(29), done: false }, now)).toBe(false);
    expect(shouldOfferPasskey({ dismissals: 1, lastDismissedAt: daysAgo(30), done: false }, now)).toBe(true);
  });

  it("never offers again after two dismissals", () => {
    expect(shouldOfferPasskey({ dismissals: 2, lastDismissedAt: daysAgo(400), done: false }, now)).toBe(false);
  });

  it("never offers once a passkey is set up", () => {
    expect(shouldOfferPasskey({ dismissals: 0, lastDismissedAt: null, done: true }, now)).toBe(false);
  });
});

describe("recordDismissal", () => {
  it("counts the dismissal and stamps its time", () => {
    const now = new Date("2026-12-14T00:00:00Z");
    recordDismissal(now);
    expect(readOfferState()).toEqual({ dismissals: 1, lastDismissedAt: now.toISOString(), done: false });
  });
});
