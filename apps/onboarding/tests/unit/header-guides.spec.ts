import { expect, test } from "@playwright/test";
import path from "node:path";
import { createElement, type ComponentType } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { loadTsxExport } from "./helpers/load-tsx";

test("desktop and mobile navigation link directly to the guides hub", () => {
  const Header = loadTsxExport<ComponentType>(
    path.join(__dirname, "../../components/marketing/Header.tsx"),
    "Header",
    __dirname,
  );
  const html = renderToStaticMarkup(createElement(Header));
  for (const label of ["Primary", "Mobile primary"]) {
    const nav = html.match(new RegExp(`<nav[^>]*aria-label="${label}"[^>]*>([\\s\\S]*?)</nav>`));
    expect(nav, `${label} navigation is rendered`).not.toBeNull();
    expect(nav![1]).toMatch(/<a\b[^>]*href="\/guides"[^>]*>Guides<\/a>/);
  }
});
