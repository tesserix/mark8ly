import { createCipheriv, createDecipheriv, randomBytes } from "node:crypto";
import { fetchSession, type AuthSession } from "./session";

export interface CLIStore {
  id: string;
  name: string;
  slug: string;
}
interface Grant {
  cookie: string;
  userId: string;
  tenantId: string;
  store: CLIStore;
  audience: string;
  expires: number;
}
const purpose = Buffer.from("mark8ly-cli-session-v1");
function key() {
  const value = Buffer.from(process.env.SESSION_ENCRYPT_KEY ?? "");
  if (value.length !== 32) throw new Error("CLI connection unavailable");
  return value;
}
export function issueCLIGrant(
  cookie: string,
  session: AuthSession,
  store: CLIStore,
  audience: string,
): string {
  const nonce = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key(), nonce);
  cipher.setAAD(purpose);
  const grant: Grant = {
    cookie,
    userId: session.userId,
    tenantId: session.tenantId,
    store,
    audience,
    expires: Date.now() + 3600_000,
  };
  const encrypted = Buffer.concat([
    cipher.update(JSON.stringify(grant)),
    cipher.final(),
  ]);
  return Buffer.concat([nonce, cipher.getAuthTag(), encrypted]).toString(
    "base64url",
  );
}
export function readCLIGrant(
  token: string,
  audience: string,
  now = Date.now(),
): Grant {
  if (!/^[A-Za-z0-9_-]{64,16384}$/.test(token))
    throw new Error("Invalid CLI session");
  const bytes = Buffer.from(token, "base64url");
  if (bytes.toString("base64url") !== token)
    throw new Error("Invalid CLI session");
  const decipher = createDecipheriv(
    "aes-256-gcm",
    key(),
    bytes.subarray(0, 12),
  );
  decipher.setAAD(purpose);
  decipher.setAuthTag(bytes.subarray(12, 28));
  const grant = JSON.parse(
    Buffer.concat([
      decipher.update(bytes.subarray(28)),
      decipher.final(),
    ]).toString(),
  ) as Grant;
  if (
    !grant.cookie ||
    !grant.userId ||
    !grant.tenantId ||
    !grant.store?.id ||
    grant.audience !== audience ||
    !Number.isFinite(grant.expires) ||
    grant.expires <= now ||
    grant.expires > now + 3600_000
  )
    throw new Error("Invalid CLI session");
  return grant;
}

type Fetch = (url: string, init: RequestInit) => Promise<Response>;
export async function cliBackendGet(
  path: string,
  session: AuthSession,
  fetcher: Fetch = fetch,
): Promise<Response> {
  const secret = process.env.MARKETPLACE_INTERNAL_AUTH_SECRET;
  if (!secret) throw new Error("CLI connection unavailable");
  return fetcher(
    `${process.env.MARKETPLACE_API_URL ?? "http://localhost:8088"}/api/v1/${path}`,
    {
      method: "GET",
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
      headers: {
        Accept: "application/json",
        "X-Internal-Auth": secret,
        "X-User-Id": session.userId,
        "X-Tenant-Id": session.tenantId,
        "X-User-Email": session.email,
      },
    },
  );
}
export async function cliStores(
  session: AuthSession,
  fetcher: Fetch = fetch,
): Promise<CLIStore[]> {
  const response = await cliBackendGet("admin/stores", session, fetcher);
  if (!response.ok) throw new Error("Store access unavailable");
  const body = (await response.json()) as { data?: CLIStore[] };
  if (!Array.isArray(body.data)) throw new Error("Store access unavailable");
  return body.data.filter(
    (s) =>
      typeof s.id === "string" &&
      typeof s.slug === "string" &&
      typeof s.name === "string",
  );
}
const json = (status: number, data: unknown) =>
  Response.json(data, {
    status,
    headers: {
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
    },
  });
const error = (status: number, code: string) => json(status, { error: code });

export async function handleCLIRead(
  request: Request,
  path: string[],
  fetcher: Fetch = fetch,
): Promise<Response> {
  if (request.method !== "GET") return error(405, "read_only");
  const url = new URL(request.url);
  for (const name of url.searchParams.keys()) {
    if (/tenant|store.?id|user.?id|internal.?auth|acting/i.test(name))
      return error(400, "identity_override");
  }
  const token = /^Bearer ([A-Za-z0-9_-]+)$/.exec(
    request.headers.get("Authorization") ?? "",
  )?.[1];
  if (!token) return error(401, "unauthorized");
  let grant: Grant;
  let session: AuthSession | null;
  try {
    grant = readCLIGrant(token, url.origin);
    session = await fetchSession(
      `${process.env.SESSION_COOKIE_NAME ?? "m8_session"}=${grant.cookie}`,
    );
    if (
      !session ||
      session.userId !== grant.userId ||
      session.tenantId !== grant.tenantId
    )
      return error(401, "unauthorized");
  } catch {
    return error(401, "unauthorized");
  }
  try {
    const stores = await cliStores(session, fetcher);
    const store = stores.find(
      (s) => s.id === grant.store.id && s.slug === grant.store.slug,
    );
    if (!store) return error(403, "forbidden");
    if (path.length === 1 && path[0] === "context")
      return json(200, {
        data: {
          user_id: session.userId,
          tenant_id: session.tenantId,
          auth_method: "cli_session",
        },
      });
    if (path.length === 1 && path[0] === "stores")
      return json(200, { data: [store] });
    if (path[0] !== "stores" || path[1] !== store.id)
      return error(403, "forbidden");
    // Only known read resource families; all per-resource backend permission gates still run.
    if (
      !/^(products|categories|orders|customers|analytics|inventory|locations|settings|shipping|discounts)$/.test(
        path[2] ?? "",
      ) ||
      path.some((p) => !/^[A-Za-z0-9_-]+$/.test(p))
    )
      return error(404, "not_found");
    const response = await cliBackendGet(
      `admin/${path.join("/")}${url.search}`,
      session,
      fetcher,
    );
    if (response.status >= 300 && response.status < 400)
      return error(502, "upstream_redirect");
    if (!response.ok)
      return error(
        response.status >= 500 ? 502 : response.status,
        "request_refused",
      );
    return json(200, await response.json());
  } catch {
    return error(502, "store_access_unavailable");
  }
}
