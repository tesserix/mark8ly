// Runtime config for the admin app.
//
// Two flavors:
//   - server-only: PLATFORM_API_URL, AUTH_BFF_URL (server actions / middleware)
//   - public:      NEXT_PUBLIC_ZITADEL_* (browser)

export const config = {
  platformApiUrl: process.env.PLATFORM_API_URL ?? "http://localhost:8086",
  authBffUrl: process.env.AUTH_BFF_URL ?? "http://localhost:8087",
} as const;

export const publicConfig = {
  zitadelIssuer: process.env.NEXT_PUBLIC_ZITADEL_ISSUER ?? "",
  zitadelAdminClientId: process.env.NEXT_PUBLIC_ZITADEL_ADMIN_CLIENT_ID ?? "",
  // "cognito" on AWS: email + password against marketplace-api, no IdP buttons.
  // Unset or "zitadel" keeps the GKE Zitadel login-client flow.
  authProvider: process.env.NEXT_PUBLIC_AUTH_PROVIDER ?? "zitadel",
  // Tesserix platform tickets and announcements; off on AWS, where tesserix-home is not reachable.
  platformSupportEnabled: process.env.NEXT_PUBLIC_PLATFORM_SUPPORT_ENABLED !== "false",
} as const;

export const isCognito = publicConfig.authProvider === "cognito";

// "Continue with Google" on the Cognito stack (marketplace-api holds the Google client).
export const cognitoGoogleSignIn =
  isCognito && process.env.NEXT_PUBLIC_GOOGLE_SIGNIN === "true";

