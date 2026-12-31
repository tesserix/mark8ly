"use server";

import { userMessage } from "@repo/ui/user-message";
// Phase P — team settings server actions.
//
// These run in the admin server process, read the session headers
// that middleware has already populated, and forward to platform-api
// via the internal route. The client-side gates (hide the invite
// modal for low-privilege roles) are UX; the backend FGA check is
// the authoritative one.

import { headers } from "next/headers";
import { revalidatePath } from "next/cache";

import {
  createInvitation,
  removeTeamMember,
  revokeInvitation,
  updateMemberRole,
  PlatformApiError,
  type InviteRole,
  type TenantRole,
} from "@/lib/api/platform-api";
import { canInviteMembers } from "@/lib/auth/serverSession";

type Result =
  | { ok: true }
  | { ok: false; code: string; message: string };

function fail(err: unknown): { ok: false; code: string; message: string } {
  if (err instanceof PlatformApiError) {
    return { ok: false, code: err.code, message: err.message };
  }
  return {
    ok: false,
    code: "unknown",
    message: userMessage(err),
  };
}

async function readAuth(): Promise<{
  tenantId: string;
  uid: string;
  role: TenantRole;
}> {
  const h = await headers();
  return {
    tenantId: h.get("x-session-tenant-id") ?? "",
    uid: h.get("x-session-user-id") ?? "",
    role: (h.get("x-session-role") ?? "viewer") as TenantRole,
  };
}

export async function inviteTeammate(input: {
  email: string;
  role: InviteRole;
  // Phase R: optional — when set, the invite grants a store-level
  // role on that specific store instead of a tenant-wide one.
  storeId?: string;
}): Promise<Result> {
  const { tenantId, uid, role } = await readAuth();
  if (!tenantId || !uid) {
    return {
      ok: false,
      code: "no_session",
      message: "Your session has expired. Please sign in again.",
    };
  }
  if (!canInviteMembers(role)) {
    return {
      ok: false,
      code: "forbidden",
      message: "You do not have permission to invite teammates.",
    };
  }
  const email = input.email.trim().toLowerCase();
  if (!email || !email.includes("@")) {
    return {
      ok: false,
      code: "invalid_email",
      message: "A valid email address is required.",
    };
  }
  // Defensive: block owner role client-side too. Backend also
  // rejects via isAllowedTenantRole / isAllowedStoreRole.
  if ((input.role as string) === "owner") {
    return {
      ok: false,
      code: "invalid_role",
      message: "Owner is reserved for the store founder.",
    };
  }
  try {
    await createInvitation(tenantId, {
      uid,
      email,
      role: input.role,
      store_id: input.storeId,
    });
    revalidatePath("/settings/team");
    return { ok: true };
  } catch (err) {
    return fail(err);
  }
}

export async function changeMemberRole(input: {
  email: string;
  newRole: InviteRole;
}): Promise<Result> {
  const { tenantId, uid, role } = await readAuth();
  if (!tenantId || !uid) {
    return {
      ok: false,
      code: "no_session",
      message: "Your session has expired. Please sign in again.",
    };
  }
  // Client-side gate — backend re-checks via FGA GetRole. We allow
  // owner and admin through; the backend enforces the admin-cannot-
  // change-admin/owner sub-rules.
  if (role !== "owner" && role !== "admin") {
    return {
      ok: false,
      code: "forbidden",
      message: "You do not have permission to change team roles.",
    };
  }
  const email = input.email.trim().toLowerCase();
  if (!email || !email.includes("@")) {
    return {
      ok: false,
      code: "invalid_email",
      message: "A valid email address is required.",
    };
  }
  if ((input.newRole as string) === "owner") {
    return {
      ok: false,
      code: "invalid_role",
      message: "Owner is reserved for the store founder.",
    };
  }
  try {
    await updateMemberRole(tenantId, {
      email,
      new_role: input.newRole,
      uid,
    });
    revalidatePath("/settings/team");
    return { ok: true };
  } catch (err) {
    return fail(err);
  }
}

// The backend decides who may remove whom (owner: anyone but themselves;
// admin: staff, viewers and cashiers); this only short-circuits the rest.
export async function removeMember(targetEmail: string): Promise<Result> {
  const { tenantId, uid, role } = await readAuth();
  if (!tenantId || !uid) {
    return {
      ok: false,
      code: "no_session",
      message: "Your session has expired. Please sign in again.",
    };
  }
  if (role !== "owner" && role !== "admin") {
    return {
      ok: false,
      code: "forbidden",
      message: "You do not have permission to remove teammates.",
    };
  }
  const email = targetEmail.trim().toLowerCase();
  if (!email.includes("@")) {
    return {
      ok: false,
      code: "invalid_email",
      message: "A valid email address is required.",
    };
  }
  try {
    await removeTeamMember(tenantId, { email, uid });
    revalidatePath("/settings/team");
    return { ok: true };
  } catch (err) {
    return fail(err);
  }
}

export async function revokeInvite(
  invitationId: string,
): Promise<Result> {
  const { tenantId, uid, role } = await readAuth();
  if (!tenantId || !uid) {
    return {
      ok: false,
      code: "no_session",
      message: "Your session has expired. Please sign in again.",
    };
  }
  if (!canInviteMembers(role)) {
    return {
      ok: false,
      code: "forbidden",
      message: "You do not have permission to revoke invitations.",
    };
  }
  try {
    await revokeInvitation(tenantId, invitationId, uid);
    revalidatePath("/settings/team");
    return { ok: true };
  } catch (err) {
    return fail(err);
  }
}
