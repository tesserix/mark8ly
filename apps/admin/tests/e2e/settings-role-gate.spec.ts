import { expect, test } from "@playwright/test";

import {
  MARKETPLACE_API_URL,
  completeOnboarding,
  setTenantRole,
  signInAsOwner,
} from "./helpers";

/**
 * Phase O — Role-aware settings gate.
 *
 * The team-role API refuses to change an owner, so this spec swaps the
 * role row directly (setTenantRole). The scenario:
 *
 *   1. Onboard a merchant, sign them in to admin. They arrive as
 *      `owner` via the onboarding outbox's tenant_members write.
 *   2. Grab their uid from marketplace-api /auth/session.
 *   3. Replace the `owner` row with a `viewer` row in one statement,
 *      so there's no instant where the user has zero roles and
 *      middleware boots them to /login.
 *   4. Reload /settings/general. The role badge in the header now
 *      says "viewer", the page renders a read-only banner, the
 *      store-name input is disabled, and the Save / Reset buttons
 *      are gone.
 *   5. As defense-in-depth, the server action still enforces; the
 *      backend check is covered by the Go tests in internal/authz/pg.
 */
test("viewer sees read-only settings page after role change", async ({
  browser,
  request,
}) => {
  // ── 1. Onboard + sign in ─────────────────────────────────────────
  const signupCtx = await browser.newContext();
  const signupPage = await signupCtx.newPage();
  const details = await completeOnboarding(signupPage, request, "role-gate");
  await signupCtx.close();

  const ctx = await signInAsOwner(browser, request, details);
  const page = await ctx.newPage();

  // The old login block ended on /dashboard; signInAsOwner hands back a
  // context, not a landed page, so navigate explicitly (#858).
  await page.goto("/dashboard");

  // Owner path: role badge says "owner".
  await expect(page.getByTestId("role-badge")).toHaveText(/owner/i);

  // ── 2. Pull the uid + tenant_id from /auth/session ──────────────
  // Forward the browser's cookies via Playwright's request context.
  const cookies = await ctx.cookies();
  const cookieHeader = cookies
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");
  const sessionRes = await request.get(`${MARKETPLACE_API_URL}/auth/session`, {
    headers: { Cookie: cookieHeader },
  });
  expect(sessionRes.ok(), "/auth/session").toBeTruthy();
  const sessionBody = (await sessionRes.json()) as {
    data: { user_id: string; tenant_id: string };
  };
  const { user_id: uid, tenant_id: tenantId } = sessionBody.data;

  // ── 3. Demote owner → viewer in one statement ──────────────────
  await setTenantRole(tenantId, uid, "viewer");

  // ── 4. Navigate to settings — now read-only ────────────────────
  // `/settings/general` merged into `/settings/stores` during the
  // IA restructure; the store identity form lives on the stores page.
  await page.goto(`/settings/stores`);
  await expect(page.getByTestId("role-badge")).toHaveText(/viewer/i);
  await expect(page.getByText(/read-only:/i)).toBeVisible();

  // Store-name input is disabled.
  await expect(page.getByLabel("Store name")).toBeDisabled();

  // Save / Reset buttons are gone — the form hides them when editable=false.
  await expect(
    page.getByRole("button", { name: /save changes/i }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: /^reset$/i }),
  ).toHaveCount(0);

  // ── 5. Pages the API refuses a viewer are off the menu and say so ──
  // Settings → Shipping reads admin-only endpoints (page-access.ts).
  await expect(page.getByRole("link", { name: "Shipping" })).toHaveCount(0);
  const shippingResponse = await page.goto(`/settings/shipping`);
  await test.info().attach("shipping-permission-state", {
    contentType: "application/json",
    body: JSON.stringify({
      path: new URL(page.url()).pathname,
      status: shippingResponse?.status(),
      roles: await page.getByTestId("role-badge").allTextContents(),
      headings: await page.getByRole("heading", { level: 1 }).allTextContents(),
    }),
  });
  await expect(page.getByTestId("no-access")).toHaveText(
    /your role \(viewer\) doesn.t have access to shipping/i,
  );
  await expect(page.getByText(/unable to load supported carriers/i)).toHaveCount(0);

  // ── 6. A viewer reads the business read-only (owner decision 2026-12-07) ──
  await page.goto(`/dashboard`);
  await expect(page.getByTestId("no-access")).toHaveCount(0);
  await page.goto(`/orders`);
  await expect(page.getByTestId("no-access")).toHaveCount(0);
  await expect(page.getByText(/read-only:/i)).toBeVisible();

  await ctx.close();
});
