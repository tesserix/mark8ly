import { sentryOptions } from "@repo/aws-runtime/sentry-options";

// Browser error reporting. The DSN is inlined at build; without one the SDK chunk is never loaded.
const sentry = sentryOptions(process.env.NEXT_PUBLIC_SENTRY_DSN, process.env.NEXT_PUBLIC_SENTRY_ENVIRONMENT);
if (sentry) void import("@sentry/nextjs").then((Sentry) => Sentry.init(sentry));
