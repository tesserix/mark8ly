import { expect, test } from "@playwright/test";

import { isReservedSlug, SLUG_PATTERN } from "../../lib/slug";

test("slugs ending in admin are reserved for the admin app", () => {
  for (const slug of ["sysadmin", "shop-admin", "admin"]) {
    expect(isReservedSlug(slug), slug).toBe(true);
  }
  for (const slug of ["admin-shop", "administer", "bondi-store"]) {
    expect(isReservedSlug(slug), slug).toBe(false);
    expect(SLUG_PATTERN.test(slug), slug).toBe(true);
  }
});
