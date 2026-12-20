# Mark8ly CLI

## Download and install

Download the [latest tested production CLI release](https://github.com/tesserix/mark8ly/releases/latest). The [platform archive links](../README.md#download-the-latest-cli), checksums and build metadata automatically follow the newest stable production release. README downloads offer production artifacts only.

**Availability:** the first production CLI package is published only after an approved production rollout succeeds. If no production release exists, the download is unavailable; it never falls back to a development build.

For macOS Apple Silicon, download and verify the latest production package with GitHub CLI:

```sh
set -e
release_tag=$(gh api repos/tesserix/mark8ly/releases/latest --jq '.tag_name')
download_dir=$(mktemp -d)
gh release download "$release_tag" --repo tesserix/mark8ly --pattern mark8ly_darwin_arm64.tar.gz --pattern SHA256SUMS --pattern build.json --dir "$download_dir"
(
  cd "$download_dir"
  shasum -a 256 --check --ignore-missing SHA256SUMS
  tar -xzf mark8ly_darwin_arm64.tar.gz
)
mkdir -p "$HOME/.local/bin"
install -m 0755 "$download_dir/mark8ly" "$HOME/.local/bin/mark8ly"
export PATH="$HOME/.local/bin:$PATH"
mark8ly --version
```

Use the archive matching your platform from the [root download table](../README.md#download-the-latest-cli). Release notes and archive README links are pinned to the build's source commit.

Stable releases start at `v1.0.0` and increment for each new production promotion. Publication requires successful package checks and the exact source commit's successful `deployed/production` status. Development builds cannot advance GitHub's stable/latest pointer. See the [release/channel policy](../docs/cli/aws-release.md) for contributor build details. Runtime changes still need their server deployment; compare `version --server`.

The CLI connects to one store through your normal browser sign-in. It can configure a store, upload images, use store admin operations, import/export products, and watch setup progress.

```sh
mark8ly --version
mark8ly login https://your-store-admin.mark8ly.com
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

## Set up Stripe

Follow [Stripe onboarding for web and CLI](../docs/cli/stripe-onboarding.md) to link or create a Stripe account in the browser, configure an existing sandbox through stdin, and verify an actual storefront payment. Use the owner account with **Allow store configuration**. Check the current store and existing gateway before saving. A key save can replace a working Connect account.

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

Grants last at most one hour and revalidate the parent session, identity and current membership. Each login is remembered per store until its grant expires, so `mark8ly use --store SLUG` switches between signed-in stores without another browser sign-in, and `mark8ly stores list` shows them under `sessions`. `logout` removes the active store's credential; `logout --all` removes every remembered one. It does not revoke an already copied grant; automatic refresh, independent grant revocation and native OS-vault storage remain future work. Credentials are stored in a private local `session.json` (0600, directory 0700); symlinks/public credential files are rejected. On macOS the default directory is `~/Library/Application Support/mark8ly`. `MARK8LY_CONFIG_DIR` selects an isolated directory.

Production's canonical API is `https://admin.mark8ly.com`; development uses `https://admin.dev.mark8ly.com`. The store URL is `{slug}-admin.dev.mark8ly.com` in development. `version --server` reports both versions, protocol compatibility and the deployed source revision. Only the canonical admin host serves the bearer bridge; a tenant host cannot impersonate the identity provider. Custom merchant admin domains are not supported for CLI login yet.

See the [complete development walkthrough and validation record](../docs/cli/end-to-end-development.md), [replayable demo fixtures](examples/new-demo-store), and [AWS release architecture](../docs/cli/aws-release.md).

See the [complete operation and parameter matrix](../docs/cli/operation-coverage.md) for reproducible transport tests and live acceptance limits.

## Onboard from a workbook

`mark8ly onboard` reads the filled Assisted setup workbook and sets the store up through the same admin API as the app.

```
mark8ly onboard check --file workbook.xlsx [--images ./images]    # offline: validates every tab and cross-reference, no login
mark8ly onboard apply --file workbook.xlsx --images ./images --dry-run   # signed in: shows what would be created
mark8ly onboard apply --file workbook.xlsx --images ./images             # creates it
```

Order: warehouses, categories (parents first), products with variants and options, product images, stock per warehouse, discounts, then return policy and Storefront settings (logo, favicon, hero banner, colours, fonts, footer, search) in one branding update. The hero banner is merged into the store's existing homepage content. Re-running is safe: warehouses (by name), categories (slug), products (code), and discounts (code) that already exist are skipped, and stock is set to the workbook's values. Failures are listed and the command exits non-zero; run it again to retry only what is missing. Rate limits are waited out automatically; a write that is interrupted is not blindly retried.

Not applied yet: Brand / vendor, and category images (the CLI has no category image upload; these are listed as skipped). The workbook is read without a spreadsheet library, so the CLI stays dependency-free.
