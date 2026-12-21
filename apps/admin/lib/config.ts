// Runtime config for the admin app.
//
// Two flavors:
//   - server-only: PLATFORM_API_URL, AUTH_BFF_URL (server actions / middleware)
//   - public:      NEXT_PUBLIC_* (browser)

export const config = {
  platformApiUrl: process.env.PLATFORM_API_URL ?? "http://localhost:8086",
  authBffUrl: process.env.AUTH_BFF_URL ?? "http://localhost:8087",
} as const;

export const publicConfig = {
  // Tesserix platform tickets and announcements; off on AWS, where tesserix-home is not reachable.
  platformSupportEnabled: process.env.NEXT_PUBLIC_PLATFORM_SUPPORT_ENABLED !== "false",
  // Live chat with the Tesserix team; off unless the stage turns it on (infra LIVE_CHAT).
  supportChatEnabled: process.env.NEXT_PUBLIC_SUPPORT_CHAT_ENABLED === "true",
} as const;

// "Continue with Google" (marketplace-api holds the Google client).
export const cognitoGoogleSignIn = process.env.NEXT_PUBLIC_GOOGLE_SIGNIN === "true";
