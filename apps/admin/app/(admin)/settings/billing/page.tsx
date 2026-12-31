import { noAccess } from "@/components/layout/NoAccess";
import { AdminPage } from '@/components/layout'
import { getServerSessionContext, isPrimaryOwner } from '@/lib/auth/serverSession'
import { subscriptionCopy } from '@/lib/copy/subscription'
import { BillingClient } from './BillingClient'

const copy = subscriptionCopy.billing

/**
 * /settings/billing — billing dashboard.
 *
 * Server component: resolves storeId from the session context then
 * delegates all data fetching + rendering to BillingClient (client
 * component with React Query).
 *
 * The (admin) route group layout handles auth/tenant middleware — this
 * page never touches auth directly.
 */
export default async function BillingPage() {
  const denied = await noAccess("/settings/billing");
  if (denied) return denied;

  const { currentStore, role, tenant, userId, email } = await getServerSessionContext()
  // #1565: billing stays with the main owner; the API refuses co-owners.
  const coOwner = role === 'owner' && !!tenant && !isPrimaryOwner(tenant, userId, email)

  return (
    <AdminPage
      eyebrow="Account"
      title={copy.heading}
      description={copy.description}
    >
      {coOwner ? (
        <p className="text-sm text-foreground-secondary">
          Billing is managed by the main owner, {tenant?.owner_email}. Ask them to change the plan or payment method.
        </p>
      ) : currentStore ? (
        <BillingClient storeId={currentStore.id} storeName={currentStore.name} />
      ) : (
        <p className="text-sm text-[var(--danger)]">
          No store found. Please create a store before managing billing.
        </p>
      )}
    </AdminPage>
  )
}
