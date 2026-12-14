import { describe, expect, it } from "vitest";

import type { CustomDomain } from "@/lib/api/settings-tier2-api";

import { shopAddress } from "./shop-address";

const domain = (d: string, status: CustomDomain["status"]) => ({ domain: d, status }) as CustomDomain;

describe("shopAddress", () => {
  it("uses the admin's own base domain on development", () => {
    expect(shopAddress("bondi", "bondi-admin.dev.mark8ly.com", [])).toBe("bondi.dev.mark8ly.com");
  });

  it("uses mark8ly.com in production", () => {
    expect(shopAddress("bondi", "bondi-admin.mark8ly.com", [])).toBe("bondi.mark8ly.com");
  });

  it("prefers the store's active custom domain", () => {
    expect(
      shopAddress("bondi", "admin.bondi.com.au", [domain("pending.example.com", "pending"), domain("bondi.com.au", "active")]),
    ).toBe("bondi.com.au");
  });
});
