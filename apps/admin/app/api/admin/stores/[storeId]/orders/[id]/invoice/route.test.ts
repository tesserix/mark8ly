import { beforeEach, describe, expect, it, vi } from "vitest";

const buildDocument = vi.fn((a: unknown) => ({ ...(a as object), document_number: "INV-1" }));
vi.mock("@/lib/invoices/build", () => ({ buildDocument: (a: unknown) => buildDocument(a) }));
vi.mock("@/lib/invoices/InvoicePdf", () => ({ InvoicePdf: () => null }));
vi.mock("@react-pdf/renderer", () => ({ pdf: () => ({ toBuffer: async () => new Uint8Array([37, 80, 68, 70]) }) }));
vi.mock("@/lib/auth/serverSession", () => ({
  getServerSessionContext: async () => ({
    userId: "u1",
    tenantId: "t1",
    email: "staff-member@example.test",
    currentStore: { id: "s1" },
  }),
}));
const branding = vi.hoisted(() => ({ value: { support_email: "help@shop.example" } as Record<string, unknown> | null }));
vi.mock("@/lib/api/marketplace-api", () => ({
  getOrder: async () => ({ order_number: "M-IND-1" }),
  getBranding: async () => branding.value,
}));

import { GET } from "./route";

const call = () => GET(new Request("https://x/"), { params: Promise.resolve({ storeId: "s1", id: "o1" }) });

describe("admin invoice download", () => {
  beforeEach(() => buildDocument.mockClear());

  it("prints the store's support email, not the signed-in user's", async () => {
    await call();
    expect(buildDocument.mock.calls[0]![0]).toMatchObject({ contactEmail: "help@shop.example" });
  });

  it("prints no email when the store has none set", async () => {
    branding.value = { support_email: "" };
    await call();
    expect((buildDocument.mock.calls[0]![0] as { contactEmail?: string }).contactEmail).toBeUndefined();
  });
});
