// Sentry settings shared by the Next.js apps, server and browser. No Sentry import here: the
// apps load @sentry/nextjs themselves, and only when a DSN is set.

type SentryEvent = {
  message?: string;
  request?: unknown;
  user?: unknown;
  breadcrumbs?: unknown;
  exception?: { values?: { value?: string }[] };
};

const email = /[^\s@"'<>(),;:]+@[^\s@"'<>(),;:]+\.[A-Za-z]{2,}/g;

// The last step before an event leaves: the request (URL, headers, cookies, body), the user and
// breadcrumbs (URLs and console text) are dropped whole, and emails in messages are masked.
function scrub<E extends SentryEvent>(event: E): E {
  delete event.request;
  delete event.user;
  delete event.breadcrumbs;
  if (event.message) event.message = event.message.replace(email, "[email]");
  for (const ex of event.exception?.values ?? []) {
    if (ex.value) ex.value = ex.value.replace(email, "[email]");
  }
  return event;
}

export function sentryOptions(dsn: string | undefined, environment: string | undefined) {
  if (!dsn) return undefined;
  return { dsn, environment, sendDefaultPii: false, beforeSend: scrub };
}
