import type { SessionHeaders } from "./marketplace-api";

export async function submitShippitConnection(
  storeId: string,
  input: { warehouse_id: string; api_key: string },
  session: SessionHeaders,
): Promise<
  { ok: true; state: "verified" | "ready" } | { ok: false; message: string }
> {
  const base = process.env.MARKETPLACE_API_URL ?? "";
  // Secret submissions require TLS even when the rest of local development uses HTTP.
  let target: URL;
  try {
    target = new URL(
      `/api/v1/admin/stores/${encodeURIComponent(storeId)}/settings/shipping/shippit/connect`,
      base,
    );
    if (target.protocol !== "https:" || target.username || target.password)
      throw new Error();
  } catch {
    return {
      ok: false,
      message: "Secure Shippit setup is unavailable. Try again later.",
    };
  }
  try {
    const response = await fetch(target, {
      method: "POST",
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(28000),
      headers: {
        "Content-Type": "application/json",
        "X-User-Id": session.userId,
        "X-Tenant-Id": session.tenantId,
        ...(process.env.MARKETPLACE_INTERNAL_AUTH_SECRET
          ? { "X-Internal-Auth": process.env.MARKETPLACE_INTERNAL_AUTH_SECRET }
          : {}),
      },
      body: JSON.stringify(input),
    });
    if (response.status === 409)
      return {
        ok: false,
        message:
          "Use a dedicated Shippit account for this store and pickup location. Contact support if setup remains unavailable.",
      };
    if (response.status === 401 || response.status === 403)
      return { ok: false, message: "Your session or owner permission changed. Sign in again." };
    if (!response.ok) {
      // The API writes these messages for merchants; they never contain the key.
      const body = (await response.json().catch(() => null)) as { message?: unknown } | null;
      const message = typeof body?.message === "string" && body.message.length < 400 ? body.message : null;
      return {
        ok: false,
        message:
          message ??
          "Could not finish setup. Refresh delivery settings before retrying. Check your staging key and matching Shippit pickup address; contact support if setup remains incomplete.",
      };
    }
    const data = (await response.json()) as { data?: { state?: string } };
    if (data.data?.state === "verified" || data.data?.state === "ready")
      return { ok: true, state: data.data.state };
  } catch {
    /* Transport and provider errors can contain request details; never expose them. */
  }
  return {
    ok: false,
    message:
      "Setup could not be confirmed. Refresh delivery settings before trying again.",
  };
}
