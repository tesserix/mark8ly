# Custom domains on AWS

Custom domains serve a store's storefront. The platform admin URL remains the
management address; registering `example.com` does not provision
`admin.example.com`.

## Connect through the website

1. Open **Settings → Domains**. **Cloudflare (auto)** is first and selected by
   default. **Manual (CNAME)** is the second option.
2. Enter the domain and a Cloudflare token with **Zone → Zone → Read** and
   **Zone → DNS → Edit**, limited to that domain's zone.
3. Add the domain. The API saves the tenant/store mapping and completes the DNS
   write before responding. It creates a DNS-only CNAME to the stage's edge and
   an `_cf-challenge.<domain>` TXT record containing the CloudFront connection
   group's routing endpoint. The TXT record is necessary for flattened apex
   domains; matching records are reused on retries.
4. The existing background worker retries setup every minute. It verifies DNS,
   provisions the CloudFront distribution tenant, checks certificate issuance,
   and attaches the issued certificate. The page refreshes progress every ten
   seconds. **Verify** and **Refresh SSL status** remain available for immediate
   retries. Closing the page does not stop setup.
5. Once HTTPS is ready, the saved credential is discarded. The website shows
   **Setup token removed**. A future Cloudflare DNS change needs a new token.

For manual setup, publish the records displayed by the API/UI: the Mark8ly TXT
ownership proof, CNAME/ALIAS routing record, and CloudFront ownership TXT record.
Keep Cloudflare records DNS-only. A flattened apex must include the CloudFront
ownership TXT record. No Cloudflare API token is needed for manual setup.

## API lifecycle

All merchant operations remain authenticated and scoped to the selected store:

| Method | Store-relative endpoint | Behavior |
| --- | --- | --- |
| GET | `domains` | Persisted domain, DNS, SSL and certificate state |
| POST | `domains/validate` | Validate the domain before adding |
| POST | `domains` | Save mapping and register automatic DNS synchronously |
| POST | `domains/:id/verify` | Recover incomplete registration and verify DNS |
| POST | `domains/:id/refresh-status` | Retry certificate setup, attach it and discard the token |
| DELETE | `domains/:id` | Disconnect the domain and deprovision its CloudFront tenant |

These are under `/api/v1/admin/stores/:storeId/`. Add accepts `domain`,
`dns_method` (`cloudflare` or `manual`), and `cf_api_token` for Cloudflare setup.
Responses expose `cert_status` and the boolean `cloudflare_token_stored`, never
credentials or their encrypted representation. An accepted request can still
return pending setup or a persisted provider error; inspect its resulting state.

The worker calls the same domain service as these endpoints. Its bounded batch
is limited to records for the current stage’s edge, ordered by update time, runs with a deadline, and prevents overlapping runs
within the worker process. Unfinished DNS/certificate state survives restarts in
RDS. Registration is never delegated to a Lambda goroutine after the response.

## Database, credentials and canonical URLs

`custom_domains` is the authoritative RDS mapping of `tenant_id`, `store_id` and
`domain`. Cloudflare credentials use the existing AES encrypted inline secret
store on AWS (`cf_api_token_encrypted`), with the encryption key supplied through
the application's managed secret configuration. Tokens are never returned by
this API or written to logs.

After the certificate is issued and attached, the service destroys the secret
reference and clears the database credential field. Pending setup retains it
only to permit retries. Updates cannot reintroduce a cleared credential, and a
late worker update cannot recreate a removed domain. Clearing a saved token
does not revoke the token in Cloudflare; its owner can delete it there once
setup completes. Normal database backup/WAL retention still applies to historic
encrypted values.

The platform storefront redirects with HTTP 301 only when the matching
**tenant and store** have a domain with both `status=active` and
`ssl_status=active`. Paths and query strings are preserved. During pending SSL,
the platform storefront remains usable. The custom domain resolves back to the
same store; unrelated tenants cannot take over the mapping.

After the token is discarded, disconnecting still removes the platform mapping
and CloudFront tenant, but cannot remove records from Cloudflare without fresh
DNS authorization. The merchant must remove those DNS records at Cloudflare.

## Development verification

Verified development target: AWS account `737498657979`, region `ap-south-1`.
The configured edge is `edge.dev.mark8ly.com`; CloudFront control-plane calls
use `us-east-1`. Production uses its own account/configuration and requires a
separate approved promotion.

For `new-demo-store`, connection/retry actions were performed through
`https://new-demo-store-admin.dev.mark8ly.com/settings/domains`.
`https://fanzonebattleground.com/` loads the New Demo Store over verified HTTPS,
and the platform storefront redirects to the corresponding custom-domain path.

Local checks include Go race tests for registration, certificate recovery,
credential disposal and automatic reconciliation; real PostgreSQL regressions
for canonical URL readiness and stale credential updates; Admin settings tests,
typecheck and ESLint; and the generated CLI contract/smoke/check targets.

When troubleshooting, check the persisted certificate state and provider error,
then DNS through independent resolvers. Negative DNS caching can outlive a
successful DNS write. Do not publish or log a token while diagnosing it. The
CloudFront-managed certificate renews without retaining the Cloudflare token.
