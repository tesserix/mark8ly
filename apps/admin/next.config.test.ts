import { expect, it } from "vitest";
import config from "./next.config";

it("allows loopback form delivery only on the CLI login page", async () => {
  const routes = await config.headers!();
  const all = routes.find((route) => route.source === "/:path*")!;
  const cli = routes.find((route) => route.source === "/cli/login")!;
  expect(cli).toBeDefined();
  const csp = (headers: typeof all.headers) =>
    headers.find((header) => header.key === "Content-Security-Policy")?.value;
  expect(csp(all.headers)).not.toContain("http://127.0.0.1:*");
  expect(csp(cli.headers)).toContain("form-action 'self' http://127.0.0.1:*");
  expect(cli.headers).toContainEqual({
    key: "Referrer-Policy",
    value: "origin",
  });
  expect(cli.headers).toContainEqual({
    key: "X-Mark8ly-CLI-Protocol",
    value: "1",
  });
  expect(cli.headers).toContainEqual({
    key: "Cache-Control",
    value: "no-store",
  });
});
