# Mark8ly application secrets

This branch (`aws`) targets AWS. Until cutover, `main` still runs on GKE under the
OpenBao rules; those keep applying there.

Use AWS SSM Parameter Store `SecureString` (KMS-encrypted) for application
credentials, at `/mark8ly/<stage>/<name>`.

Seller-owned credentials (payment gateway, carrier and tax keys a seller enters)
are stored encrypted in the database, in the `*_encrypted` columns, through
marketplace-api's `internal/carriersecrets` (`SHIPPING_SECRET_STORE=inline`,
AES). The key that encrypts them is an application credential:
`/mark8ly/<stage>/marketplace-api/encryption-key` in SSM. Never store a
seller credential in plain text, and never return one to a client in full.

The exception is the Shippit test connection on development, which writes
`/mark8ly/development/tenants/<tenant-id>/shipping/…` through its own
provisioner role. Only that path pattern, enforced in code, uses SSM for a
seller credential.

Production and development live in separate AWS accounts, so stages are isolated
by account as well as by path. Grant each function read access to only the paths
it uses, never a wildcard over `/mark8ly/*`. Application roles never get
`ssm:PutParameter` or `ssm:DeleteParameter`, and never read the migration
database user's credentials.

Do not create Mark8ly application credentials anywhere else (environment files,
Lambda environment variables in plain text, source) and do not fall back to
in-memory credential storage in production. Keep payloads out of logs, files,
source, and CLI args: set values through the console or from stdin, not as
`--value` on the command line.

Moving a credential from OpenBao to SSM is a storage-only migration: copy it
unchanged, verify every consumer reads it from SSM, then retire the original.
Do not rotate credentials as part of that move.
