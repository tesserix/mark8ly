# App Store review: mark8ly Admin

## History
Version 1.0 was rejected repeatedly (last on 2026-10-28) under guidelines 3.1.1
and 3.1.3(c). Apple's position: individuals can buy mark8ly, so the
enterprise-services exemption does not apply. An appeal changed nothing.

## Route: free companion app, guideline 3.1.3(f)
3.1.3(f) lets a free app that is a companion to a paid web-based tool skip
In-App Purchase, provided there is no purchasing inside the app and no call to
action to buy outside it. Keep it that way:

- No pricing, plans, trials, upgrades, billing or sign-up anywhere in the app.
  A signed-in account with no store sees "ask the store owner to invite you",
  never a link to mark8ly.com (components/TenantGate.tsx).
- Legal links open https://mark8ly.com/app-legal/{privacy,terms}: the same
  text with no site header, footer or cross-links (the site chrome links to
  pricing and sign-up).
- Store listing (description, keywords, screenshots, promo text): no prices,
  plans, "free trial" or "sign up" wording. Describe it as the app for
  existing mark8ly store owners and staff.
- Do not argue 3.1.3(c) (enterprise) again.

## App Review Information notes (paste into App Store Connect)

> mark8ly Admin is a free companion app for merchants who already run a store
> on mark8ly, a web-based ecommerce platform. It lets them manage orders,
> products and customers on the go. Under guideline 3.1.3(f), the app offers
> no purchases, no account sign-up, and no calls to action to buy outside the
> app: there are no prices, plans or upgrade prompts anywhere in it, and the
> Privacy and Terms links open plain policy pages with no site navigation.
> A user without a store is told to ask a store owner for an invitation.
>
> Demo account: (store owner, email + password) with a sample store.
> Sign in with email and password; the account has no extra verification step.

The demo account is `demo+appreview@mark8ly.com`. It is listed in
`DEMO_LOGIN_EMAILS` (infra/aws/sst.config.ts), so it skips the emailed
new-device code. Before submitting on AWS prod, check that the account exists in
the prod Cognito sellers pool, is linked (LinkUser) and has a role on a store
with sample content. The password goes in App Store Connect only, never in git.
