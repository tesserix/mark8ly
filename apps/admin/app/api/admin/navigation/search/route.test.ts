import { expect, it, vi } from "vitest";
import { GET } from "./route";

const session = vi.hoisted(() => vi.fn());
vi.mock("@/lib/auth/serverSession", () => ({ getServerSessionContext: session }));
vi.mock("@/lib/api/instore-api", () => ({ getInStorePermissions: vi.fn() }));

const request = (q: string) =>
  new Request("https://admin.example.test/api/admin/navigation/search?role=owner&q=" + q);

it("requires a session and uses only its role for private results", async () => {
  session.mockResolvedValueOnce({});
  expect((await GET(request("support"))).status).toBe(401);
  session.mockResolvedValue({ userId: "user", tenantId: "tenant", role: "viewer" });
  const response = await GET(request("support"));
  expect(response.headers.get("cache-control")).toContain("no-store");
  const { results } = await response.json();
  expect(results).toContainEqual(expect.objectContaining({ href: "/support/tickets" }));
  expect(results).not.toContainEqual(expect.objectContaining({ href: "/support/tickets/new" }));
  expect((await GET(request("a".repeat(121)))).status).toBe(400);
});

it("checks the active store before returning a sales link", async () => {
  const { getInStorePermissions } = await import("@/lib/api/instore-api");
  session.mockResolvedValue({
    userId: "user",
    tenantId: "tenant",
    role: "staff",
    currentStore: { id: "active" },
  });
  vi.mocked(getInStorePermissions).mockResolvedValueOnce({ enabled: false, canDiscount: false });
  expect((await (await GET(request("pos"))).json()).results).toEqual([]);
  vi.mocked(getInStorePermissions).mockResolvedValueOnce({ enabled: true, canDiscount: false });
  expect((await (await GET(request("pos"))).json()).results).toEqual([
    expect.objectContaining({ href: "/sell" }),
  ]);
  expect(getInStorePermissions).toHaveBeenCalledWith(
    "active",
    expect.objectContaining({ tenantId: "tenant", userId: "user" }),
  );
});
