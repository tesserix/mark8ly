# Accept Stripe payments in a Mark8ly store

Use this guide for **customer checkout**. Your Mark8ly subscription and its billing webhooks are separate. Sign in as the **store owner** and check the store name and country first.

| Goal | Start here |
| --- | --- |
| Create a Stripe account or link an existing one without handling keys | [Guided setup in admin](#guided-setup-in-admin) |
| Connect an existing Stripe sandbox with a restricted key | [Admin key setup](#admin-key-setup) or [CLI key setup](#cli-key-setup) |
| Continue an existing setup or check an order | [Verify checkout](#verify-checkout) |

Choose **one** connection method per store. A key save can replace a Connect account. Approving Connect can replace saved keys. If Stripe is already configured, verify it first. Leave a working connection in place unless you intend to switch.

## Guided setup in admin

1. **Get ready.** Open **Settings → Payments → Stripe → Set up Stripe**. For a configured store, choose **Edit**. Have your Stripe sign-in ready. For a new account, Stripe may request business details, proof of identity and bank details for payouts. Select **Continue**.
2. **Connect your account.** Choose **Connect with Stripe**. If switching from keys, review the replacement warning first. Sign in or create an account on Stripe, select the correct business and approve access. Complete any verification on Stripe. Use the same browser and store session for the return to Mark8ly.
3. **Verify your account.** The Stripe card reopens after the redirect. Check the connected account ID and **Test** or **Live** mode. Select **Verify connection**. This checks the connected account ID and whether Stripe has enabled charges and payouts. Check the [Stripe Dashboard](https://dashboard.stripe.com/) separately for any outstanding requirements for payments and payouts.

Connect uses the platform’s webhook. Skip the key setup sections. If interrupted, reopen **Edit** and check the saved account before restarting. If access was revoked, use **Reconnect Stripe**. If the return fails, sign back into the correct store and start a fresh connection. Never paste authorization codes or callback URLs into the CLI.

Connect is enabled in the development environment. Availability depends on the deployment and store country. When only **Add credentials** is offered, use the key flow. If Stripe is absent entirely, check the store’s supported providers.

## Prepare a sandbox key

For the key flow, finish creating your account on Stripe first. In the [Stripe Dashboard](https://dashboard.stripe.com/), select the correct business and sandbox. Open **Developers → API keys** and create a dedicated restricted test key for this store. Give it **Write** access to **Checkout Sessions** and **Webhook Endpoints and Event Destinations**. These permissions cover the tested checkout and webhook setup. Refunds or other operations may need additional permissions.

Use a restricted test key (`rk_test_`) or a secret test key (`sk_test_`). A publishable key (`pk_`) cannot create Checkout Sessions. A webhook signing secret (`whsec_`) is a different credential. Keep secrets in a password manager. Never put them into command arguments, shell history, screenshots, tickets or source files.

**Before saving**, check Stripe’s event destinations for the exact store URL. If one already exists and Mark8ly lacks its signing secret, setup stops. Supply its current signing secret through the admin form. Stop if the endpoint belongs to another integration.

## Admin key setup

1. Choose **Settings → Payments → Stripe → Set up Stripe** or **Edit**. Expand **Advanced · Configure API keys**. If Connect is unavailable, open **Add credentials**.
2. Choose **Test mode** and enter the sandbox key in **Secret API key**. For a new endpoint, leave **Webhook signing secret** untouched. Mark8ly attempts to create the endpoint and save its signing secret. For an existing endpoint, use its matching signing secret.
3. Tick **Active** on the development store and select **Save configuration**. Refresh the page. Check the staff notification and [verify checkout](#verify-checkout).

## CLI key setup

The CLI configures a store that already has a Stripe account. Stripe account creation, authorization and identity verification happen in the browser. For Connect, use the guided steps above, then use the read-only commands below to confirm the result.

### 1. Connect to the right store

[Install the CLI](../../cli/README.md). From a development checkout you can instead run `make cli-build` at the repository root and use `export PATH="$PWD/cli/bin:$PATH"` for this terminal. Use the store’s admin URL. The following example targets New Demo Store on development.

```sh
mark8ly login https://new-demo-store-admin.dev.mark8ly.com
mark8ly status
mark8ly version --server
mark8ly get settings/supported-providers
mark8ly get settings/payments
mark8ly schema settings/payments --json
```

Approve **Allow store configuration** in the browser. Advanced operations are unnecessary for this setup. Confirm the selected store, development API origin and Stripe availability. If you see an existing Stripe configuration, continue to verification or use **Edit** in admin to review switching. Do not run a setup script to check credentials.

### 2. Save a new sandbox connection

Run this in an interactive macOS or Linux terminal with Python 3. It uses the CLI’s JSON output, prompts without echoing the key and sends JSON to `mark8ly request PUT settings/payments/stripe --file -` through stdin. It refuses a different store, a live key or an existing Stripe configuration. For another development store, change the expected slug and login URL together.

```sh
python3 - <<'PY'
import getpass, json, subprocess, warnings
warnings.simplefilter("error", getpass.GetPassWarning)
expected = "new-demo-store"

def cli(*args, body=None):
    result = subprocess.run(
        ["mark8ly", "--json", *args], capture_output=True, text=True,
        input=json.dumps(body) if body is not None else None,
    )
    if result.returncode:
        raise SystemExit("CLI request failed. Check login, owner access and saved settings before retrying.")
    data = json.loads(result.stdout)
    return data.get("response", data)

session = cli("status")
if session["store"]["slug"] != expected or session["api_url"] != "https://admin.dev.mark8ly.com":
    raise SystemExit("Unexpected store or environment. Check mark8ly status.")
if any(row["provider"] == "stripe" for row in cli("get", "settings/payments")["data"]):
    raise SystemExit("Stripe already configured. Verify it or review Edit in admin.")
key = getpass.getpass("Stripe sandbox key (hidden): ").strip()
if not key.startswith(("rk_test_", "sk_test_")):
    raise SystemExit("Expected a sandbox secret or restricted key.")
saved = cli("request", "PUT", "settings/payments/stripe", "--file", "-",
            body={"api_key": key, "mode": "test", "is_active": True})
print("Mode", saved["data"]["mode"], "Active", saved["data"]["is_active"])
print("Webhook", saved.get("webhook_status", "unconfirmed"))
PY
```

Stripe uses the `api_key` field. Omit `secret_key`. Omitting `webhook_secret` preserves a stored value, while sending an empty string explicitly clears it. The generic schema examples contain placeholders.

### 3. Check what was saved

```sh
mark8ly get settings/payments
```

Look for `provider=stripe`, `connection=keys`, `mode=test`, `is_active=true` and a populated masked `webhook_secret`. Connect accounts show `connection=connect` and a `stripe_account_id` instead. Do not share raw command output.

| Webhook result on key save | What to do |
| --- | --- |
| `created` | Confirm the new destination is enabled in the same sandbox. |
| `unchanged` | Check that the existing endpoint and signing secret still match. |
| Existing destination without a saved secret | Use the matching signing secret in admin. Mark8ly leaves the destination in place. |
| Save failed or status missing | Check the saved configuration, Stripe permissions and destination before retrying. Stripe may have created the destination even if saving the credentials failed. |

## Verify checkout

1. **For key connections**, check **Stripe → Workbench → Webhooks** in the same sandbox. The development destination is `https://api.dev.mark8ly.com/api/v1/webhooks/<store-slug>/stripe`. Replace the slug with the store slug, without the admin suffix. For other deployments confirm the public API base with the operator. Check for one enabled destination with these events.
   - `checkout.session.completed`
   - `payment_intent.succeeded`
   - `payment_intent.payment_failed`
   - `charge.refunded`
2. Confirm **Test** mode in Mark8ly. On the storefront, add an in-stock item, enter a test address, choose an available delivery method, select **Stripe** and place the order. Manual delivery works for a payment-only test. CLI-created orders skip the storefront checkout flow.
3. Confirm Stripe Checkout shows **Sandbox** or **Test mode** before entering [Stripe’s test card](https://docs.stripe.com/testing) `4242 4242 4242 4242`, a future expiry and any three-digit CVC. Use synthetic buyer details. Never enter test cards on a live checkout.
4. Confirm **Paid** in the storefront and **Orders** in Mark8ly. In **Stripe → Transactions**, find **Succeeded** and match the order number, currency and total including tax and delivery. A saved key or a successful **Test connection** alone cannot prove payment processing.
5. When finished with the CLI, use `mark8ly logout` to remove the local session. This leaves the store connection in place.

## Production owner setup

After production promotion, sign in to the intended production store. Open **Settings → Payments → Stripe → Add credentials**. Use a dedicated restricted **live** key with the permissions above. Save with **Active** off first. Confirm the live destination at `https://api.mark8ly.com/api/v1/webhooks/<store-slug>/stripe` and use **Test connection**. Reopen **Edit**, re-enter the key, leave the stored signing secret untouched and enable **Active** only when ready to charge real customers.

For CLI setup, log in to the production admin URL and verify the store and API origin with `mark8ly status`. Use the same stdin request shape with `mode` set to `live`, a dedicated live key and `is_active` initially set to `false`. The sandbox script intentionally refuses production. Use the web form to verify and activate. Never use a test card in live mode.

## What Mark8ly stores

On AWS, the web form and CLI use the same store settings API. A dedicated provisioning service saves the key and webhook signing secret as encrypted tenant and store specific SSM parameters. The database stores references, connection type, mode, active status and timestamps. A failure before the database save keeps the previous configuration. A Stripe destination or an unused encrypted parameter can still exist after a failed save. Check before retrying.

Staff notifications report saved, paused or failed setup. For key connections, **Test connection** checks access to the saved credentials and verifies that the Stripe destination is enabled and subscribed to the required events. Only a signed delivery and matching paid order verify the full flow.

New storefront webhook history records event ID, provider, type, status, timestamps, store ID and a valid order ID when available. It excludes raw request bodies, customer details, arbitrary metadata and client secrets. Payment records keep the provider transaction reference for reconciliation and refunds. Existing records follow their retention policy.

## If setup stops

- **CLI 401 or expired grant** — log in again. For a CloudFront 403 on the login page, update the CLI and check `mark8ly version --server`. Older builds included the full loopback callback URL.
- **Save denied** — verify the owner role and configuration permission. Confirm Stripe is offered for the store country.
- **Checkout fails before card entry** — check the sandbox, key type and Checkout Sessions permission. A demo placeholder cannot process payments.
- **Stripe succeeded but the order is pending** — avoid paying again. Compare the order number, review webhook delivery attempts and check the signing secret for that exact destination. A successful HTTP response alone does not prove the order was updated. For Connect, ask the platform operator to check the Connect webhook.
- **Preparing to go live** — keep development in test mode. In the intended production store, complete Stripe’s business verification, confirm payments and payouts are enabled, and check the live account, live mode and live webhook separately. Sandbox credentials and signing secrets cannot be reused.

See [Stripe API keys](https://docs.stripe.com/keys), [Stripe webhooks](https://docs.stripe.com/webhooks) and [Stripe Connect authorization](https://docs.stripe.com/connect/oauth-standard-accounts).
