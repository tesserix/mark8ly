// Google sign-in is opt-in per build (marketplace-api must also have
// GOOGLE_CLIENT_ID). Off: no Google button.
// A function, not a const, so tests can stub the env per case.
export function cognitoGoogleSignIn(): boolean {
  return process.env.NEXT_PUBLIC_GOOGLE_SIGNIN === "true";
}
