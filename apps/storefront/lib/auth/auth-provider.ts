// NEXT_PUBLIC_AUTH_PROVIDER=cognito (AWS) sends shopper sign-in to
// marketplace-api's /auth/customer/* on the Cognito shoppers pool: password
// only, no Google and no authenticator step. Unset (GKE) keeps auth-bff.
// A function, not a const, so tests can stub the env per case.
export function isCognito(): boolean {
  return process.env.NEXT_PUBLIC_AUTH_PROVIDER === "cognito";
}

// Google sign-in on Cognito is opt-in per build (marketplace-api must also
// have GOOGLE_CLIENT_ID). Off: Cognito shows no Google button, as before.
export function cognitoGoogleSignIn(): boolean {
  return isCognito() && process.env.NEXT_PUBLIC_GOOGLE_SIGNIN === "true";
}

// The storefront's Google button: always on the Zitadel stack, flag-gated on Cognito.
export function showGoogleSignIn(): boolean {
  return !isCognito() || cognitoGoogleSignIn();
}
