# Mark8ly CLI

## Download and install

By default, download the [latest successful development build](https://github.com/tesserix/mark8ly/releases?q=cli-v&expanded=true). Main builds are named `1.0.0-dev.gCOMMIT` and tagged `cli-v1.0.0-dev.gCOMMIT`. The command below automatically selects the newest development build whenever it is run.

Download the matching archive, `SHA256SUMS` and `build.json` from the newest development release page. With GitHub CLI, the latest development build can be selected without hard-coding a commit:

```sh
dev_tag=$(gh release list --repo tesserix/mark8ly --limit 100 --exclude-drafts --json tagName --jq '[.[] | select(.tagName | test("^cli-v[0-9]+\\.[0-9]+\\.[0-9]+-dev\\.g[0-9a-f]{12}$"))][0].tagName')
test -n "$dev_tag" && test "$dev_tag" != null
gh release download "$dev_tag" --repo tesserix/mark8ly --pattern mark8ly_darwin_arm64.tar.gz --pattern SHA256SUMS --pattern build.json
shasum -a 256 --check --ignore-missing SHA256SUMS
tar -xzf mark8ly_darwin_arm64.tar.gz
mkdir -p "$HOME/.local/bin"
install -m 0755 mark8ly "$HOME/.local/bin/mark8ly"
export PATH="$HOME/.local/bin:$PATH"
mark8ly --version
```

Use the platform archive names in the [root download table](../README.md#download-the-latest-cli). Release notes and archive README links are pinned to the build's source commit.

### Production releases

Choose the [latest stable production release](https://github.com/tesserix/mark8ly/releases/latest) explicitly for production. GitHub's `releases/latest/download/ARCHIVE` links follow production only. Stable `v1.0.0`, `v1.0.1`, … releases publish after an approved production rollout; development builds do not advance that pointer.

The `CLI` workflow tests, cross-builds and publishes development prereleases on main. Production promotion allocates the first `1.0.0`, increments the patch for each new promoted source, and reuses the same version on retry. Explicit source-version major/minor bumps establish a new series. The production approval gate remains in place. Publication verifies the successful `deployed/production` status before uploading a stable release. Failed tests/deployments cannot publish a stable CLI. Runtime changes still need their server deployment; compare `version --server`.

The CLI connects to one store through your normal browser sign-in. It can configure a store, upload images, use store admin operations, import/export products, and watch setup progress.

```sh
make cli-install
export PATH="$HOME/.local/bin:$PATH"
mark8ly version
mark8ly login https://new-demo-store-admin.dev.mark8ly.com
mark8ly status
mark8ly help request
mark8ly schema products
mark8ly get 'products?page=1&page_size=20'
```

Use **Allow store configuration** for product, image, category, page, branding, warehouse and provider settings. **Allow advanced store operations** separately authorizes the remaining store actions, including orders, marketing, billing handoffs and deletion. Both are unchecked by default. Backend role, store ownership, subscription and state-transition rules still apply.

A successful login atomically replaces the previous local credential. Every command uses that single active store and API origin. There is no fallback to an older store. `stores` returns the grant's selected store; connect another store with `login ITS_ADMIN_URL`. Cross-store product copy requires an explicit target ID and a fresh server check of access to that target; no previous login is used.

## Find commands and parameters

```sh
mark8ly help
mark8ly request --help
mark8ly upload --help
mark8ly schema settings/payments
mark8ly schema 'products/:id/variants/:variantId'
mark8ly version --server
```

`schema` returns methods, relative paths, permission scope, transport, examples, request/query type names, and their fields and binding rules. These are generated from the owning Go registrar and DTOs; regenerate/check with `make cli-contract-check`. Conditional routes remain subject to server availability and plan gates. This is a source contract, not proof that every possible operation has been exercised on a live account.

## Configure and update

```sh
mark8ly request POST products --file product.json
mark8ly request PATCH products/PRODUCT_ID --file changes.json
mark8ly request PUT settings/delivery/options --file delivery.json
mark8ly upload backpack.jpg --product PRODUCT_ID --alt 'Canvas backpack front view'
mark8ly upload backpack-detail.jpg --product PRODUCT_ID --alt 'Canvas backpack detail' --position 1
mark8ly request PATCH products/PRODUCT_ID/media/MEDIA_ID --file image-update.json
mark8ly upload logo.png --kind logo
mark8ly upload hero.jpg --kind hero
```

Writes read JSON from `--file FILE` or `--file -` (stdin). Use stdin for credentials; never put keys in command arguments. Empty actions and DELETE requests can omit a body. JSON input is limited to 1 MiB. Multipart app-credential endpoints accept `request POST PATH --multipart MANIFEST` (or `-` for stdin), with `{ "fields": { "name": "text" }, "files": { "name": "/private/file" } }`; discover permitted fields using `schema`. Multipart bodies are limited to 4 MiB. Images must be JPEG, PNG or WebP and at most 20 MiB. Uploads use the API's signed S3 destination without forwarding the CLI bearer; signed URLs are not printed. `--kind` accepts `logo`, `favicon` or `hero`.

```sh
mark8ly download products/export.csv --output products.csv
mark8ly import-products products.csv --mapping column-mapping.json
mark8ly get csv-imports/JOB_ID
mark8ly stream dashboard/setup-progress/stream --duration 10s
```

Downloads create a new 0600 file, with a 64 MiB limit. CSV multipart requests are limited to 4 MiB including overhead. Import completion must be checked through the job API; a queued job is not a completed import. Progress watching uses bounded, authorized snapshot polling so it works through buffered Lambda gateways; it emits readable progress (JSON lines with `--json`) and rechecks access on every read. The WebSocket variant is a browser transport; use the CLI progress watcher for that workflow.

Readable text is the default for every command, including help, version, schemas, results and errors. Add `--json` anywhere to opt into machine-readable output. Results go to stdout; errors and login progress go to stderr. In JSON mode, ordinary API commands wrap the original response under `response`; backend envelopes remain intact (for example, product lists have `data`, while page lists are arrays). Sensitive response fields and signed URLs are redacted; `request ... --output NEW_FILE` stores an explicitly requested full response privately instead of printing it. Failed writes are never automatically retried. An interrupted/5xx write reports `outcome_unknown`: read current state before retrying. Use the API's idempotency field where its schema provides one.

Common exits: 0 success, 2 input/usage, 3 unauthenticated/expired, 4 forbidden, 5 missing route/resource, 6 network/unknown outcome, 8 subscription restriction, 9 rate limit.

## Credentials and compatibility

Browser login and CLI run on the same machine. `--no-browser` prints the connection URL and waits; it is not a remote-device flow. `--token-stdin` imports an existing Mark8ly grant. Legacy command aliases remain supported.

Grants last at most one hour and revalidate the parent session, identity and current membership. `logout` removes the local credential. It does not revoke an already copied grant; automatic refresh, independent grant revocation and native OS-vault storage remain future work. Credentials are stored in a private local `session.json` (0600, directory 0700); symlinks/public credential files are rejected. On macOS the default directory is `~/Library/Application Support/mark8ly`. `MARK8LY_CONFIG_DIR` selects an isolated directory.

Production's canonical API is `https://admin.mark8ly.com`; development uses `https://admin.dev.mark8ly.com`. The store URL is `{slug}-admin.dev.mark8ly.com` in development. `version --server` reports both versions, protocol compatibility and the deployed source revision. Only the canonical admin host serves the bearer bridge; a tenant host cannot impersonate the identity provider. Custom merchant admin domains are not supported for CLI login yet.

See the [complete development walkthrough and validation record](../docs/cli/end-to-end-development.md), [replayable demo fixtures](examples/new-demo-store), and [AWS release architecture](../docs/cli/aws-release.md).

See the [complete operation and parameter matrix](../docs/cli/operation-coverage.md) for reproducible transport tests and live acceptance limits.
