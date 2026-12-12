# Google-only seller sign-in

Security → Link Google account is an explicit switch to Google-only access.
The user confirms password removal before opening Google. Ordinary Google
login continues to work for existing password accounts; it is not evidence
that password access was removed. Existing accounts must use this conversion
once to retire their password. This avoids silently changing recovery methods
when somebody merely tries another sign-in button.

The backend requires a full session issued within 15 minutes. The OAuth state
binds the flow to that session, browser cookie, PKCE verifier, nonce and
single-use state ID. Google must assert a verified email that resolves to the
signed-in user's existing seller identity. A different Google email, switched
session, expired/tampered state or replay cannot change account credentials.
Linked accounts are pinned to Google's stable subject; later web and native
Google login must match it. Native Apple sign-in cannot bypass Google-only
policy. Existing MFA remains required during login.

`public.seller_google_links` is the durable Google-only policy. Recording the
verified Google subject comes before credential cleanup, so a timeout cannot
leave an account without a usable sign-in method. From that point, the app
refuses password login and both password reset steps, including reset codes
issued before conversion. Unavailable policy storage fails closed.

Cognito has no delete-password API. The adapter replaces the previous password
with a cryptographically random, undisclosed value and records cleanup completion.
It never stores or logs that value. If Cognito is unavailable, Google remains
usable, app password access stays denied, and Security offers a verified retry.
Cognito's public reset API is not the application's authorization boundary:
even a password reset directly there cannot restore password access in Mark8ly.
Cognito ID tokens are not accepted as seller app sessions or mobile tokens.
Existing app sessions are not revoked by this change.

## Release

Migration 000163 adds a new table with a foreign key to `auth_identities` and a
unique Google subject. Existing accounts are not converted by the migration.
Apply the migration before deploying the API; deploy the API before the admin
UI. The down migration works only on an empty table and refuses to remove live
policy. After any conversion, roll forward; downgrading to API code without
these policy checks would re-enable password authentication/reset behavior.

The owning workflow deploys main to development and runs migrations. Obtain
explicit approval for this named migration before merging. Production promotion
and any change to a real user's sign-in methods retain their existing approval
requirements. Development acceptance should use an authorized synthetic seller:

1. Sign in with a password, open Security and confirm the conversion.
2. Cancel Google and select a mismatched account on separate attempts; both must
   preserve the password method and session.
3. Choose the same verified Google email; Security should show Google only.
4. Sign out. Confirm the previous password fails and a pre-conversion reset code
   cannot set a usable password. Forgot-password should keep its generic response.
5. Sign in with Google, including configured MFA, and confirm store access.
6. Exercise native Google login and refuse a different Google subject/Apple
   identity for this Google-only seller.

Local tests use a scratch Postgres database, verified-token test servers,
Cognito test doubles and rendered React components. These establish owned
contracts; they do not prove a live Google/Cognito account conversion.
