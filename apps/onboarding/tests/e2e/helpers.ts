import { expect, type APIRequestContext } from "@playwright/test";

/**
 * Helpers for the onboarding e2e suite.
 *
 * marketplace-api exposes a non-prod-only test endpoint at
 * /platform/api/v1/test/verification/latest?email=... that returns the most-recent
 * plaintext magic-link token for an email. We use it to bypass the inbox
 * during e2e runs.
 */

export const API_URL =
  process.env.API_URL ?? "http://localhost:8091/platform";

/** A unique email per test run so Postgres state from a previous run
 * doesn't collide with the new one. The slug is derived from the local
 * part so it stays under 63 chars and matches the slug regex.
 *
 * Phase M added a required password field on the signup form, so each
 * generated identity also carries a default e2e password.
 *
 * #858 stage 3 added `name`. The set-password form requires it -- Cognito
 * needs a given_name/family_name and onboarding splits this single field to
 * get them. These four specs were written before that field existed and had
 * never once run, so they submitted a blank name and sat on
 * "Your name is required" forever, which reads as a broken backend. */
export function uniqueEmail(label = "e2e"): {
  email: string;
  slug: string;
  businessName: string;
  password: string;
  /** Submitted on the set-password step; split into givenName/familyName. */
  name: string;
} {
  const stamp = `${Date.now().toString(36)}${Math.floor(
    Math.random() * 1e4,
  ).toString(36)}`;
  const local = `${label}-${stamp}`;
  return {
    email: `${local}@example.com`,
    slug: local.replace(/[^a-z0-9-]/g, "").slice(0, 60),
    businessName: `${label} ${stamp}`,
    // Must satisfy apps/onboarding/lib/auth/password-policy.ts: >=12 chars
    // with upper, lower, digit AND symbol. The old value had neither an
    // uppercase letter nor a symbol, so every set-password submit bounced
    // on the policy message -- invisible until these specs first ran.
    // Deliberately low-entropy and self-describing: a random-looking
    // literal here trips the gitleaks keyword+entropy rule in CI.
    password: "E2e-test-password-123!",
    name: "E2E Tester",
  };
}

/**
 * Poll the test helper endpoint until a magic-link token shows up for
 * the given email. The token is created synchronously inside the
 * onboarding submit handler, so this almost always returns on the first
 * attempt — but we retry briefly to absorb cold-start jitter.
 */
export async function fetchMagicLinkToken(
  request: APIRequestContext,
  email: string,
  { timeoutMs = 5000 }: { timeoutMs?: number } = {},
): Promise<string> {
  const deadline = Date.now() + timeoutMs;
  let lastStatus = 0;
  while (Date.now() < deadline) {
    const res = await request.get(
      `${API_URL}/api/v1/test/verification/latest?email=${encodeURIComponent(email)}`,
    );
    lastStatus = res.status();
    if (res.ok()) {
      const body = (await res.json()) as { data: { token: string } };
      expect(body.data.token, "test helper returned empty token").toBeTruthy();
      return body.data.token;
    }
    if (res.status() !== 404) {
      throw new Error(`test helper failed: ${res.status()}`);
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(
    `magic-link token never appeared for ${email} (last status ${lastStatus})`,
  );
}

/** What platform-api persisted for the newest session of an email (#992):
 * the sanitised acquisition record and the server-owned classification.
 * Served by the same non-prod test group as the magic-link helper. */
export async function fetchLatestOnboardingSession(
  request: APIRequestContext,
  email: string,
): Promise<{
  id: string;
  email: string;
  status: string;
  tenant_id?: string | null;
  classification?: string;
  acquisition?: {
    first?: Record<string, string>;
    last?: Record<string, string>;
  };
}> {
  const res = await request.get(
    `${API_URL}/api/v1/test/onboarding/sessions/latest?email=${encodeURIComponent(email)}`,
  );
  expect(res.ok(), `session lookup failed: ${res.status()}`).toBeTruthy();
  const body = (await res.json()) as { data: Awaited<ReturnType<typeof fetchLatestOnboardingSession>> };
  return body.data;
}
