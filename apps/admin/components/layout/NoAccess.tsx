import type { ReactNode } from "react";
import { headers } from "next/headers";

import { accessFor, canEdit, canView } from "@/lib/auth/page-access";
import { normalizeRole } from "@/lib/auth/serverSession";

import { AdminPage, ReadOnlyNotice } from "./AdminPage";

// Role guards for server-rendered admin pages, driven by lib/auth/page-access.
// Kept out of the layout barrel: they read request headers.

async function sessionRole() {
  return normalizeRole((await headers()).get("x-session-role"));
}

/**
 * Page guard: returns the "no access" page when the signed-in role cannot
 * open `route`, else null. Call it first, before any data fetch, so a denied
 * role never makes the API calls that would fail:
 *
 *   const denied = await noAccess("/settings/shipping");
 *   if (denied) return denied;
 */
export async function noAccess(route: string) {
  const role = await sessionRole();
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

/** The read-only notice, when the role can view `route` but not change it. */
export async function ReadOnlyFor({ route }: { route: string }) {
  const role = await sessionRole();
  return canEdit(role, route) ? null : <ReadOnlyNotice role={role} />;
}

/**
 * Disables every form control inside (buttons, inputs, selects) when the
 * role cannot change `route`. Links stay live, so reading and downloads work.
 */
export async function WriteControls({
  route,
  className = "",
  children,
}: {
  route: string;
  className?: string;
  children: ReactNode;
}) {
  const role = await sessionRole();
  return (
    <fieldset disabled={!canEdit(role, route)} className={`m-0 min-w-0 border-0 p-0 ${className}`}>
      {children}
    </fieldset>
  );
}
