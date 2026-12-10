"use server";
import { cookies } from "next/headers";
import { fetchSession } from "@/lib/auth/session";
import { cliStores, issueCLIGrant } from "@/lib/auth/cli-session";
import {
  parseCLIBrowserRequest,
  type CLIBrowserRequest,
} from "@/lib/auth/cli-browser";
import {
  classifyAdminHost,
  canonicalLoginOriginForHost,
} from "@/lib/auth/host-policy";

async function connection(input: CLIBrowserRequest) {
  const request = parseCLIBrowserRequest(input);
  const jar = await cookies();
  const cookie = jar.get(
    process.env.SESSION_COOKIE_NAME ?? "m8_session",
  )?.value;
  if (!cookie) throw new Error("Sign in first");
  const session = await fetchSession(
    `${process.env.SESSION_COOKIE_NAME ?? "m8_session"}=${cookie}`,
  );
  if (!session) throw new Error("Complete sign-in and verification first");
  const host = classifyAdminHost(new URL(request.admin).host);
  if (host.kind !== "slug") throw new Error("Use your Mark8ly store admin URL");
  const stores = await cliStores(session);
  const store = stores.find((s) => s.slug === host.slug);
  if (!store) throw new Error("Store access unavailable");
  const audience = new URL(
    process.env.NEXT_PUBLIC_ADMIN_URL ??
      canonicalLoginOriginForHost(new URL(request.admin).host) ??
      "",
  ).origin;
  return { cookie, session, store, audience };
}
export async function prepareCLIConnection(request: CLIBrowserRequest) {
  try {
    const { store } = await connection(request);
    return { ok: true as const, store };
  } catch {
    return {
      ok: false as const,
      message:
        "Complete sign-in and verification, then confirm this account has access to the requested store. Use the store's Mark8ly admin URL.",
    };
  }
}
export async function approveCLIConnection(request: CLIBrowserRequest) {
  try {
    const { cookie, session, store, audience } = await connection(request);
    return {
      ok: true as const,
      token: issueCLIGrant(cookie, session, store, audience),
    };
  } catch {
    return {
      ok: false as const,
      message: "Could not connect. Sign in again and check store access.",
    };
  }
}
