# Mark8ly CLI

```sh
make cli-build
./cli/bin/mark8ly login https://wear-your-art-admin.mark8ly.com
./cli/bin/mark8ly status
./cli/bin/mark8ly stores
./cli/bin/mark8ly get 'products?limit=20'
./cli/bin/mark8ly logout
```

`login` opens the canonical admin in your browser. Use your normal password or Google sign-in, complete any email/authenticator challenge, then approve **Connect CLI**. The CLI receives the credential automatically. An existing completed browser session can proceed directly to approval. The browser and CLI must run on the same machine.

The store URL selects the store slug. Production uses `https://admin.mark8ly.com`; development uses `https://admin.dev.mark8ly.com`. The admin app provides `/api/cli/context`, `/api/cli/stores` and store-scoped reads through `/api/cli/stores/:id/...`. It calls the existing IAM-protected API on behalf of the verified user. No public Go function URL or legacy GIP/Zitadel credential is needed.

Before opening the browser, the CLI checks the connection page's `X-Mark8ly-CLI-Protocol: 1` header and the context route's unauthenticated 401. Old deployments report `browser_login_unavailable` or `cli_api_unavailable` (exit 5). An explicit `--login-origin` bypasses only this availability check for local integration tests.

## Permissions and credentials

Approval issues an encrypted, audience-bound grant for one store and at most one hour. Reads revalidate the parent session and current store membership; resource permissions still come from the existing admin API. The underlying session is sealed inside the grant and cannot be used as a raw browser cookie. Tokens, passwords and cookies never enter browser URLs. The callback encrypts the grant to the CLI's temporary RSA key and validates origin, one-time state, target and expiry.

This release reads data. Store setup writes, independently revocable grants, automatic refresh and cross-tenant selection are not implemented. `stores` returns the grant's selected store. `use` can select that store by slug or ID; to connect another store, run `login` with its admin URL. Custom admin domains are not supported on the AWS connection: use `{slug}-admin.mark8ly.com`.

`logout` removes the local credential; it does not revoke an already copied grant. Grants expire after one hour or when the parent session expires; removed membership is checked on the next read. Re-run `login` when necessary. Credentials are plaintext in a private local `session.json` (0600, containing directory 0700), not an OS vault. On macOS: `~/Library/Application Support/mark8ly`. Use `MARK8LY_CONFIG_DIR` for an isolated private directory. Symlink or public credential files are rejected.

## Agents and advanced use

Output is JSON. Errors use `{error:{code,message,http_status?}}` on stderr. Browser progress and its public sign-in URL also go to stderr. Agents may use the same commands after the user completes browser login. Never print or commit credentials.

`--no-browser` prints the connection URL and waits; it is not a remote SSH device flow. `--token-stdin` imports an already issued Mark8ly CLI grant explicitly. It does not ask users to copy identity-provider tokens. Legacy command names (`auth login`, `auth status`, `stores list`, `api get --path ...`) remain aliases.

Common exits: 0 success, 2 invalid input, 3 unauthenticated/expired/cancelled, 4 forbidden/context changed, 5 missing route/store, 6 network/timeout, 8 subscription restriction, 9 rate limit.

## Local validation

```sh
make cli-smoke cli-check
(cd cli && GOWORK=off golangci-lint run ./...)
npm run check-types --workspace @mark8ly/admin
npm run build --workspace @mark8ly/admin
make cli-browser-test
```

CLI tests require Node with TypeScript stripping for the real WebCrypto-to-Go compatibility check. Browser tests require repository npm dependencies and Playwright Chromium; `MARK8LY_CHROMIUM_PATH` can select an installed Chromium. They run the actual Next app, credential encryption, CLI callback and API bridge against synthetic login/session/API decisions. They do not prove a real Cognito account can authenticate in production.

See [release and security notes](../docs/cli/aws-release.md).
