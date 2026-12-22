import { userMessage } from "@repo/ui/user-message";
import { noAccess } from "@/components/layout/NoAccess";
import type { Metadata } from "next";
import { cookies, headers } from "next/headers";
import { AdminPage, PageSection } from "@/components/layout";
import { getMyProviders } from "@/lib/auth/auth-bff";
import { messageForCognitoGoogleError } from "@/lib/auth/google-sign-in-admin";
import { cognitoGoogleSignIn } from "@/lib/config";
import { classifyAdminHost } from "@/lib/auth/host-policy";
import { PasskeysClient } from "./PasskeysClient";
import { listPasskeysAction } from "./passkey-actions";
import { SecurityClient } from "./SecurityClient";

export const metadata: Metadata = { title: "Security" };

export default async function SecurityPage({
  searchParams,
}: {
  searchParams: Promise<{
    google_linked?: string;
    google_link_cancelled?: string;
    google_link_error?: string;
  }>;
}) {
  const query = await searchParams;
  const denied = await noAccess("/settings/security");
  if (denied) return denied;

  const c = await cookies();
  const cookieHeader = c
    .getAll()
    .map((x) => `${x.name}=${x.value}`)
    .join("; ");

  let providers: {
    providerId: string;
    email?: string;
    passwordRemovalPending?: boolean;
  }[] = [];
  let loadError: string | null = null;
  try {
    const result = await getMyProviders(cookieHeader);
    providers = result.providers;
  } catch (err) {
    loadError =
      userMessage(err, "Could not load providers.");
  }

  // Loaded on the server like the providers above; omitted for ineligible (demo) accounts.
  const h = await headers();
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "";
  const customAdminHost = classifyAdminHost(host).kind === "custom_admin";
  const passkeys = customAdminHost ? null : await listPasskeysAction();
  const loadFailed = passkeys !== null && !passkeys.ok;
  const showPasskeys = customAdminHost || loadFailed || (passkeys?.ok && passkeys.data.eligible);

  return (
    <AdminPage
      eyebrow="Settings"
      title="Security"
      description="Manage how you sign in to your store dashboard."
    >
      <PageSection
        title="Linked sign-in methods"
        description="Switch to Google-only sign-in to remove password access from your account. Your Google account must use the same email."
      >
        <SecurityClient
          initialProviders={providers}
          loadError={loadError}
          canLinkGoogle={cognitoGoogleSignIn}
          linked={query.google_linked === "1"}
          cancelled={query.google_link_cancelled === "1"}
          linkError={
            query.google_link_error
              ? messageForCognitoGoogleError(query.google_link_error)
              : null
          }
          passwordRemovalPending={providers.some(
            (p) => p.passwordRemovalPending,
          )}
        />
      </PageSection>
      {showPasskeys && (
        <PageSection
          title="Passkeys"
          description="Sign in with Face ID, your fingerprint or a security key instead of your password."
        >
          <PasskeysClient
            initialPasskeys={passkeys?.ok ? passkeys.data.passkeys : []}
            customAdminHost={customAdminHost}
            loadError={loadFailed}
            host={host}
          />
        </PageSection>
      )}
    </AdminPage>
  );
}
