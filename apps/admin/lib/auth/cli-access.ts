import { classifyAdminHost } from "./host-policy";
import { parseCLIBrowserRequest, type CLIBrowserRequest } from "./cli-browser";
import type { AuthSession } from "./session";

export interface AuthorizedStore {
  id: string;
  name: string;
  slug: string;
}
type Fetch = (url: string, init: RequestInit) => Promise<Response>;

export async function authorizeCLIForSession(
  input: CLIBrowserRequest,
  token: string,
  session: AuthSession | null,
  apiURL: string,
  fetcher: Fetch = fetch,
): Promise<AuthorizedStore> {
  const request = parseCLIBrowserRequest(input);
  if (!session || !token || token.length > 16384 || /\s/.test(token))
    throw new Error(
      "Complete browser sign-in and any verification challenge first.",
    );
  async function get(path: string): Promise<unknown> {
    const response = await fetcher(`${apiURL}${path}`, {
      headers: { Authorization: `Bearer ${token}`, Accept: "application/json" },
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(15000),
    });
    if (!response.ok)
      throw new Error(
        "Store access could not be verified. Check your membership and CLI API availability.",
      );
    return response.json();
  }
  const who = (await get("/api/v1/cli/context")) as {
    data?: { user_id?: string; tenant_id?: string };
  };
  if (
    !session.userId ||
    !session.tenantId ||
    who.data?.user_id !== session.userId ||
    who.data?.tenant_id !== session.tenantId
  )
    throw new Error(
      "The signed-in browser account and CLI identity do not match. Sign in to the intended account.",
    );
  const body = (await get("/api/v1/mobile/admin/stores")) as {
    data?: AuthorizedStore[];
  };
  if (!Array.isArray(body.data))
    throw new Error("Authorized store details are unavailable.");
  const host = classifyAdminHost(new URL(request.admin).host);
  let selected: AuthorizedStore | undefined;
  if (host.kind === "slug")
    selected = body.data.find((store) => store.slug === host.slug);
  else if (host.kind === "custom_admin") {
    const resolved = (await get(
      `/api/v1/storefront/resolve-domain?domain=${encodeURIComponent(host.domain)}`,
    )) as { store_id?: string; slug?: string };
    selected = body.data.find(
      (store) => store.id === resolved.store_id && store.slug === resolved.slug,
    );
  }
  if (
    !selected ||
    typeof selected.id !== "string" ||
    !selected.id ||
    typeof selected.name !== "string" ||
    !selected.name ||
    typeof selected.slug !== "string" ||
    !selected.slug
  )
    throw new Error("This browser account cannot access the requested store.");
  return { id: selected.id, name: selected.name, slug: selected.slug };
}
