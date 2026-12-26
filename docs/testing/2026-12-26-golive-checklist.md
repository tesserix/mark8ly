# Go-live checklist (production)

Order matters: each section starts only when the one before is done.
**You** = owner. **Claude** = runs workflows, checks dev/prod, updates the run log.
Test results and findings live in `2026-12-21-golive-run-log.md`.

## Already done

- Store sign-offs on dev: India, Australia, United States, United Kingdom; Canada smoke. Germany/EU and New Zealand skipped (same rules).
- ShipStation accepted as proven for every country (owner, 26 Dec).
- Canada opens at a flat 5% (owner, 26 Dec).
- 42 seller countries unlocked on dev (#1638, #1639, #1641); dev sign-up lists all 42 with currencies; posted to #mark8ly-supports.
- Prod platform Stripe (platform fees) is live. Carrier and payment accounts (Easyship, ShipStation, Shippit, Delhivery, Stripe Connect, Razorpay) are the sellers' own; prod uses live carrier modes automatically. Nothing else to configure on prod.

## 0. Before the morning (Claude, running)

- [ ] Dev deploy of the latest main (#1643 region label, #1644 run log). Earlier attempts were refused as stale (CI race); re-run once CI passes.
- [ ] Mobile dev builds with the sign-in fix (#1642): iOS to TestFlight, Android install link. Links sent to owner.

## 1. Mobile check on dev builds (You)

- [ ] Install: TestFlight (iOS), APK link (Android).
- [ ] Sign in as aus-store: dashboard loads, no flicker.
- [ ] Sign out, sign in as Bondi: Bondi's data, nothing left from aus-store.
- [ ] Main tabs: dashboard, orders, products, customers, more.
- [ ] Error screen offers Sign out if anything gets stuck.
- [ ] Sign off (Claude posts the mobile sign-off on approval).

## 2. Promote web and API to production

- [ ] Claude: confirm the newest main commit is deployed on dev (promotion takes only what dev has).
- [ ] Run `promote-prod.yml` (promotes that commit to production).
- [ ] Confirm the new `v1.27.x` release on GitHub Releases (created by the workflow's release job; check it appears).
- [ ] mark8ly.com sign-up lists all 42 countries, currency fills on pick.
- [ ] Admin and storefront load on prod; Sentry quiet for the first hour.

## 3. Production mobile builds (point the apps at prod)

The `production` profile already uses `https://api.mark8ly.com` and auto-increments the build number. No code change.

- [ ] iOS: run `mobile-admin-ios-release.yml` with profile `production`, submit on. Uploads to App Store Connect.
- [ ] Android: run `mobile-admin-android-local.yml` with profile `production`, submit on. Goes to Play internal testing.
- [ ] You: install the production builds and sign in against prod (one real store).

## 4. App Store and Play submission

App Review notes: `docs/mobile/APP-REVIEW-NOTES.md`. Recording script: `docs/mobile/APP-REVIEW-RECORDING.md`.

Apple rejected the account's apps under 4.3/4.2.6 on 27 Oct (see run log, "App Store review history"). Before submitting:

- [ ] No other app from the account submitted for review until Mark8ly is approved.
- [ ] Review notes open with "one app for every merchant, nothing generated per merchant".
- [ ] Decide on a "Meet with Apple" App Review call before submitting.
- [ ] `NSCameraUsageDescription` removed (no screen opens the camera).
- [ ] App Privacy lists Diagnostics (Sentry).
- [ ] Review demo account exists on **prod** and signs in without a device code (notes: admin role on the demo store, not owner).
- [ ] Fill the bracketed gaps in the review notes; paste into App Store Connect → App Review Information → Notes.
- [ ] Screen recording on a physical device from the production build: launch, sign-in, core flows, every permission prompt (You).
- [ ] App Store Connect: pick the production build, screenshots, privacy answers, then **Submit for Review** (You: agreements and submit are owner-only).
- [ ] Play Console: promote internal → production, store listing and data safety, submit (You).

## 5. After launch

- [ ] Final run-log note (promotion, tag, submissions).
- [ ] Release notes, and optionally a launch entry in the admin "what's new" list (after launch, per freeze decision).
- [ ] Post-launch batch: Easyship tracking sync (F201), ShipStation copy (F160), Canada HST/PST rates.
