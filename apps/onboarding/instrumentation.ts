import { sentryOptions } from "@repo/aws-runtime/sentry-options";

// On AWS (SSM_ENV / API_SIGV4_HOSTS set by infra/aws), load secrets from SSM and
// sign server-side calls to the IAM-only API function URLs. No-op on GKE.
export async function register() {
  if (process.env.SSM_ENV || process.env.API_SIGV4_HOSTS) {
    const { ensureAwsRuntime } = await import("@repo/aws-runtime");
    await ensureAwsRuntime();
  }
  // Server error reporting, only when infra/aws sets a DSN.
  const sentry = sentryOptions(process.env.NEXT_PUBLIC_SENTRY_DSN, process.env.NEXT_PUBLIC_SENTRY_ENVIRONMENT);
  if (sentry && process.env.NEXT_RUNTIME === "nodejs") (await import("@sentry/nextjs")).init(sentry);
}

export async function onRequestError(...args: Parameters<typeof import("@sentry/nextjs").captureRequestError>) {
  if (process.env.NEXT_PUBLIC_SENTRY_DSN) (await import("@sentry/nextjs")).captureRequestError(...args);
}
