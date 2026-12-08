/**
 * Pricing page copy — single source of truth for all editorial strings.
 *
 * Voice: calm, editorial, confident. Never urgency. Never "Hey there!".
 * See plan lines 289–300 for the correct/wrong examples table.
 *
 * All strings live here so a reviewer can catch voice drift in one file.
 */

export interface PlanCopyItem {
  id: 'starter'
  name: string
  tagline: string
  cta: string
  ctaHref: string
  features: string[]
}

/**
 * Where the marketing site lives, for the self-serve signup CTAs.
 *
 * Those CTAs cross a HOST boundary, which is why they cannot be relative.
 * This page is part of `apps/admin`, served at `admin.mark8ly.com` and
 * `{tenant}-admin.mark8ly.com`; signup lives in `apps/onboarding`, served at
 * `mark8ly.com`. A relative `/onboarding` resolves against the admin host and
 * 404s — which is the class of bug #849 was opened for.
 *
 * `||`, not `??`, and that distinction is load-bearing here. The Docker build
 * declares `ARG REUSABLE_PUBLIC_BUILD_ARG_6=""`, so an unset CI secret arrives
 * as the EMPTY STRING rather than as undefined. `??` only falls back on
 * null/undefined, so it would leave `MARKETING_URL` empty and every signup CTA
 * would render as a bare `/onboarding` — relative, on the wrong host, 404.
 * `SignInForm.tsx` uses `??` for the same variable and has that latent bug;
 * see #849 for the note.
 *
 * The fallback is the real production host rather than a localhost default,
 * because this string ends up in a PUBLIC, indexed page: if the build arg is
 * ever missing, a link to the live marketing site is a far better failure than
 * a link to someone's laptop.
 */
const MARKETING_URL = (
  process.env.NEXT_PUBLIC_MARKETING_URL || 'https://mark8ly.com'
).replace(/\/+$/, '')

/**
 * The self-serve signup entry, absolute.
 *
 * No `?plan=` query. The previous hrefs carried `?plan=starter` and
 * `?plan=studio`, and NOTHING reads them — `apps/onboarding` never looks at a
 * `plan` param, and by design cannot: the trial "starts with just an email and
 * doesn't ask for a card. You'll only be asked to choose a plan once the trial
 * is ending" (`apps/onboarding/app/help/page.tsx`). A parameter the receiving
 * app ignores is a URL making a promise the product does not keep, which is
 * the same failure mode as the dead links themselves.
 */
const SIGNUP_HREF = `${MARKETING_URL}/onboarding`

export const pricingCopy = {
  /** Page headline. Source Serif 4, large. */
  h1: 'Pricing that grows with you.',

  /** Lead paragraph under the headline. */
  intro:
    'One plan. Clear limits. No surprise fees. Pay monthly or annually, and cancel any time.',

  /** Billing toggle labels. */
  toggle: {
    label: 'Billed',
    monthly: 'Monthly',
    annual: 'Annually',
  },

  /**
   * Anything beyond Starter is handled by hand. Public email, not the
   * signed-in pro-contact form, because /pricing is visible to people with
   * no account.
   */
  talkToUs: {
    text: 'Need more than one storefront, more campaign emails or your own branded app?',
    cta: 'Talk to us',
    ctaHref: 'mailto:support@mark8ly.com',
  },

  /** Bottom disclosure footnote. Currency is interpolated at render time. */
  disclosureTemplate: (currency: string) =>
    `Prices shown in ${currency}. Annual billing bills upfront; monthly bills each month.`,

  /**
   * The one public plan. The backend still knows studio / pro, but they are
   * set by hand and never offered here.
   *
   * Every bullet must be something plangate actually grants on that plan.
   * #413 caught this page quoting prices the billing catalog would not
   * charge; #418 fixed the prices and left these feature bullets alone,
   * and they turned out to describe a different product entirely —
   * invented product/order/staff caps, wrong storefront counts in both
   * directions, and "dedicated infrastructure" / "SLA-backed uptime" on a
   * shared Cloud SQL micro instance (#564).
   *
   * Before adding a bullet: find its Feature constant in
   * services/marketplace-api/internal/plangate/matrix.go, confirm it is
   * enabled for that plan, and confirm a real handler enforces it. A
   * numeric limit must be a number the code enforces, not one invented
   * here.
   *
   * This page is public and indexed, and
   * `tests/unit/lib/copy/pricing-copy.test.ts` now pins these bullets
   * against `matrix.go` so a divergence fails the build.
   *
   * That sentence used to be here and was NOT true: the file it named did
   * not exist, and nothing on this side compared a bullet to the matrix.
   * It is recorded rather than quietly corrected because of what it cost —
   * three defects reached this public page while the comment told reviewers
   * CI was watching: #413 (prices billing would not charge), #564 (the
   * invented caps and SLA above) and #838 ("SSO (SAML / OIDC)" against a
   * route that answers 501). Each was found by a person reading the file.
   * If the guard is ever removed, delete this paragraph with it rather than
   * leaving the claim behind again.
   */
  plans: [
    {
      id: 'starter' as const,
      name: 'Studio',
      tagline: 'For merchants opening their first store.',
      cta: 'Start free trial',
      ctaHref: SIGNUP_HREF,
      features: [
        '1 storefront',
        'Unlimited products & orders',
        '3,000 campaign emails / mo',
        'Full colour palette & announcement bar',
        'Your own domain',
        'Read-only API',
        '10 webhook endpoints',
      ],
    },
  ] satisfies PlanCopyItem[],
} as const

export type PricingCopy = typeof pricingCopy
