import { headers } from "next/headers";

import { accessFor, canView } from "@/lib/auth/page-access";
import { normalizeRole } from "@/lib/auth/serverSession";

import { AdminPage } from "./AdminPage";

/**
 * Page guard: returns the "no access" page when the signed-in role cannot
 * open `route` (see lib/auth/page-access.ts), else null. Call it first, before
 * any data fetch, so a denied role never makes the API calls that would fail:
 *
 *   const denied = await noAccess("/settings/shipping");
 *   if (denied) return denied;
 *
 * Kept out of the layout barrel: it reads request headers.
 */
export async function noAccess(route: string) {
  const role = normalizeRole((await headers()).get("x-session-role"));
  if (canView(role, route)) return null;
  const title = accessFor(route)?.title ?? "this page";
  return (
    <AdminPage eyebrow={title} title="No access">
      <p className="max-w-prose text-base text-foreground-secondary" data-testid="no-access">
        Your role ({role}) doesn&apos;t have access to {title}. Ask an owner or admin.
      </p>
    </AdminPage>
  );
}
