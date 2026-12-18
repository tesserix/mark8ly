# Mark8ly credential handling

## Storage by owner

- Put CI and build credentials in GitHub Actions secrets. Prefer environment
  secrets for a single stage. Pass only named secrets to the trusted step that
  needs them. Keep untrusted pull requests and fork builds secret-free.
- Store Mark8ly runtime and customer-entered provider credentials in encrypted
  database columns. Use the existing AES-256-GCM envelope, a fresh nonce for
  each write, and authenticated server-side tenant and store context. Scope
  every lookup, update and deletion to the owner, store and provider. Never
  accept ownership from a request body. Preserve a saved secret on an unchanged
  field and never return the original value to a client.
- Store platform-owned secrets, including database encryption keys and bootstrap
  credentials, in AWS Secrets Manager. Use separate development and production
  accounts, exact resource grants and least privilege. Never keep the key beside
  its ciphertext. Never create per-tenant AWS secrets for new integrations.
- Existing SSM, OpenBao and dedicated provisioner paths remain in place until
  separately migrated and verified. Do not silently change a consumer, rotate a
  credential or delete its previous version. Application roles must not write or
  delete parameters or access migration database credentials.

## Before editing, testing or publishing

- Never put real credentials, private keys, session cookies, auth state, tokens,
  credential bundles or signed URLs in source, tests, snapshots, documentation,
  screenshots, workflow YAML, fixtures, prompts, logs, command arguments or Git
  history. Use secret names only. Use stdin or the approved secret UI for values.
- Use synthetic fixtures, generated keys and isolated fake providers for tests.
  A credentialed build must fail clearly if a required input is missing. Optional
  operator tests must skip before network access when credentials are absent.
  Never fall back to real accounts or production URLs. Do not run operator
  scripts against live stores in CI.
- Never echo secret material, dump environments, enable shell tracing around
  secrets, or persist secrets in caches or artifacts. If a build tool requires a
  file, use a restricted temporary input, keep it out of Git and remove it on exit.
- Run `node --test scripts/credential-guard.test.mjs` and
  `git diff --cached | gitleaks stdin --redact` before committing. Inspect
  findings by file, field and rule only. Never bypass a finding by adding an
  actual credential to a baseline or allowlist.
- If exposed, stop publication, identify affected owners and names without
  printing values, and arrange revocation or rotation with explicit approval.
  Remove tracked copies, verify consumers and review history, workflow logs and
  artifacts. Removing a file from the latest commit does not erase old copies.
