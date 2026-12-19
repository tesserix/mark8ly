import { expect, it } from "vitest";
import { getArticle, getArticles, getHeadings } from "./help";

it("makes the Easyship walkthrough discoverable from Help, Shipping and Orders", () => {
  expect(getArticles().find(({ slug }) => slug === "easyship")?.category).toBe("Store Setup");
  for (const slug of ["shipping", "orders"]) {
    expect(getArticle(slug)?.content).toContain("](/support/help/easyship)");
  }
  const guide = getArticle("easyship");
  expect(guide?.title).toContain("Easyship");
  const headings = getHeadings(guide!.content);
  expect(new Set(headings.map(({ slug }) => slug)).size).toBe(headings.length);
  expect(headings.length).toBeGreaterThan(3);
  expect(getArticle("unlisted-easyship")).toBeNull();
});
