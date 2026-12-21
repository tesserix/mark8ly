import { noAccess } from "@/components/layout/NoAccess";
import type { Metadata } from "next";
import { redirect } from "next/navigation";

export const metadata: Metadata = { title: "Single sign-on" };

// Hidden: SSO routes are not mounted on AWS (IDENTITY_PROVIDER=cognito). SSOClient stays for
// the Cognito port; restore the page and its navigation entry then.
export default async function SSOSettingsPage() {
  const denied = await noAccess("/settings/sso");
  if (denied) return denied;
  redirect("/settings");
}
