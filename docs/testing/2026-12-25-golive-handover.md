# Go-live handover (25 Dec 2026, after S1 Australia)

Read first: `2026-12-21-golive-signoff-plan.md` (phases, decisions) and
`2026-12-21-golive-run-log.md` (every check, finding F1–F183, PR states). Both are uncommitted
in this checkout; keep them current as results land.

## Where things stand

- Signed off: S6 India (24 Dec), S1 Australia (25 Dec, posted to #mark8ly-supports as the
  mark8ly app), ShipStation (24 Dec).
- Production runs `0b15e0d` (all S1 fixes + Sentry #1625 + Stripe Connect #1626), promoted
  25 Dec. Checked: admin server has STRIPE_CONNECT_ENABLED=true, web apps and API report to
  Sentry env `production`; a browser test error arrived (MARK8LY-WEB-3, resolved). Not yet
  checked: an API-side test error, and Connect end to end with a live seller (Phase 6, last).
- Stripe Connect live: identity verified, platform profile approved, OAuth redirect
  `https://admin.mark8ly.com/payments/stripe/callback`, Connect webhook
  `https://api.mark8ly.com/api/v1/connect-webhooks/stripe` (5 events). Production SSM has
  `connect-secret-key` (restricted "except sensitive"; if OAuth token exchange fails, owner
  makes a Full access key under the same name), `connect-client-id`, `connect-webhook-secret`.
- Dev sleep workflow is disabled (owner); re-enable after US + UK.
- Dev test data to wipe at sign-off: aus-store orders 1–8 (00007 unpaid, forged-discount test),
  returns, gift card O5MU (A$19.22 left), the old review showing the email prefix.

## Next: S2 United States

Stripe Connect test + ShipStation + TaxJar sandbox (token ready). Tags `+us-owner`,
`+us-buyer`. Owner signs up and pastes keys; Claude runs sections A–C of the run log, logs
findings from F184, fixes as test-pass PRs (code freeze), re-tests on dev.

## Ways of working the owner set

- No AI attribution anywhere in git (global CLAUDE.md). Run the credential guard and gitleaks
  before every commit. Never read `.golive-test-keys.env`; never print secret values.
- Branch from `origin/main` in a worktree under `/Users/mayu/Projects/tesserix-aws/`;
  `gh pr merge N --squash --auto` once the owner OKs; deploys race CI, so wait for main CI
  before re-running `deploy-aws.yml`. Use one watcher at a time (GitHub rate limit hit once).
- Owner-only: card entry, passwords/OTPs, creating keys, accepting terms. Refunds need an
  amount from the owner. ShipStation is Live: never buy a label without approval; a rate
  named "Aramex AU" (provider `shipengine`) is ShipStation, plain "Aramex" is Shippit.
- `promote-prod.yml`: Claude may start it when asked; the owner approves in GitHub.
- Sign-off post: full write-up, owner approves exact text and says "post"; sent via the
  production SSM webhook `/mark8ly/production/slack/notices-webhook` from a script.
- Live sanity order (Phase 6) runs last, after all countries are unlocked.

## Open, not blocking

F166 (voided-label edge case), F180 proper fix (on-demand storefront revalidate), a
"return approved" buyer email, mobile zero-total redirect (app out of scope).
