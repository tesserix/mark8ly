# OpenFGA Authorization Model

Minimal model for the onboarding-only first slice. Grows when admin and
storefront port.

## Types

- `user` — anyone who can authenticate
- `tenant` — a Mark8ly merchant tenant
  - `member` — a user who belongs to the tenant
  - `owner` — a user who owns the tenant (set during onboarding completion)

## Tuples written during onboarding

When an onboarding session completes, the platform routes (formerly
platform-api) write:

```
user:<gip-uid> owner tenant:<tenant-id>
user:<gip-uid> member tenant:<tenant-id>
```

Both tuples are written via the **outbox pattern** in the same DB transaction
that creates the tenant row, so they can never be lost (see
`docs/planning/04-auth-and-authz.md`).

## Who reads it

marketplace-api answers this model two ways: through OpenFGA when
`AUTHZ_BACKEND=fga` (GKE), and from Postgres when `AUTHZ_BACKEND=postgres`
(AWS and the `make dev` stack), where `internal/authz/pg/roles.go` is
hand-derived from this file. The local stack no longer runs OpenFGA.
