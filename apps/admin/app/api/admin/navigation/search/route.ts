import { getInStorePermissions } from "@/lib/api/instore-api";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { createNavigationSearch, MAX_QUERY_LENGTH } from "@/lib/navigation-search";

const headers = { "Cache-Control": "private, no-store" };

export async function GET(request: Request) {
  const { userId, tenantId, email, role, currentStore } = await getServerSessionContext();
  if (!userId || !tenantId || !role) {
    return Response.json({ error: "Unauthorized" }, { status: 401, headers });
  }

  const query = new URL(request.url).searchParams.get("q") ?? "";
  if (query.length > MAX_QUERY_LENGTH) {
    return Response.json({ error: "Query too long" }, { status: 400, headers });
  }
  const inStore =
    currentStore && role !== "viewer" && role !== "cashier"
      ? await getInStorePermissions(currentStore.id, { userId, tenantId, email })
      : null;
  const search = createNavigationSearch(role, inStore?.enabled ?? false);
  return Response.json({ results: search(query) }, { headers });
}
