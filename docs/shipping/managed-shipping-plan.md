# Mark8ly managed shipping

## Product contract

Mark8ly shipping is a permanent, platform-owned connection automatically available
for supported store countries. Merchants do not supply, see, replace, deactivate
or delete its credentials. Missing platform configuration or warehouse information
must appear as setup pending, never as a promise that shipping is ready.

Merchants can additionally connect supported carrier accounts and arrange manual
courier delivery. Country eligibility applies to both sources. Development offers simulated ShipStation V2 through the ShipEngine connection
in all supported markets. India also has simulated Delhivery.
Direct Australia Post and DHL adapters require their official API contracts and
sandbox accounts; adding a name or URL must never advertise API support.

## Implementation

Extend the existing shipping module, keeping rates, labels, pickup, cancellation,
returns and tracking on its Carrier contract and optional capability interfaces.
Use reserved `mark8ly_` connection identifiers, distinct from merchant provider
identifiers. The provider resolver maps these to existing concrete adapters.
Platform connections are computed from deployment-owned configuration and a
store-scoped warehouse; no shared plaintext or duplicate carrier credential rows.
Persist the connection identifier on orders and shipments so account selection
survives later merchant configuration changes. Encode connection identity in
checkout service selections and revalidate the selection server-side.

Read platform credentials only from explicitly configured SSM SecureString names.
Application access is GetParameter-only, scoped to those exact names. Never put
credentials in a merchant response, environment config, logs, source or fixtures.
Existing merchant credential storage is a separate legacy path; AWS migration to
a credential-writer boundary must precede enabling new tenant credential writes
there, since application roles must not receive SSM PutParameter/DeleteParameter.

Keep Mark8ly shipping visible when merchants choose their own delivery. Preserve
existing delivery preferences during rollout. Labels remain an explicit merchant
action: integration does not authorize postage purchases on order creation.

## Validation and rollout

1. TDD for country routing, reserved ownership, connection coexistence and invalid
   configuration. Component tests for permanent built-in cards and manual options.
2. Test request/response contracts for rates and provider selection; use real local
   Postgres for store/warehouse isolation and existing shipment lifecycle flows.
3. Run affected Go suites, race checks, vet/build and frontend types/lint/build.
4. Provision only verified development sandbox credentials through SSM using an
   operator; verify cloud account and exact parameter grants before deployment.
5. Create synthetic AU and IN orders, quote rates, generate sandbox labels, check
   tracking/replay and cancellation. Record provider limitations and evidence.
   An HTTP test server establishes adapter contracts, not sandbox acceptance.

## Provider/account decisions before live activation

Confirm ShipEngine's multi-merchant account arrangement, postage billing and
refund attribution. Confirm Delhivery's platform account, per-store warehouse
registration and sandbox capability. Add direct adapters only against official
provider contracts with adverse-path and sandbox evidence. No production rollout,
credential rotation or database migration is included in development activation.
