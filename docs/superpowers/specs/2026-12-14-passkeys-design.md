# Passkey sign-in for the seller admin — design

Date: 2026-12-14
Status: approved by the owner, 2026-12-14
Next after this: Face ID unlock for the mobile app, and the how-to videos page
(separate designs).

## Why

Signing in is a chore for sellers on both the web admin and the phone app:
an email and a 12-character password, then often an emailed code or an
authenticator code. A passkey replaces all of that with the device's face or
fingerprint check, and it cannot be phished.

One passkey, saved in the person's Apple or Google account, should work on
the web admin and in the app.

## Goals

1. Anyone who signs in to the admin can sign in with a passkey instead of a
   password, on the web and in the mobile admin app.
2. A passkey sign-in counts as fully signed in: no emailed code and no
   authenticator step afterwards.
3. People are nudged to set one up without being nagged.
4. People can see and remove their passkeys, so a lost phone is handled.

## Non-goals

- Removing passwords, Google sign-in or Apple sign-in. A passkey is an extra
  way in; nobody is forced onto it.
- Passkeys for shoppers on storefronts.
- Passkeys on a store's own custom admin domain (`admin.<their-domain>`).
  See "Where passkeys work".
- Face ID unlock of an existing app session. That is the next design.
- Managing passkeys (list, rename, remove) inside the phone app. The app can
  sign in with one and create one; managing them is on the web.

## Anti-goals

- A passkey sign-in that grants anything a password sign-in would not. Roles,
  store access, disabled accounts and revoked sessions apply exactly as now.
- Any new second step, popup or prompt on sign-in for people who do not want
  passkeys.
- Credential material (private keys) ever reaching our servers. Only public
  keys are stored, as WebAuthn intends.

## Who

Every role that signs in to the admin: owners, admins, staff, viewers and
cashiers. A passkey only changes how a person proves who they are, never
what they can do.

## How it gets made (decided)

**Our own WebAuthn, not Cognito's passkeys.** *(My call.)* Sign-in today
already runs through our own code in marketplace-api: we check the password
with Cognito, throw Cognito's tokens away and mint our own session; the
second step (TOTP, new-device email code) and Google sign-in are also ours.
Cognito's passkey registration needs a Cognito access token for the user,
which we do not keep, and Google-only accounts never have one. Running
WebAuthn in marketplace-api, with a maintained Go WebAuthn library, lets a
passkey sign-in feed the same session path every other method uses. Cognito
pool settings do not change.

Cost of this call if wrong: we own credential storage and the WebAuthn
checks. The library does the cryptography; we store public keys.

## Design

### Where passkeys work

Passkeys are registered to the relying party `mark8ly.com` (production) and
`dev.mark8ly.com` (development). That covers `admin.mark8ly.com` and every
`{slug}-admin.mark8ly.com` store address.

On a custom admin domain, the browser would refuse a `mark8ly.com` passkey,
so the passkey button and prompts are hidden there; people sign in as today.

The web sign-in accepts only the admin addresses, never `mark8ly.com` itself
or the Android app's origin. Even so, `mark8ly.com` must stay free of
third-party or user-supplied script, because the iOS app's passkey origin is
`https://mark8ly.com`.

### Signing in

**Web.** The sign-in page gets a **Sign in with a passkey** button above the
email and password. The email field also lets the browser offer a saved
passkey as the person starts typing (WebAuthn autofill), so most people never
look for the button. No email needs typing first: passkeys are stored on the
device as discoverable credentials.

**App.** The same button on the app's login screen shows the phone's own
Face ID or fingerprint sheet.

**After a successful passkey check**, the server:

- finds the person from the passkey, and refuses if the account is disabled,
  exactly like the Google path does;
- skips the TOTP step and the new-device email code;
- still sends the new-device alert email, if the device is new, so a person
  still hears about a sign-in from somewhere unfamiliar *(my call)*;
- mints the session the same way as every other method, with sign-in method
  `passkey`, and records `user.signed_in` with `method: passkey`;
- lands the person on the dashboard, or on the store picker if they belong to
  more than one store, as after a password.

User verification (face, fingerprint or device PIN) is required on every
passkey sign-in. That is what makes skipping the second step safe.

### Getting a passkey

**Prompt after sign-in.** Just after a person signs in by any method other
than a passkey, on a device where passkeys are supported and the person has
none for this browser or app, show a one-time card: "Sign in faster next
time with Face ID or your fingerprint." with **Set up** and **Not now**.

- **Not now** hides it on that device for 30 days. It is then shown once
  more. After a second **Not now** it is never shown on that device again.
- Never shown to someone who already signed in with a passkey on that device.
- Remembered per device (browser storage on the web, secure storage in the
  app), not per account. *(My call.)*

**Settings.** Settings → Security gets a **Passkeys** section: each passkey
with a name, when it was added and when it was last used, plus **Add a
passkey** and **Remove**. The name defaults to what the browser or device
reports (for example "iCloud Keychain" or "Google Password Manager") and can
be renamed.

**Adding a passkey needs a recent sign-in.** If the session's last full
sign-in was more than 15 minutes ago, the person signs in again before adding
one. *(My call.)* The prompt after sign-in always qualifies.

**Removing** a passkey takes effect at once: it can no longer sign in, and
every web session and app sign-in that it started is signed out too, so
removing the passkey of a lost phone also logs that phone out. Each session
therefore records which passkey created it, if any. *(My call.)* Removing the
last one is allowed: password or Google still work.

**Adding a passkey sends an email**, "A passkey was added to your Mark8ly
account", naming the device and time, with a link to Settings → Security.
Same sender and template system as the new-device alert. *(My call: someone
who steals a password and gets past the email code could otherwise add a
passkey silently and skip the second step from then on.)*

**A password reset removes all of the person's passkeys** and says so on the
"Password updated." screen. A reset is what someone does when they think
their account is compromised, and a passkey an attacker added must not
survive it. *(My call.)*

**Limit:** 10 passkeys per person. *(My call.)*

**Demo accounts** cannot add passkeys, and never see the card: they are
shared by prospects, and a stranger's passkey must not be able to sign in to
them. *(My call.)*

**How the card decides "none on this device".** The server cannot know which
passkeys are on which device, and passkeys sync between a person's devices.
So the card is decided per device only: it shows unless this device has
already signed in with, or set up, a passkey, or the person said **Not now**
as above. Registration passes the person's existing passkeys as excluded, so
if a synced one is already on the device the browser declines and the card
says "You already have a passkey on this device" and stops showing. *(My
call.)*

### Mobile app

- iOS: the app gets the `webcredentials:mark8ly.com` associated domain, and
  `mark8ly.com` serves `/.well-known/apple-app-site-association` with the
  admin app's ID under `webcredentials`. The onboarding app serves
  `mark8ly.com`, so the file is served from there. The existing `applinks`
  file on `admin.mark8ly.com` is unchanged.
- Android: `mark8ly.com` serves `/.well-known/assetlinks.json` granting the
  admin app `get_login_creds`, using the app's signing certificate
  fingerprint.
- Development builds (`development`, `dev-testflight`, `local-sim` in
  `eas.json`) work against development: the app also declares
  `webcredentials:dev.mark8ly.com`, `dev.mark8ly.com` serves its own two
  files (with the development signing fingerprint for Android), and the app
  picks its relying party from its build's API address. *(My call: otherwise
  the app flow could only ever be tested in production.)*
- Both files must be served directly, with no redirect. `mark8ly.com` answers
  paths itself today (no redirect; `/.well-known/apple-app-site-association`
  is currently a 404), so the onboarding app adds the routes.
- The app needs a native passkey module, so this ships in a store release.
  The web ships first; the app follows once that release is approved.
- The app's API endpoints mirror the web ones, under the mobile auth routes,
  and return the app's own tokens like the other mobile sign-in methods.

### Server

- A table of passkeys: person (user id), credential id, public key, signature
  counter, the authenticator's model id where given, transports, name,
  created and last-used times.
- Endpoints, for web and mobile: start and finish registration (signed-in
  only), start and finish sign-in (public, rate-limited like password
  sign-in), list, rename and remove (signed-in only, own passkeys only).
- The short-lived challenge for each ceremony is stored server-side and used
  once.
- Audit events: `user.passkey_added`, `user.passkey_removed`, and
  `user.signed_in` with `method: passkey`.
- Removing a person from a store, or disabling their account, needs no
  passkey change: sign-in already refuses them, and their passkeys simply
  stop being useful.

### Google-only accounts

A person who switched to Google-only sign-in has no password. They can still
add and use a passkey. *(My call, at the owner's request.)* Google-only
exists to take the password, the phishable way in, out of the account. A
passkey cannot be phished, so it keeps that intent while giving them a
faster way in. Removing their last passkey leaves Google as before.

## Constraints

- New routes follow the route manifest and conformance rules
  (`route-manifest.json`, `admin-conformance.json`, `route_parity_test.go`).
- No secrets are involved; the relying party ID and allowed origins are
  config, per stage.
- Sign-in endpoints keep the existing rate limiting, logging rules (no
  personal data in logs) and anti-enumeration behaviour.
- The web admin's canonical and slug hosts share the `mark8ly.com` relying
  party; allowed origins are exactly those hosts for the stage.

## Left to the builder

- Which Go WebAuthn library, and which React Native passkey module.
- Table and column types, migration numbers, endpoint paths.
- Where the challenge is stored (database row or existing cache).
- Card and Settings layout and copy, within the admin's voice.
- How "recent sign-in" is tracked if the session does not already carry the
  sign-in time.

## Tests

- Sign-in with a passkey skips TOTP and the email code, and mints a session
  with method `passkey`.
- A passkey for a disabled account, or a removed passkey, cannot sign in.
- A challenge cannot be reused or used after it expires.
- A passkey sign-in without user verification is refused.
- Registration without a recent sign-in is refused.
- Removing a passkey signs out the sessions it started, and only those.
- Adding a passkey sends the email; a password reset removes all passkeys.
- Demo accounts cannot register a passkey and never see the card.
- One person cannot list, rename or remove another person's passkeys.
- The prompt: shown on first eligible sign-in, hidden for 30 days after
  **Not now**, shown once more, then never; never shown after a passkey
  sign-in; hidden on custom admin domains.
- Multi-store people reach the store picker after a passkey sign-in.

## Open questions

None.
