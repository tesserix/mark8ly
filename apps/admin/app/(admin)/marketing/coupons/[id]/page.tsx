import { noAccess, ReadOnlyFor, WriteControls } from "@/components/layout/NoAccess";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { getCoupon } from "@/lib/api/coupons-api";
import { Breadcrumbs } from "@/components/layout";
import { CouponDetailSummary } from "@/components/marketing/coupons/CouponDetailSummary";
import { CouponUsageTable } from "@/components/marketing/coupons/CouponUsageTable";
import { CouponStatusToggle } from "@/components/marketing/coupons/CouponStatusToggle";
import { notFound } from "next/navigation";

interface CouponDetailPageProps {
  params: Promise<{ id: string }>;
}

export default async function CouponDetailPage({
  params,
}: CouponDetailPageProps) {
  const denied = await noAccess("/marketing/coupons/[id]");
  if (denied) return denied;

  const session = await getServerSessionContext();
  const { tenantName, email, currentStore, userId, tenantId } = session;
  const { id } = await params;

  if (!currentStore) {
    notFound();
  }

  const response = await getCoupon(currentStore.id, id, { userId, tenantId });
  if (!response) {
    notFound();
  }

  return (
    <main className="flex flex-col gap-8">
      <Breadcrumbs
        items={[
          { label: "Marketing", href: "/marketing/campaigns" },
          { label: "Coupons", href: "/marketing/coupons" },
          { label: response.data.code },
        ]}
      />
      <ReadOnlyFor route="/marketing/coupons/[id]" />

      <header className="flex flex-col gap-2">
        <p className="eyebrow">Coupon</p>
        <h1 className="font-serif text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {response.data.code}
        </h1>
        <WriteControls route="/marketing/coupons/[id]" className="mt-2">
          <CouponStatusToggle id={response.data.id} status={response.data.status} />
        </WriteControls>
      </header>

      <CouponDetailSummary coupon={response.data} timeZone={currentStore.timezone} />

      <section className="flex flex-col gap-4 border-t border-border-subtle pt-8">
        <h2 className="font-serif text-2xl font-medium text-foreground">
          Usage history
        </h2>
        <CouponUsageTable
          usages={response.usage ?? []}
          total={response.usage_total ?? 0}
          timeZone={currentStore.timezone}
        />
      </section>
    </main>
  );
}
