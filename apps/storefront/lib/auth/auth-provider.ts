// NEXT_PUBLIC_AUTH_PROVIDER=cognito (AWS) sends shopper sign-in to
// marketplace-api's /auth/customer/* on the Cognito shoppers pool: password
// only, no Google and no authenticator step. Unset (GKE) keeps auth-bff.
// A function, not a const, so tests can stub the env per case.
export function isCognito(): boolean {
  return process.env.NEXT_PUBLIC_AUTH_PROVIDER === "cognito";
}
