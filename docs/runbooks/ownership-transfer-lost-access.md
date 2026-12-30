# Ownership transfer when the owner has lost access

Self-serve transfer (Settings › Team › Make owner, #1699) needs the current
owner to sign in and type a code sent to their email. Use this runbook only
when they cannot: the owner left, died, lost the mailbox, or the business
was sold without a handover.

## 1. Check who is asking

The self-serve flow proves identity with a sign-in plus an emailed code.
Support has neither, so ask for **at least two** of these and record what
you saw (not copies of documents) on the ticket:

- Who is asking must already be a **tenant-wide admin** of the store. If
  they are not, stop: we do not add people to a store on request.
- Business registration (ABN, GSTIN, Companies House number) naming the
  person or the company that employs them.
- The last 4 digits and expiry of the card on the Mark8ly subscription,
  checked against Stripe — never ask for the full number.
- A DNS TXT record we give them, published on the store's custom domain.
- If the owner is reachable at all, a written yes from them by any channel
  we can tie to them.

Two engineers sign off on the ticket before anything changes. Refuse if the
store has a dispute, a chargeback or an open fraud flag.

## 2. Make the change

Do not edit `platform.tenants` or authz tuples by hand: the swap also
keeps the old owner as an admin, moves the billing email in Stripe and
`store_subscriptions`, and writes the audit trail. All of that lives in
`invitation.Service.AcceptTransfer` and the
`tenant.owner_transferred` outbox handler.

There is no operator command for this yet. Until there is, an engineer
runs the same code paths: with the approved ticket, open a short-lived
change that inserts a `pending` row in `platform.ownership_transfers` for
the store (to the verified admin) and calls `AcceptTransfer` for it, then
remove the change. Raise a GitHub issue to build the operator command the
second time this runbook is used.

## 3. After

- Email both addresses that ownership moved (the done email does this when
  the service path is used).
- Check the store's Team page shows the new owner and the old owner as
  admin, Billing shows the new email, and the audit log has
  `ownership.transfer_accepted`.
- Note on the ticket which checks from step 1 were passed.
