import inputSchemas from "../../../../cli/internal/command/input-schemas.json";
import protocol from "../../../../cli/internal/command/protocol.json";
import operations from "../../../../cli/internal/command/operations.json";
import { createCipheriv, createDecipheriv, randomBytes } from "node:crypto";
import { fetchSession, type AuthSession } from "./session";

export interface CLIStore {
  id: string;
  name: string;
  slug: string;
  status?: string;
}
interface Grant {
  cookie: string;
  userId: string;
  tenantId: string;
  store: CLIStore;
  audience: string;
  expires: number;
  configure?: boolean;
  manage?: boolean;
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
  configure = false,
  manage = false,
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
    configure: configure === true,
    manage: manage === true,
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
  return cliBackendRequest(path, session, "GET", undefined, fetcher);
}

async function cliBackendRequest(
  path: string,
  session: AuthSession,
  method: string,
  body: Record<string, unknown> | undefined,
  fetcher: Fetch,
  multipart?: { bytes: Uint8Array<ArrayBuffer>; contentType: string },
): Promise<Response> {
  const secret = process.env.MARKETPLACE_INTERNAL_AUTH_SECRET;
  if (!secret) throw new Error("CLI connection unavailable");
  return fetcher(
    `${process.env.MARKETPLACE_API_URL ?? "http://localhost:8088"}/api/v1/${path}`,
    {
      method,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
      headers: {
        Accept: "application/json",
        "Content-Type": multipart?.contentType ?? "application/json",
        "X-Internal-Auth": secret,
        "X-User-Id": session.userId,
        "X-Tenant-Id": session.tenantId,
        "X-User-Email": session.email,
      },
      ...(multipart
        ? { body: multipart.bytes }
        : body
          ? { body: JSON.stringify(body) }
          : {}),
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
  const method = request.method;
  if (!["GET", "POST", "PUT", "PATCH", "DELETE"].includes(method))
    return error(405, "method_not_allowed");
  if (method === "GET" && path.length === 1 && path[0] === "version")
    return json(200, {
      ...protocol,
      version: process.env.MARK8LY_CLI_VERSION ?? protocol.version,
      channel: process.env.MARK8LY_CLI_CHANNEL ?? "development",
      operation_count: operations.length,
      revision: process.env.MARK8LY_RELEASE_SHA ?? "unknown",
    });
  if (method !== "GET" && path.length === 1)
    return error(405, "method_not_allowed");
  const url = new URL(request.url);
  for (const name of url.searchParams.keys()) {
    if (/tenant|store.?id|user.?id|^uid$|internal.?auth|acting/i.test(name))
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
    if (method === "GET" && path.length === 1 && path[0] === "context")
      return json(200, {
        data: {
          user_id: session.userId,
          tenant_id: session.tenantId,
          auth_method: "cli_session",
          configure: grant.configure === true,
          manage: grant.manage === true,
          expires_at: new Date(grant.expires).toISOString(),
        },
      });
    if (method === "GET" && path.length === 1 && path[0] === "stores")
      return json(200, { data: [store] });
    if (path[0] !== "stores" || path[1] !== store.id)
      return error(403, "forbidden");
    const relative = path.slice(2);
    const allowed = operations.find((op) => {
      const pattern = op.path.split("/");
      return (
        op.method === method &&
        pattern.length === relative.length &&
        pattern.every((p, i) =>
          p.startsWith(":")
            ? /^[A-Za-z0-9_-]+$/.test(relative[i] ?? "")
            : p === relative[i],
        )
      );
    });
    if (!allowed)
      return error(method === "GET" ? 404 : 405, "operation_not_supported");
    if (allowed.scope === "manage" && grant.manage !== true)
      return error(403, "management_consent_required");
    if (allowed.transport === "websocket")
      return error(406, "use_stream_endpoint");
    const copy =
      method === "POST" &&
      relative.length === 3 &&
      relative[0] === "products" &&
      relative[2] === "copy";
    let multipart:
      { bytes: Uint8Array<ArrayBuffer>; contentType: string } | undefined;
    let body: Record<string, unknown> | undefined;
    if (method !== "GET") {
      if (
        allowed.scope === "manage"
          ? grant.manage !== true
          : grant.configure !== true && grant.manage !== true
      )
        return error(403, "configuration_consent_required");
      if (url.search) return error(400, "invalid_body");
      const contentType = request.headers.get("Content-Type") ?? "";
      if (allowed.transport === "multipart") {
        if (!contentType.startsWith("multipart/form-data;"))
          return error(400, "invalid_body");
        try {
          const bytes = new Uint8Array(
            await readRequestBytes(request, 4 * 1024 * 1024),
          );
          const form = await new Response(bytes, {
            headers: { "Content-Type": contentType },
          }).formData();
          const fields =
            relative.join("/") === "csv-imports"
              ? [
                  { name: "file", type: "file" },
                  { name: "column_mapping", type: "string" },
                ]
              : ((
                  inputSchemas as Record<
                    string,
                    { fields: { name: string; type: string }[] }
                  >
                )[allowed.input ?? ""]?.fields ?? []);
          const parameters = new Map(
            fields.map((field) => [field.name, field.type]),
          );
          if (
            !Array.from(form.values()).some((value) => value instanceof Blob) ||
            Array.from(form.entries()).some(
              ([name, value]) =>
                !parameters.has(name) ||
                (parameters.get(name) === "file"
                  ? !(value instanceof Blob)
                  : typeof value !== "string") ||
                form.getAll(name).length !== 1,
            )
          )
            return error(400, "invalid_body");
          multipart = { bytes, contentType };
        } catch {
          return error(400, "invalid_body");
        }
      } else {
        if (!contentType.startsWith("application/json"))
          return error(400, "invalid_body");
        try {
          body = await readJSONBody(request);
        } catch {
          return error(400, "invalid_body");
        }
        if (
          Object.keys(body).some(
            (name) =>
              /tenant|store.?id|user.?id|^uid$|internal.?auth|acting/i.test(
                name,
              ) && !(copy && name === "target_store_id"),
          )
        )
          return error(400, "identity_override");
        if (
          copy &&
          !stores.some(
            (target) =>
              target.id === body?.target_store_id && target.status === "active",
          )
        )
          return error(404, "target_store_unavailable");
      }
    }
    const general = relative.length === 1 && relative[0] === "general";
    let response: Response;
    if (general) {
      const secret = process.env.PLATFORM_INTERNAL_AUTH_SECRET;
      if (!secret) throw new Error("CLI connection unavailable");
      if (
        body &&
        Object.keys(body).some(
          (name) => !["name", "timezone", "storefront_theme"].includes(name),
        )
      )
        return error(400, "invalid_body");
      response = await fetcher(
        `${process.env.PLATFORM_API_URL ?? "http://localhost:8086"}/internal/stores/${encodeURIComponent(store.id)}`,
        {
          method,
          cache: "no-store",
          redirect: "manual",
          signal: AbortSignal.timeout(15_000),
          headers: {
            Accept: "application/json",
            "Content-Type": "application/json",
            "X-Internal-Auth": secret,
          },
          ...(body
            ? { body: JSON.stringify({ ...body, uid: session.userId }) }
            : {}),
        },
      );
    } else {
      response = await cliBackendRequest(
        `admin/${path.join("/")}${url.search}`,
        session,
        method,
        body,
        fetcher,
        multipart,
      );
    }
    if (response.status >= 300 && response.status < 400)
      return error(502, "upstream_redirect");
    if (response.status === 400 || response.status === 422) {
      const payload = await response.json().catch(() => null);
      const candidate: unknown = payload?.details?.field;
      const known = new Set([
        "body",
        ...Object.values(inputSchemas).flatMap((schema) =>
          schema.fields.map((field) => field.name),
        ),
      ]);
      const parameter =
        typeof candidate === "string" ? candidate.split(".").at(-1) : undefined;
      const field = parameter && known.has(parameter) ? parameter : undefined;
      return json(response.status, {
        error: "invalid_parameters",
        ...(field ? { field } : {}),
      });
    }
    if (!response.ok)
      return error(
        response.status >= 500 ? 502 : response.status,
        "request_refused",
      );
    if (response.status === 204) return json(200, { saved: true });
    if (allowed.transport === "download" || allowed.transport === "stream") {
      const headers = new Headers({
        "Cache-Control": "no-store",
        "X-Content-Type-Options": "nosniff",
      });
      for (const name of ["Content-Type", "Content-Disposition"]) {
        const value = response.headers.get(name);
        if (value) headers.set(name, value);
      }
      return new Response(response.body, { status: response.status, headers });
    }

    const result = await response.json();
    if (
      general &&
      (result?.data?.id !== store.id ||
        result?.data?.tenant_id !== session.tenantId)
    )
      return error(502, "invalid_store_response");
    return json(response.status, result);
  } catch {
    return error(502, "store_access_unavailable");
  }
}

async function readJSONBody(
  request: Request,
): Promise<Record<string, unknown>> {
  const body: unknown = JSON.parse(
    Buffer.from(await readRequestBytes(request, 1024 * 1024)).toString("utf8"),
  );
  if (!body || typeof body !== "object" || Array.isArray(body))
    throw new Error("invalid body");
  return body as Record<string, unknown>;
}

async function readRequestBytes(
  request: Request,
  limit: number,
): Promise<ArrayBuffer> {
  const reader = request.body?.getReader();
  if (!reader) throw new Error("missing body");
  const chunks: Uint8Array[] = [];
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > limit) {
        await reader.cancel();
        throw new Error("body too large");
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }
  return Uint8Array.from(Buffer.concat(chunks)).buffer;
}
