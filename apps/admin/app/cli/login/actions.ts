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

class SignInRequired extends Error {}

async function connection(input: CLIBrowserRequest) {
  const request = parseCLIBrowserRequest(input);
  const jar = await cookies();
  const cookie = jar.get(
    process.env.SESSION_COOKIE_NAME ?? "m8_session",
  )?.value;
  if (!cookie) throw new SignInRequired();
  const session = await fetchSession(
    `${process.env.SESSION_COOKIE_NAME ?? "m8_session"}=${cookie}`,
  );
  if (!session) throw new SignInRequired();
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
  } catch (error) {
    return {
      ok: false as const,
      code:
        error instanceof SignInRequired
          ? ("sign_in_required" as const)
          : ("store_access_unavailable" as const),
      message:
        error instanceof SignInRequired
          ? "Complete browser sign-in and verification first."
          : "Store access could not be checked. Try again or use an account with access to this store.",
    };
  }
}
export async function approveCLIConnection(
  request: CLIBrowserRequest,
  configure = false,
  manage = false,
) {
  try {
    const { cookie, session, store, audience } = await connection(request);
    return {
      ok: true as const,
      token: issueCLIGrant(
        cookie,
        session,
        store,
        audience,
        configure === true,
        manage === true,
      ),
    };
  } catch {
    return {
      ok: false as const,
      message: "Could not connect. Sign in again and check store access.",
    };
  }
}
