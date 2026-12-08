// Marketing plan features — single source of truth for every public page
// that lists what a plan includes: the homepage Pricing section and
// /integrations. Prices are not here; they come from
// @repo/ui/subscription (generated from the console catalog).
//
// Every bullet below must be something a merchant on that plan can actually
// get today. Before adding or restoring one:
//   1. Find its `plangate.Feature` constant in
//      services/marketplace-api/internal/plangate/matrix.go, confirm it is
//      enabled (non-Disabled) for that plan, AND grep for the constant
//      outside matrix.go and its tests to confirm a real handler enforces
//      it — a constant that only appears in matrix.go is a hedge for
//      something unbuilt, not a shipped feature (see
//      FeatureCustomCodeInjection).
//   2. Check migrations/ for a later migration that withdrew the feature
//      while its implementation code stayed behind (see
//      000121_retire_untested_paypal — a complete gateway offered to
//      nobody).
//   3. For a numeric limit (stores, emails, images, retention), confirm the
//      number is enforced in code, not just asserted in this file.
// An implementation file existing is NOT evidence a feature is offered.
// This exact mistake shipped twice on the live page — see #544 — before
// anyone checked past "the code exists somewhere."
//
// Starter is the only public plan. Studio and Pro still exist in the
// backend but are set by hand and never listed here.

import type { PlanId } from "@repo/ui/subscription";

export interface PlanMeta {
  id: PlanId;
  name: string;
  tagline: string;
  /** Plan this one builds on; rendered as "Everything in X, plus". */
  includes?: string;
  features: string[];
}

/**
 * API access. plangate grants read scopes on every plan, trial included
 * (FeatureReadAPI, #585). Write access is not part of Starter.
 */
export const API_ACCESS = "Read-only API access";

/** One public plan; anything bigger is handled by hand. */
export const TALK_TO_US =
  "Need more than one storefront, more campaign emails or your own branded app?";

export const PLAN_META: readonly PlanMeta[] = [
  {
    id: "starter",
    name: "Studio",
    tagline: "For your first shop.",
    features: [
      "Unlimited products & orders",
      "Your own domain",
      "Card and local payments at checkout",
      "3,000 campaign emails / mo",
      "1 storefront",
      "Full colour palette & announcement bar",
      "Read-only API and 10 webhook endpoints",
    ],
  },
];
