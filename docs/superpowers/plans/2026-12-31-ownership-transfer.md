# Store Ownership Transfer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The owner of a store can hand it to one of its admins without contacting support. Billing, domains, app credentials and account deletion move to the new owner, and the old owner becomes an admin.

**Architecture:** A new `ownership_transfers` table in the platform database holds one active transfer per tenant. The service lives beside invitations in `internal/platform/invitation` and reuses that package's token, email, audit and authz plumbing. Accepting swaps `tenants.owner_*` in one transaction that also enqueues a `tenant.owner_transferred` outbox event. The event's idempotent handler swaps the authz tuples and updates the billing email on the marketplace side; the handler runs once inline after commit, and the outbox drainer retries it.

**Tech Stack:** Go (gin, gorm, golang-migrate) in `services/marketplace-api`; Next.js admin in `apps/admin`; `@tesserix/web` components.

**Spec:** GitHub issue #1699 (body and the 31 Dec 2026 scope comment). The comment overrides the body in two places: the owner re-confirms with an email code, and the old owner always becomes an admin.

## Global Constraints

- Only the current owner can start or cancel a transfer. Only an admin of the same tenant with an accepted invitation can receive one. Both rules are enforced on the server.
- The new owner must accept within **7 days**. Until then nothing changes.
- The re-confirmation code has **6 digits**, is stored as a bcrypt hash, expires after **10 minutes** and allows **5 attempts**. On the 5th wrong attempt the transfer is cancelled.
- The old owner always becomes an admin.
- The subscription and the Stripe customer stay with the store; only the billing contact email changes. No charge, trial or plan change.
- Payment and shipping accounts the seller connected are not touched. The confirm dialog says so.
- One email can own one tenant (`tenants_owner_email_unique`). A transfer to an admin who already owns another store is refused up front.
- Audit actions: `ownership.transfer_requested`, `ownership.transfer_confirmed`, `ownership.transfer_accepted`, `ownership.transfer_cancelled`, `ownership.transfer_expired`.
- Admin UI: no native `<select>`, no browser alerts; use `useConfirm` and the house modal. Copy is plain and short.
- Never log the code or the token. Tests use synthetic values.

## Review Focus

1. **Authz tuples on two keys.** On the Zitadel path, tuples exist under both the email and the uid (`invitation/service.go:441-471`). A swap that writes only one key leaves the old owner as owner under the other. The handler test asserts both keys.
2. **Leftover owner tuple.** `UpdateMemberRole` leaves the old tuple in place and `GetRole` returns the highest, so the old owner keeps owner powers unless `DeleteTuple(...,"owner",...)` runs. A test asserts `GetRole(old) == admin` after the handler runs.
3. **Owner changed between confirm and accept** (for example, support moved it). Accept re-reads the owner under `FOR UPDATE` and refuses if `owner_user_id != from_user_id`.
4. **Accepting someone else's transfer.** The token alone is not enough: the signed-in uid and email must match `to_user_id`/`to_email`.
5. **Handler re-run.** The outbox may deliver twice. Every step in the handler is idempotent, and a test runs it twice.

---

### Task 1: Migration, model and repository

**Files:**
- Create: `services/marketplace-api/internal/platform/migrations/000028_ownership_transfers.up.sql`, `.down.sql`
- Modify: `services/marketplace-api/internal/platform/migrations.go` (`ExpectedSchemaVersion` 27 → 28)
- Create: `services/marketplace-api/internal/platform/invitation/transfer_models.go`, `transfer_repository.go`
- Modify: `services/marketplace-api/internal/platform/tenant/repository.go` (add `SwapOwner`)
- Test: `transfer_repository_test.go`, `tenant/repository_test.go`

**Interfaces:**
- Produces: `type OwnershipTransfer struct{ ID uuid.UUID; TenantID uuid.UUID; FromUserID, FromEmail, ToUserID, ToEmail string; Status string; CodeHash string; CodeAttempts int; CodeExpiresAt time.Time; TokenHash *string; ExpiresAt *time.Time; CreatedAt, UpdatedAt time.Time; DecidedAt *time.Time }`, with status constants `TransferAwaitingCode`, `TransferPending`, `TransferAccepted`, `TransferCancelled`, `TransferExpired`.
- Produces: `TransferRepository` with `Create(ctx, *OwnershipTransfer) error`, `Active(ctx, tenantID uuid.UUID) (*OwnershipTransfer, error)` (returns `nil, nil` when there is none), `ByTokenHash(ctx, hash string) (*OwnershipTransfer, error)`, `Save(ctx, tx *gorm.DB, *OwnershipTransfer) error`.
- Produces: `tenant.Repository.SwapOwner(ctx, tx *gorm.DB, tenantID uuid.UUID, fromUserID, toUserID, toEmail string) error`. It updates only `WHERE id=? AND owner_user_id=?` and returns `ErrOwnerChanged` when 0 rows match.

- [ ] **Step 1:** Write the migration. Columns follow the struct above. Status has a CHECK over the five values. `token_hash char(64) UNIQUE NULL`. Add a partial unique index `ownership_transfers_one_active` on `(tenant_id) WHERE status IN ('awaiting_code','pending')`. Wrap it in `BEGIN/COMMIT`; the down migration drops the table.
- [ ] **Step 2: Failing tests:**
  - `TestTransferRepo_OneActivePerTenant`: a second `Create` with an active status for the same tenant returns an error.
  - `TestTransferRepo_ActiveNoneIsNil`.
  - `TestSwapOwner_RefusesWhenOwnerChanged`: `fromUserID` does not match, so it returns `ErrOwnerChanged` and the row is unchanged.
  - `TestSwapOwner_UpdatesBothColumns`.
- [ ] **Step 3:** Run `go test ./internal/platform/invitation/ ./internal/platform/tenant/ -run 'TransferRepo|SwapOwner'`. Expected: FAIL, undefined.
- [ ] **Step 4:** Implement the code, bump `ExpectedSchemaVersion` and register the model wherever the invitation model is registered.
- [ ] **Step 5:** Run the same command. Expected: PASS. Then run `go test ./internal/platform/...`. Expected: PASS, schema version test included.
- [ ] **Step 6:** Commit `feat(platform): ownership_transfers table and owner swap`.

### Task 2: Transfer service (start, confirm, cancel, get)

**Files:**
- Create: `services/marketplace-api/internal/platform/invitation/transfer_service.go`
- Test: `transfer_service_test.go`

**Interfaces:**
- Consumes: Task 1's repository; existing `FindAcceptedByEmail`, `actorRole`, `newToken`/`hashToken`, `loader.Render`, `sender.Send`, `audit.EmitAsync`, `tenantRepo.OwnerEmailExists`.
- Produces, on `*Service`:
  - `StartTransfer(ctx, tenantID uuid.UUID, actorUID, actorEmail, toEmail string) (*OwnershipTransfer, error)`
  - `ConfirmTransfer(ctx, tenantID uuid.UUID, actorUID, code string) (*OwnershipTransfer, error)`
  - `CancelTransfer(ctx, tenantID uuid.UUID, actorUID string) error`
  - `GetTransfer(ctx, tenantID uuid.UUID) (*OwnershipTransfer, error)`
- Produces the errors `ErrNotOwner`, `ErrTargetNotAdmin`, `ErrTargetIsSelf`, `ErrTargetOwnsAnotherStore`, `ErrTransferActive`, `ErrNoTransfer`, `ErrCodeInvalid`, `ErrCodeExpired`, `ErrTooManyAttempts`.

- [ ] **Step 1: Failing tests** (fakes for repo, authz, sender and audit, following the existing `service_test.go`):
  - `TestStartTransfer_RefusesNonOwner`: admin, staff and viewer callers each get `ErrNotOwner`.
  - `TestStartTransfer_RefusesNonAdminTarget`: a staff target gets `ErrTargetNotAdmin`; a target with no accepted invitation gets `ErrTargetNotAdmin`; nil `AcceptedByUserID` gets `ErrTargetNotAdmin`.
  - `TestStartTransfer_RefusesTargetWhoOwnsAnotherStore`.
  - `TestStartTransfer_RefusesWhileActive`.
  - `TestStartTransfer_EmailsOwnerACodeAndAudits`: template `ownership_transfer_code` goes to the owner email, the stored hash is not the plain code, and `ownership.transfer_requested` is emitted.
  - `TestConfirmTransfer_WrongCodeCountsAndCancelsOnFifth`.
  - `TestConfirmTransfer_ExpiredCode`: 10 minutes and 1 second gives `ErrCodeExpired`.
  - `TestConfirmTransfer_SendsInviteWith7DayExpiry`: status `pending`, `ExpiresAt` is now + 7d, `ownership_transfer_invite` goes to `to_email` with an accept link containing a token whose hash equals `TokenHash`, and `ownership.transfer_confirmed` is emitted.
  - `TestCancelTransfer_OwnerOnly`, and `TestCancelTransfer_PendingEmailsNewOwner`.
  - `TestGetTransfer_LazilyExpires`: a pending transfer past `ExpiresAt` is returned as `nil`, saved as `expired`, and `ownership.transfer_expired` is emitted.
- [ ] **Step 2:** Run `go test ./internal/platform/invitation/ -run Transfer`. Expected: FAIL.
- [ ] **Step 3:** Implement. The code is from `crypto/rand`, a zero-padded 6-digit number hashed with bcrypt. The accept link is `{adminBaseURL}/accept-transfer?token=…`, using the same base URL source as invitation links.
- [ ] **Step 4:** Run the same command. Expected: PASS.
- [ ] **Step 5:** Commit `feat(platform): start, confirm and cancel an ownership transfer`.

### Task 3: Accept, outbox handler and authz swap

**Files:**
- Modify: `transfer_service.go` (add `AcceptTransfer`, `VerifyTransfer`)
- Create: `services/marketplace-api/internal/platform/invitation/transfer_outbox.go`
- Modify: the place where `account.NewTenantDeletedHandler` is registered with the drainer (register the new kind next to it)
- Test: `transfer_accept_test.go`, `transfer_outbox_test.go`

**Interfaces:**
- Produces:
  - `VerifyTransfer(ctx, token string) (*OwnershipTransfer, error)` for the accept page: it returns the store name, the from email and the expiry.
  - `AcceptTransfer(ctx, token, actorUID, actorEmail string) error`.
  - `const OwnerTransferredOutboxKind = "tenant.owner_transferred"`.
  - `NewOwnerTransferredHandler(authz authz.Client, invites Repository, billing billingEmailUpdater) outbox.Handler`, where `type billingEmailUpdater interface{ UpdateBillingEmail(ctx context.Context, tenantID, email string) error }`, a local interface satisfied by Task 4's client method.
- Payload: `{tenant_id, from_user_id, from_email, to_user_id, to_email}`.

- [ ] **Step 1: Failing tests:**
  - `TestAcceptTransfer_WrongUserRefused`: a matching token with a different uid or email gives `ErrTransferNotForYou`, and nothing changes.
  - `TestAcceptTransfer_Expired`: gives `ErrTransferExpired`, the row becomes `expired`, and the audit event is emitted.
  - `TestAcceptTransfer_DoubleAccept`: the second call gives `ErrNoTransfer`.
  - `TestAcceptTransfer_OwnerChangedMeanwhile`: `SwapOwner` returns `ErrOwnerChanged`, the transfer becomes `cancelled`, and the owner is unchanged.
  - `TestAcceptTransfer_SwapsOwnerAndEnqueuesOneEvent`: the tenant row is updated, status is `accepted`, exactly one outbox row is written in the same tx, `ownership_transfer_done` goes to both emails, and `ownership.transfer_accepted` is emitted.
  - `TestAcceptTransfer_CrossTenantTokenCannotTouchOtherTenant`.
  - `TestOwnerTransferredHandler_SwapsTuplesOnBothKeys`: afterwards `GetRole(to)==owner` and `GetRole(from)==admin` for both the email key and the uid key.
  - `TestOwnerTransferredHandler_Idempotent`: running it twice gives the same tuples, and the billing updater is called with `to_email` both times without error.
  - `TestOwnerTransferredHandler_ReturnsErrorOnBillingFailure`, so the drainer retries.
- [ ] **Step 2:** Run `go test ./internal/platform/invitation/ -run 'AcceptTransfer|OwnerTransferred'`. Expected: FAIL.
- [ ] **Step 3:** Implement `AcceptTransfer` as follows:
  1. Look up the transfer by hash.
  2. Check its status and expiry.
  3. Check the uid and email match, case-insensitively.
  4. In a tx: lock the tenant `FOR UPDATE` (pattern from `SnapshotForTeardown`), then call `SwapOwner`, then save the transfer as `accepted`, then enqueue the outbox event.
  5. After commit, run the handler once inline and only log a failure, because the drainer retries.
  6. Send the emails and emit the audit event.

  The handler does these steps, each idempotent:
  - `WriteOwnership` for the to-keys
  - `WriteRole(admin)` for the from-keys
  - `DeleteTuple(owner)` for the from-keys
  - `DeleteTuple(admin)` for the to-keys
  - `UpdateRoleByEmail(from_email, admin)`; a founder has no invitation row, so a not-found result is ignored
  - `billing.UpdateBillingEmail`
- [ ] **Step 4:** Check that the Team list shows the old owner as an admin after the handler runs. Find out how `ListTenantMembers` and the platform members endpoint build their list. If they read invitation rows only, add the old owner through the same path a founder row uses today. Record the finding in the commit message.
- [ ] **Step 5:** Run `go test ./internal/platform/...`. Expected: PASS.
- [ ] **Step 6:** Commit `feat(platform): accept an ownership transfer and swap roles`.

### Task 4: Billing contact on the marketplace side

**Files:**
- Modify: `services/marketplace-api/internal/billing/stripe/customer.go` (add `UpdateCustomerEmail(ctx, customerID, email string) error`)
- Create: the handler for `PATCH /internal/tenants/:id/billing-email`, in the internalsvc handlers next to `tenant_purge.go`
- Modify: the marketplaceapi `VendorClient` (add `UpdateBillingEmail(ctx, tenantID, email string) error`)
- Test: the handler test, a `VendorClient` test with httptest, and a Stripe test against the existing fake

- [ ] **Step 1: Failing tests:**
  - `TestBillingEmail_UpdatesEveryStoreSubscriptionOfTenant` (and no other tenant's).
  - `TestBillingEmail_UpdatesStripeCustomerWhenPresent`.
  - `TestBillingEmail_NoSubscriptionIsOK`, which returns 204.
  - `TestBillingEmail_RejectsBadEmail`, which returns 400.
  - `TestBillingEmail_IdempotentSameEmail`.
  - `TestBillingEmail_NoPlanOrChargeChange`: the subscription's plan, status and period are unchanged.
- [ ] **Step 2:** Run `go test ./internal/handlers/internalsvc/ ./internal/billing/stripe/ -run BillingEmail`. Expected: FAIL.
- [ ] **Step 3:** Implement. Authenticate the route with the same internal-service auth as `tenant_purge.go`. Update `store_subscriptions.email` scoped by `tenant_id`, then update the Stripe customer for each distinct `stripe_customer_id`.
- [ ] **Step 4:** Run the same command, then `go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(billing): update the billing contact when ownership moves`.

### Task 5: HTTP routes and email templates

**Files:**
- Modify: `internal/platform/invitation/handler.go`, adding these routes:
  - `GET|POST|DELETE /internal/tenants/:id/ownership-transfer`
  - `POST /internal/tenants/:id/ownership-transfer/confirm`
  - public `GET /ownership-transfers/verify?token=`
  - public `POST /ownership-transfers/accept`
- Modify: `internal/teamproxy/client.go`, `internal/handlers/admin/team.go` and `handlers/admin/mobile_routes.go`. Add the proxy routes under `/team/ownership-transfer` with `RequireTenantRelation(RoleOwner)` for start, confirm and cancel, and `RoleStaff` for GET. The service re-checks ownership.
- Create: templates `ownership_transfer_code`, `ownership_transfer_invite`, `ownership_transfer_cancelled` and `ownership_transfer_done` in `platform/notification/templates/`, and register them in `admin_registry.go:34`.
- Test: the handler tests and the template render test

- [ ] **Step 1: Failing tests:**
  - Handler status mapping: `ErrNotOwner` → 403, `ErrTargetNotAdmin`/`ErrTargetIsSelf`/`ErrTargetOwnsAnotherStore` → 422 with a `code`, `ErrTransferActive` → 409, `ErrCodeInvalid`/`ErrCodeExpired` → 422, `ErrTooManyAttempts` → 429, `ErrTransferNotForYou` → 403, `ErrTransferExpired`/`ErrNoTransfer` → 410.
  - The response never contains `code_hash` or `token_hash`.
  - Each template renders with its vars, and the registry lists all four.
- [ ] **Step 2:** Run `go test ./internal/platform/invitation/ ./internal/platform/notification/ ./internal/handlers/admin/ -run 'Transfer|Template'`. Expected: FAIL.
- [ ] **Step 3:** Implement. The email copy is short:
  - code: "Your code to transfer {store} is {code}. It expires in 10 minutes."
  - invite: "{from} wants to make you the owner of {store}. Accept by {date}."
  - cancelled: "The transfer of {store} was cancelled."
  - done: "{to} is now the owner of {store}. {from} is now an admin."
- [ ] **Step 4:** Run the same command, then `go test ./...` and the CLI contract regen if routes are in it. Expected: PASS.
- [ ] **Step 5:** Commit `feat(team): ownership transfer routes and emails`.

### Task 6: Admin UI

**Files:**
- Modify: `apps/admin/components/settings/TeamSettings.tsx`. When the viewer is the owner, add a "Make owner" action on admin rows, a pending-transfer banner with a Cancel button, and change the owner row text.
- Create: `apps/admin/components/settings/TransferOwnershipDialog.tsx`, a two-step house modal: "what moves", then "enter code".
- Modify: `apps/admin/app/(admin)/settings/team/actions.ts`. Add `startTransfer`, `confirmTransfer`, `cancelTransfer` and `getTransfer`.
- Create: `apps/admin/app/accept-transfer/page.tsx` and `actions.ts`, mirroring `accept-invite/`.
- Modify: `apps/admin/components/settings/GeneralSettingsForm.tsx:144`. The copy becomes "Your sign-in email. To hand the store to someone else, go to Settings › Team."
- Test: `TeamSettings.test.tsx`, `TransferOwnershipDialog.test.tsx`, `accept-transfer/actions.test.ts`

- [ ] **Step 1: Failing tests:**
  - "Make owner" shows only on admin rows and only for the owner.
  - The dialog's step 1 lists what moves (billing contact and plan, domains, app credentials, deleting the account), says "You become an admin", and says "Payment and shipping accounts you connected stay as they are; payouts go to the same bank until you change them".
  - Step 2 submits a 6-digit code and shows the server's error text for a wrong or expired code.
  - The banner shows the pending email and date, and Cancel calls `cancelTransfer` after a `useConfirm` confirmation.
  - The accept page shows the store and the from email, Accept calls the action, an expired token shows "This transfer has expired", and the wrong account shows "Sign in as {to_email} to accept".
- [ ] **Step 2:** Run `pnpm --filter admin test -- TeamSettings TransferOwnership accept-transfer`. Expected: FAIL.
- [ ] **Step 3:** Implement with the existing modal, `Button` and `useConfirm`. Use no `<select>`.
- [ ] **Step 4:** Run `pnpm --filter admin test` and `pnpm --filter admin typecheck`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(admin): transfer store ownership from the Team page`.

### Task 7: Support fallback note and end-to-end check

**Files:**
- Create: `docs/runbooks/ownership-transfer-lost-access.md`. It covers identity checks, which the self-serve flow skips, and running the swap manually through the same service function rather than by hand in SQL.

- [ ] **Step 1:** Write the runbook in one page or less.
- [ ] **Step 2:** On dev, using two test accounts:
  1. Invite an admin.
  2. Start the transfer.
  3. Enter the code.
  4. Accept as the admin.
  5. Check the Team page, Billing for the new owner, owner-only pages refusing the old owner, the audit log entries, and the emails.
- [ ] **Step 3:** Commit `docs: ownership transfer fallback for lost access`.
