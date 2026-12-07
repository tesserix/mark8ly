import { expect, test } from "@playwright/test";

import {
  ADMIN_URL,
  MARKETPLACE_API_URL,
  completeOnboarding,
  uniqueEmail,
  waitForOwnerRole,
} from "./helpers";

/**
 * Phase M — Returning-user sign-in (admin app), on the Cognito stack.
 *
 *   1. Sign up via the onboarding form with a known password (the seller is
 *      created in cognito-local). Lands on /welcome.
 *   2. Open a fresh browser context (no cookies, no storage).
 *   3. Fill the REAL /login form with the same email + password and submit.
 *   4. Assert the form hands the browser to the merchant's slug admin, and
 *      that the session cookie it left is a valid session for that tenant.
 *
 * Canonical /login only renders with an https `{slug}-admin.mark8ly.com`
 * returnUrl (middleware 404s it otherwise), and nothing serves https
 * locally, so the spec stops at the redirect instead of landing on the
 * dashboard; the other admin specs cover the dashboard via signInAsOwner.
 *
 * Google sign-in coverage is intentionally NOT in this spec. Wrong-password
 * and disabled-account behaviour isn't either: cognito-local differs from
 * Cognito there, and the Go unit tests cover it.
 */
function loginUrl(slug: string): string {
  const returnUrl = `https://${slug}-admin.mark8ly.com/dashboard`;
  return `${ADMIN_URL}/login?returnUrl=${encodeURIComponent(returnUrl)}`;
}

test("returning user signs in via email + password on admin /login", async ({
  browser,
  request,
}) => {
  // ── 1. Sign up so the tenant exists ─────────────────────────────────
  const signupCtx = await browser.newContext();
  const signupPage = await signupCtx.newPage();
  const details = await completeOnboarding(signupPage, request, "signin");
  await signupCtx.close();
  // Complete returns before the owner's membership row lands; until it
  // does, /auth/login answers 403 and the form says "no store".
  await waitForOwnerRole(request, details.email);

  // ── 2. Fresh context, no cookies — sign back in via admin /login ────
  const loginCtx = await browser.newContext();
  const loginPage = await loginCtx.newPage();

  await loginPage.goto(loginUrl(details.slug));
  await expect(
    loginPage.getByRole("heading", { name: /welcome back/i }),
  ).toBeVisible();

  await loginPage.getByLabel(/email address/i).fill(details.email);
  await loginPage.getByLabel(/password/i).fill(details.password);
  const handedOff = loginPage.waitForRequest((r) =>
    r.url().startsWith(`https://${details.slug}-admin.mark8ly.com/`),
  );
  await loginPage.getByRole("button", { name: /^sign in$/i }).click();

  // ── 3. Handed to the slug admin with a live session for the tenant ──
  await handedOff;
  const cookies = await loginCtx.cookies(ADMIN_URL);
  const cookieHeader = cookies.map((c) => `${c.name}=${c.value}`).join("; ");
  expect(cookieHeader, "sign-in left no session cookie").not.toBe("");
  const sessionRes = await request.get(`${MARKETPLACE_API_URL}/auth/session`, {
    headers: { Cookie: cookieHeader },
  });
  expect(sessionRes.ok(), `/auth/session (${sessionRes.status()})`).toBeTruthy();
  const session = (await sessionRes.json()).data as { email: string; tenant_id: string };
  expect(session.email).toBe(details.email);
  expect(session.tenant_id).not.toBe("");

  await loginCtx.close();
});

test("admin /login rejects unknown credentials", async ({ page }) => {
  const { email, password, slug } = uniqueEmail("nosignup");

  await page.goto(loginUrl(slug));
  await page.getByLabel(/email address/i).fill(email);
  await page.getByLabel(/password/i).fill(password);
  await page.getByRole("button", { name: /^sign in$/i }).click();

  // An unknown account gets the same friendly message as a wrong password.
  await expect(
    page.getByText(/incorrect email or password/i),
  ).toBeVisible({ timeout: 10_000 });
  await expect(page).not.toHaveURL(/\/dashboard/);
});
