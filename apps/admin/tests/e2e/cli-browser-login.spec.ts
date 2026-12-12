import { randomBytes } from "node:crypto";
import { test, expect } from "@playwright/test";
import { createServer, type Server } from "node:http";
import { get as httpGet } from "node:http";
import { spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

let fixture: Server;
let certificateDir: string;
let app: ChildProcess;
let origin: string;
let api: string;
let appLog = "";
let challenge: "none" | "totp" | "email" = "none";
let googleReturnTo = "";
let multipleTenants = false;
let deliveryMode = "carrier";
const syntheticSession = randomBytes(24).toString("base64url");
const root = path.resolve(__dirname, "../../../..");

async function listen(server: Server) {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  return (server.address() as { port: number }).port;
}

async function stop(process: ChildProcess) {
  if (process.exitCode !== null || process.signalCode !== null) return;
  const exited = once(process, "exit");
  process.kill("SIGTERM");
  await exited;
}

test.beforeAll(async () => {
  test.setTimeout(120_000);
  fixture = createServer(async (request, response) => {
    const url = new URL(request.url!, "http://fixture");
    response.setHeader("Content-Type", "application/json");
    const send = (value: unknown) => response.end(JSON.stringify(value));
    const sessionCookie = () =>
      response.setHeader(
        "Set-Cookie",
        `m8_session=${syntheticSession}; Path=/; HttpOnly; SameSite=Lax`,
      );
    if (url.pathname === "/api/v1/users/me/tenants")
      return send({
        data: [
          { tenant_id: "tenant-a", name: "Wear Your Art", role: "owner" },
          ...(multipleTenants
            ? [{ tenant_id: "tenant-b", name: "Another Store", role: "owner" }]
            : []),
        ],
      });
    if (url.pathname === "/auth/google/start") {
      let raw = "";
      for await (const chunk of request) raw += chunk;
      googleReturnTo = JSON.parse(raw).return_to;
      return send({
        data: {
          auth_url: `${api}/fixture-google`,
          binding: randomBytes(24).toString("base64url"),
        },
      });
    }
    if (url.pathname === "/fixture-google") {
      response.statusCode = 303;
      response.setHeader(
        "Location",
        `${origin}/auth/google/callback?code=fixture-code&state=fixture-state`,
      );
      return response.end();
    }
    if (url.pathname === "/auth/google/callback") {
      if (challenge === "none") sessionCookie();
      else
        response.setHeader(
          "Set-Cookie",
          "m8_mfa_pending=fixture-pending; Path=/; HttpOnly; SameSite=Lax",
        );
      return send({
        data: {
          kind: "seller",
          uid: "user-a",
          email: "synthetic@example.test",
          tenant_id: "tenant-a",
          return_to: googleReturnTo,
          mfa_required: challenge === "totp",
          email_otp_required: challenge === "email",
        },
      });
    }
    if (url.pathname === "/auth/login") {
      if (challenge === "none") sessionCookie();
      else
        response.setHeader(
          "Set-Cookie",
          "m8_mfa_pending=synthetic-pending; Path=/; HttpOnly; SameSite=Lax",
        );
      return send({
        data: {
          uid: "user-a",
          email: "synthetic@example.test",
          tenant_id: "tenant-a",
          mfa_required: challenge === "totp",
          email_otp_required: challenge === "email",
        },
      });
    }
    if (url.pathname === "/auth/mfa-challenge") {
      sessionCookie();
      return send({
        data: {
          user_id: "user-a",
          email: "synthetic@example.test",
          tenant_id: "tenant-a",
        },
      });
    }
    if (url.pathname === "/auth/otp/verify") {
      sessionCookie();
      return send({
        authenticated: true,
        uid: "user-a",
        tenant_id: "tenant-a",
      });
    }
    if (url.pathname === "/auth/session") {
      if (!request.headers.cookie?.includes(`m8_session=${syntheticSession}`)) {
        response.statusCode = 401;
        return send({ error: "no_session" });
      }
      return send({
        data: {
          user_id: "user-a",
          tenant_id: "tenant-a",
          email: "synthetic@example.test",
        },
      });
    }
    if (
      request.headers["x-internal-auth"] !== "synthetic-internal-secret" ||
      request.headers["x-user-id"] !== "user-a" ||
      request.headers["x-tenant-id"] !== "tenant-a"
    ) {
      response.statusCode = 403;
      return send({ error: "forbidden" });
    }
    if (url.pathname === "/api/v1/admin/stores")
      return send({
        data: [
          {
            id: "store-a",
            slug: "wear-your-art",
            name: "Wear Your Art",
            status: "active",
          },
        ],
      });
    if (
      url.pathname === "/api/v1/admin/stores/store-a/settings/delivery/mode" &&
      request.method === "PUT"
    ) {
      let raw = "";
      for await (const chunk of request) raw += chunk;
      deliveryMode = JSON.parse(raw).mode;
      return send({ mode: deliveryMode });
    }
    response.statusCode = 404;
    send({ error: "not_found" });
  });
  api = `http://127.0.0.1:${await listen(fixture)}`;
  const reservation = createServer();
  const port = await listen(reservation);
  await new Promise<void>((resolve, reject) =>
    reservation.close((error) => (error ? reject(error) : resolve())),
  );
  certificateDir = await mkdtemp(path.join(tmpdir(), "mark8ly-cli-tls-"));
  origin = `http://localhost:${port}`;
  app = spawn(
    process.execPath,
    [
      path.join(root, "node_modules/next/dist/bin/next"),
      "dev",
      "--webpack",
      "--port",
      String(port),
    ],
    {
      cwd: path.join(root, "apps/admin"),
      env: {
        ...process.env,
        NEXT_TELEMETRY_DISABLED: "1",
        NODE_ENV: "development",
        PLATFORM_API_URL: api,
        MARKETPLACE_API_URL: api,
        AUTH_BFF_URL: api,
        SESSION_ENCRYPT_KEY: "12345678901234567890123456789012",
        MARKETPLACE_INTERNAL_AUTH_SECRET: "synthetic-internal-secret",
        NEXT_PUBLIC_ADMIN_URL: origin,
        NEXT_PUBLIC_GOOGLE_SIGNIN: "true",
        SESSION_COOKIE_DOMAIN: "",
      },
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  app.stdout!.on("data", (data) => {
    appLog += data.toString();
  });
  app.stderr!.on("data", (data) => {
    appLog += data.toString();
  });
  const deadline = Date.now() + 90_000;
  while (Date.now() < deadline) {
    if (app.exitCode !== null)
      throw new Error(`Local admin exited: ${appLog.slice(-5000)}`);
    try {
      const ready = await new Promise<boolean>((resolve, reject) => {
        const request = httpGet(
          `${origin}/cli/login`,

          (response) => {
            response.resume();
            resolve(
              response.statusCode === 200 &&
                response.headers["x-mark8ly-cli-protocol"] === "1",
            );
          },
        );
        request.on("error", reject);
        request.setTimeout(2000, () =>
          request.destroy(new Error("readiness timeout")),
        );
      });
      if (ready) {
        const status = (pathname: string, host?: string) =>
          new Promise<number | undefined>((resolve, reject) => {
            const probe = httpGet(
              `${origin}${pathname}`,
              { headers: host ? { Host: host } : {} },
              (response) => {
                response.resume();
                resolve(response.statusCode);
              },
            );
            probe.on("error", reject);
          });
        expect(await status("/api/cli/context")).toBe(401);
        expect(
          await status("/api/cli/context", "wear-your-art-admin.mark8ly.com"),
        ).toBe(404);
        return;
      }
    } catch {
      /* Wait for the local app's readiness response. */
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(`Local admin did not start: ${appLog.slice(-5000)}`);
});

test.afterAll(async () => {
  if (certificateDir)
    await rm(certificateDir, { recursive: true, force: true });
  if (app) await stop(app);
  if (fixture)
    await new Promise<void>((resolve, reject) =>
      fixture.close((error) => (error ? reject(error) : resolve())),
    );
});

for (const provider of ["password", "google"] as const) {
  for (const kind of ["none", "totp", "email"] as const) {
    test(`browser ${provider} sign-in returns the token to the CLI after ${kind} verification on loopback`, async ({
      page,
    }) => {
      challenge = kind;
      multipleTenants = provider === "google";
      const browserOrigin = origin;
      const dir = await mkdtemp(path.join(tmpdir(), "mark8ly-browser-"));
      const cli = spawn(
        path.join(root, "cli/bin/mark8ly"),
        [
          "--json",
          "login",
          "https://wear-your-art-admin.mark8ly.com",
          "--api-url",
          origin,
          "--login-origin",
          browserOrigin,
          "--no-browser",
        ],
        {
          env: { ...process.env, MARK8LY_CONFIG_DIR: dir },
          stdio: ["ignore", "pipe", "pipe"],
        },
      );
      let output = "";
      let progress = "";
      cli.stdout!.on("data", (data) => {
        output += data.toString();
      });
      const launch = new Promise<string>((resolve) =>
        cli.stderr!.on("data", (data) => {
          progress += data.toString();
          const line = progress
            .split("\n")
            .find((line) => line.startsWith(`${browserOrigin}/cli/login?`));
          if (line) resolve(line);
        }),
      );
      const exit = once(cli, "exit");
      const requestMetadata: { method: string; path: string }[] = [];
      const browserErrors: string[] = [];
      page.on("request", (request) =>
        requestMetadata.push({
          method: request.method(),
          path: new URL(request.url()).pathname,
        }),
      );
      page.on("pageerror", (error) => browserErrors.push(error.message));
      try {
        const requests: string[] = [];
        page.on("request", (request) => requests.push(request.url()));
        await page.goto(await launch);
        await expect(
          page.getByRole("heading", { name: "Connect Mark8ly CLI" }),
        ).toBeVisible();
        if (provider === "google") {
          await page
            .getByRole("button", { name: "Continue with Google" })
            .click();
        } else {
          await page.getByLabel("Email address").fill("synthetic@example.test");
          await page
            .getByLabel("Password", { exact: true })
            .fill("synthetic-password");
          await page
            .getByRole("button", { name: "Sign in", exact: true })
            .click();
        }
        if (kind !== "none") {
          await expect(
            page.getByRole("button", { name: "Connect CLI", exact: true }),
          ).not.toBeVisible();
          await page
            .getByLabel(kind === "email" ? "Sign-in code" : "Verification code")
            .fill("123456");
          await page
            .getByRole("button", { name: "Verify and continue" })
            .click();
        }
        await expect(
          page.getByText("Wear Your Art", { exact: true }),
        ).toBeVisible();
        const configure = provider === "password" && kind === "none";
        if (configure)
          await page
            .getByRole("checkbox", { name: /Allow store configuration/ })
            .check();
        const callbackRequest = page.waitForRequest(
          (request) =>
            new URL(request.url()).pathname === "/callback" &&
            request.method() === "POST",
        );
        await page
          .getByRole("button", { name: "Connect CLI", exact: true })
          .click();
        expect(await (await callbackRequest).headerValue("origin")).toBe(
          browserOrigin,
        );
        await expect(
          page.getByText("Mark8ly CLI connection complete.", { exact: false }),
        ).toBeVisible();
        const [code] = await exit;
        expect(code).toBe(0);
        expect(JSON.parse(output)).toMatchObject({
          user_id: "user-a",
          tenant_id: "tenant-a",
          store: { slug: "wear-your-art" },
        });
        expect(output + progress + requests.join("\n")).not.toContain(
          syntheticSession,
        );
        expect(
          JSON.parse(await readFile(path.join(dir, "session.json"), "utf8")),
        ).toMatchObject({ identity: { auth_method: "cli_session" } });
        const write = spawn(
          path.join(root, "cli/bin/mark8ly"),
          ["--json", "request", "PUT", "settings/delivery/mode", "--file", "-"],
          {
            env: { ...process.env, MARK8LY_CONFIG_DIR: dir },
            stdio: ["pipe", "pipe", "pipe"],
          },
        );
        let writeOut = "";
        let writeErr = "";
        write.stdout!.on("data", (data) => {
          writeOut += data.toString();
        });
        write.stderr!.on("data", (data) => {
          writeErr += data.toString();
        });
        const writeExit = once(write, "exit");
        write.stdin!.end(JSON.stringify({ mode: "own" }));
        const [writeCode] = await writeExit;
        expect(writeCode).toBe(configure ? 0 : 4);
        if (configure) {
          expect(JSON.parse(writeOut)).toMatchObject({
            store_id: "store-a",
            response: { mode: "own" },
          });
          expect(deliveryMode).toBe("own");
        } else
          expect(JSON.parse(writeErr)).toMatchObject({
            error: { code: "forbidden" },
          });
      } catch (error) {
        const location = new URL(page.url());
        console.log(
          "Browser diagnostic:",
          JSON.stringify({
            path: location.pathname,
            queryKeys: Array.from(location.searchParams.keys()),
            requests: requestMetadata,
            errors: browserErrors,
          }),
        );
        throw error;
      } finally {
        await stop(cli);
        await rm(dir, { recursive: true, force: true });
      }
    });
  }
}
