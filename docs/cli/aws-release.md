# CLI development and production releases

Development builds and the development admin bridge use **1.0.0-dev.gCOMMIT**, protocol **1**. Stable **1.0.0**, **1.0.1**, and later versions are reserved for approved production promotions. The current development account is `737498657979`, region `ap-south-1`, profile `tesserix-development`. The target store is `https://new-demo-store-admin.dev.mark8ly.com/`. The earlier read-only bridge is superseded by explicit read/configuration/advanced grants. See [the complete CLI walkthrough](end-to-end-development.md) for commands, parameters and acceptance evidence.

## Authentication and store binding

The CLI checks protocol support, creates an ephemeral RSA key and one-use state, and listens only on literal `127.0.0.1`. Normal Cognito password/Google and verification flows complete in the browser. Connect CLI approval revalidates the session and selected store. Configuration and advanced-operation consent are separate, initially unchecked controls.

The grant seals the parent session, store, user/tenant, canonical audience, granted scopes and one-hour deadline using the existing server session key. Browser WebCrypto encrypts it to the CLI's temporary key. The callback verifies exact Origin/Host, state, target, expiry and single use; the API verifies context before the CLI saves it atomically. Successful login replaces the previous local credential. Every command uses that single pinned store and API origin.

The bridge accepts CLI bearer grants, never browser cookies or caller identity headers. Each request rechecks the parent session, tenant binding and current store access. The generated method/path registry selects scope and transport; backend roles, plan limits and resource ownership still apply. Cross-store product copy requires an explicit authorized active destination. Ordinary operations cannot override store/tenant identity. Internal identity headers are server-derived. Redirects, unsafe paths and identity overrides are refused; errors and ordinary output redact sensitive data.

Logout removes the local grant. Grants have no independent revoke/refresh endpoint; parent expiry, membership changes and the one-hour deadline bound their use. Separate `MARK8LY_CONFIG_DIR` values are deliberate isolated local profiles.

## Development delivery

Keep deployment source in this repository. Before mutation, verify `aws sts get-caller-identity --profile tesserix-development` and the exact account, region and stage. Preserve `EMAIL_RECIPIENT_ALLOWLIST` / `DEV_RECIPIENTS` in memory; never print its values or credentials. The current API function is `mark8ly-development-MarketplaceAdminFunction-erxrznhf`; admin is `mark8ly-development-AdminServerApsouth1Function-badczddt`.

1. Run the affected local checks listed in the walkthrough. Review `git diff --check` and the generated-contract check.
2. Preview targeted SST development changes from `infra/aws`: `npx sst diff --stage development --target Admin --json` and `--target MarketplaceAdmin`. Supply the verified development credentials and preserved recipient settings through the approved environment. Stop for stateful replacement, schema changes or an unexpected target.
3. Deploy the same targets with `npx sst deploy --stage development --target TARGET`. This release changes admin code, the API's PostgreSQL tag-array binding and private import-error download. It requires no database migration. Code archive replacements and cache invalidations are expected; datastore replacement is not.
4. Verify `mark8ly version --server`, authenticated reads and persisted configuration/product updates, CSV transfers and storefront rendering. The admin's `MARK8LY_RELEASE_SHA` and locally built revision identify the source. Dirty preview revisions are development evidence only; finish with the merged source revision.
5. Commit/push/open the PR, satisfy required checks, merge, and verify the exact merged source in development. Preserve the original dirty checkout; use the isolated release worktree.

Targeted development deployment avoids the standard workflow's migration task; this change adds no schema delta. An `outcome_unknown` write must be reconciled by reading current state before retrying. A queued/completed CSV job is accepted only when its row results and products are verified.

## Production boundary

This task deploys development only. Production account `838547582458` is separate. Production release must use `Promote to production` for the tested development SHA and retain the configured `mahesh-sangawar` reviewer gate. Do not bypass that boundary, change DNS, run a migration or use the retired GKE stack for this release.

Dummy test-provider settings prove persistence and masking, not real Stripe charges, webhooks or carrier transactions. The store's setup checklist is 90%; custom merchant domain ownership remains unverified.

## Release channels

- `main`: immutable development prerelease `cli-v1.0.0-dev.gCOMMIT`; manifest channel `development`. It never changes production/latest. Local source builds report `1.0.0-dev`.
- Production: `Promote to production` resolves an already deployed development SHA, allocates the next stable version, shows it before the existing production approval, and passes it into the production server build. Only after the production deployment succeeds does the stable CLI package/publish job run. The publisher independently checks `deployed/production` for that exact SHA.
- Stable numbering starts at `v1.0.0`, increments patch for new promoted source, and reuses a version for retries of the same source. Updating the source base to a newer major/minor starts that series. Promotions serialize allocation, rollout and publication to avoid version races.
- `MARK8LY_CLI_PRODUCTION_VERSION` is provided by the promotion workflow. A production SST evaluation without an explicit stable version fails; development rejects that override. No production rollout is performed by the release-policy correction.

The initial development-only `v1.0.0` publication was mistaken. Preserve a backup before withdrawing that release/tag; it must not count as a production release or consume the first production version. Legacy development CLI releases are prereleases, not production/latest candidates. No previously built stable binary is relabeled as a development binary: new development packages embed their own development version.
