"use server";

import { cookies } from "next/headers";
import { authorizeCLIForSession } from "@/lib/auth/cli-access";
import type { CLIBrowserRequest } from "@/lib/auth/cli-browser";
import { fetchSession } from "@/lib/auth/session";

export async function approveCLIConnection(
  request: CLIBrowserRequest,
  idToken: string,
) {
  try {
    const jar = await cookies();
    const cookieHeader = jar
      .getAll()
      .map(({ name, value }) => `${name}=${value}`)
      .join("; ");
    const session = await fetchSession(cookieHeader);
    const store = await authorizeCLIForSession(
      request,
      idToken,
      session,
      process.env.MARKETPLACE_API_URL ?? "http://localhost:8088",
    );
    return { ok: true as const, store };
  } catch {
    return {
      ok: false as const,
      message:
        "Could not authorize this store. Complete sign-in and verification, confirm your account has store access, and check that the CLI API is available.",
    };
  }
}
