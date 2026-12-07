// The `Result` type returned by `customerSignIn`
// (apps/storefront/app/sign-in/actions.ts) and the other actions that mint
// a customer session.
//
// This lives OUTSIDE actions.ts deliberately. actions.ts is a `"use server"`
// module, and Next.js requires every runtime export of a `"use server"`
// file to be an async function — a plain synchronous helper exported from
// there gets stripped from the built server-actions module, so importing it
// from a client component resolves to `undefined` at runtime even though it
// type-checks. Keeping shared shapes (and any future guard for them) here
// avoids that trap.
//
// See: https://nextjs.org/docs/app/api-reference/directives/use-server

export type CustomerSignInResult =
  | { ok: true }
  | { ok: false; code: string; message: string };
