import { prepareCLIConnection } from "./actions";
import type { Metadata } from "next";
import { CLIConnect } from "@/components/auth/CLIConnect";
import { parseCLIBrowserRequest } from "@/lib/auth/cli-browser";

export const metadata: Metadata = {
  title: "Connect Mark8ly CLI",
  robots: { index: false, follow: false },
};
export const dynamic = "force-dynamic";

export default async function CLILoginPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  let request;
  try {
    request = parseCLIBrowserRequest(await searchParams);
  } catch {
    return (
      <main className="mx-auto max-w-md px-6 py-12">
        <h1 className="text-2xl font-semibold">Invalid CLI connection</h1>
        <p>Start login again from your terminal to open a fresh connection.</p>
      </main>
    );
  }
  const result = await prepareCLIConnection(request);
  return (
    <CLIConnect
      key={request.state}
      request={request}
      initialStore={result.ok ? result.store : null}
      initialError={
        !result.ok && result.code !== "sign_in_required" ? result.message : null
      }
    />
  );
}
