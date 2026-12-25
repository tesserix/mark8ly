// Server component rendered inside /account/orders/[id].
// Fetches the order's return requests server-side (so the banner is
// already filled in on first paint) and renders the appropriate state.
//
// States:
//   requested → "Awaiting review" banner with case number
//   approved  → "Approved" banner + pickup_details if populated
//   rejected  → "Rejected" banner with reason
//   received  → "We've received your package"
//   refunded  → "Refund processed" (soft — totals show the refund line too)

import { cookies, headers } from "next/headers";
import { resolveStoreSlug } from "@/lib/slug";

import Link from "next/link";
import { StepList } from "@/components/StepList";
import { returnSteps } from "@/lib/order-progress";
import { moneyLocale } from "@/lib/money-locale";

interface Props {
  orderId: string;
  /** Already fetched by the order page; fetched here when absent. */
  returns?: StorefrontReturn[];
}

export interface StorefrontReturn {
  id: string;
  return_number: string;
  type: "return" | "replace";
  status: "requested" | "approved" | "received" | "refunded" | "rejected";
  reason?: string;
  notes?: string;
  pickup_details?: string;
  reject_reason?: string;
  currency_code: string;
  requested_at: string;
  approved_at?: string;
  rejected_at?: string;
  received_at?: string;
  refunded_at?: string;
  refund_amount?: string;
}

const MARKETPLACE_API_URL =
  process.env.MARKETPLACE_API_URL ?? "http://localhost:8088";
function storefrontKey(): string {
  return process.env.MARKETPLACE_STOREFRONT_KEY ?? "";
}

export async function fetchReturns(
  slug: string,
  orderId: string,
  sessionCookie: string,
): Promise<StorefrontReturn[]> {
  return (await fetchOrderReturns(slug, orderId, sessionCookie)).returns;
}

/** The order's returns, and whether every item is already in one. */
export async function fetchOrderReturns(
  slug: string,
  orderId: string,
  sessionCookie: string,
): Promise<{ returns: StorefrontReturn[]; allItemsReturned: boolean }> {
  const none = { returns: [], allItemsReturned: false };
  const url = `${MARKETPLACE_API_URL}/api/v1/storefront/stores/${encodeURIComponent(slug)}/orders/${encodeURIComponent(orderId)}/returns`;
  try {
    const res = await fetch(url, {
      method: "GET",
      headers: {
        Accept: "application/json",
        "X-Storefront-Key": storefrontKey(),
        Cookie: sessionCookie ? `mp_customer_session=${sessionCookie}` : "",
      },
      cache: "no-store",
    });
    if (!res.ok) return none;
    const body = (await res.json()) as { returns?: StorefrontReturn[]; all_items_returned?: boolean };
    return { returns: body.returns ?? [], allItemsReturned: body.all_items_returned === true };
  } catch {
    return none;
  }
}

export async function ReturnStatusBanner({ orderId, returns: given }: Props) {
  const h = await headers();
  const slug = await resolveStoreSlug(h.get("host"));
  if (!slug) return null;
  const cookieStore = await cookies();
  const session = cookieStore.get("mp_customer_session")?.value ?? "";
  if (!session) return null;

  const returns = given ?? (await fetchReturns(slug, orderId, session));
  // Show the most recent active (non-final) return first; if everything
  // is terminal we still show the latest so the customer has record of
  // what happened.
  if (returns.length === 0) return null;
  // One card per request, newest first (the API already sorts them).
  return (
    <div className="space-y-3">
      {returns.map((r) => (
        <Banner key={r.id} r={r} orderId={orderId} />
      ))}
    </div>
  );
}

function refundLine(r: StorefrontReturn): string {
  if (!r.refund_amount) return "Your refund has been issued to your original payment method.";
  let amount = `${r.currency_code} ${r.refund_amount}`;
  try {
    amount = new Intl.NumberFormat(moneyLocale(r.currency_code), { style: "currency", currency: r.currency_code }).format(Number(r.refund_amount));
  } catch {
    // keep the plain form
  }
  return `${amount} refunded to your original payment method. Banks usually take 5–7 working days to show it.`;
}

function Banner({ r, orderId }: { r: StorefrontReturn; orderId: string }) {
  if (r.status === "rejected") return <BannerBody r={r} orderId={orderId} />;
  return (
    <BannerBody r={r} orderId={orderId}>
      <StepList steps={returnSteps(r)} className="mt-3" />
    </BannerBody>
  );
}

function BannerBody({ r, orderId, children }: { r: StorefrontReturn; orderId: string; children?: React.ReactNode }) {
  const typeLabel = r.type === "replace" ? "Replacement" : "Return";
  switch (r.status) {
    case "requested":
      return (
        <ShellBanner tone="neutral">
          <TitleLine>
            {typeLabel} request submitted · <Mono>{r.return_number}</Mono>
          </TitleLine>
          <BodyLine>
            We&apos;ve received your {r.type === "replace" ? "replacement" : "return"} request
            and the store team will review it shortly. You&apos;ll see the next step
            here as soon as they approve it.
          </BodyLine>
          {r.reason ? <MetaLine label="Reason">{r.reason}</MetaLine> : null}
          {children}
        </ShellBanner>
      );
    case "approved":
      return (
        <ShellBanner tone="success">
          <TitleLine>
            {typeLabel} approved · <Mono>{r.return_number}</Mono>
          </TitleLine>
          {r.pickup_details ? (
            <BodyLine preserveWhitespace>{r.pickup_details}</BodyLine>
          ) : (
            <BodyLine>
              Approved — our team will reach out with pickup or shipping
              details shortly.
            </BodyLine>
          )}
          <div className="mt-1 flex flex-wrap items-center gap-3">
            <Link
              href={`/account/orders/${encodeURIComponent(orderId)}/returns/${encodeURIComponent(r.id)}/label`}
              className="inline-flex items-center rounded-md bg-[color:var(--storefront-text,var(--ink-900))] px-3 py-1.5 text-xs font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] hover:opacity-90"
            >
              Print return slip
            </Link>
          </div>
          {children}
        </ShellBanner>
      );
    case "received":
      return (
        <ShellBanner tone="success">
          <TitleLine>
            Package received · <Mono>{r.return_number}</Mono>
          </TitleLine>
          <BodyLine>
            {r.type === "replace"
              ? "Your replacement is being prepared for shipment."
              : "We’ve received your return and your refund is being processed."}
          </BodyLine>
          {children}
        </ShellBanner>
      );
    case "refunded":
      return (
        <ShellBanner tone="success">
          <TitleLine>
            Refund issued · <Mono>{r.return_number}</Mono>
          </TitleLine>
          <BodyLine>{refundLine(r)}</BodyLine>
          {children}
        </ShellBanner>
      );
    case "rejected":
      return (
        <ShellBanner tone="warn">
          <TitleLine>
            {typeLabel} request declined · <Mono>{r.return_number}</Mono>
          </TitleLine>
          {r.reject_reason ? (
            <MetaLine label="Reason">{r.reject_reason}</MetaLine>
          ) : (
            <BodyLine>
              Our team couldn&apos;t approve this request. Please reply to your
              order confirmation email if you have questions.
            </BodyLine>
          )}
          {children}
        </ShellBanner>
      );
    default:
      return null;
  }
}

function ShellBanner({
  tone,
  children,
}: {
  tone: "neutral" | "success" | "warn";
  children: React.ReactNode;
}) {
  // Each banner tone reads from the shell's semantic status tokens —
  // merchants configure these in admin theme settings, so dark/brand
  // themes no longer collide with raw emerald/amber Tailwind palette.
  const styleByTone: Record<"neutral" | "success" | "warn", React.CSSProperties> = {
    success: {
      borderColor: "var(--storefront-success-border)",
      backgroundColor: "var(--storefront-success-bg)",
    },
    warn: {
      borderColor: "var(--storefront-warning-border)",
      backgroundColor: "var(--storefront-warning-bg)",
    },
    neutral: {
      borderColor: "var(--storefront-neutral-border)",
      backgroundColor: "var(--storefront-neutral-bg)",
    },
  };
  return (
    <section
      className="rounded-md border px-4 py-3 text-sm text-[color:var(--storefront-text,var(--ink-900))]"
      style={styleByTone[tone]}
      aria-live="polite"
    >
      <div className="space-y-1">{children}</div>
    </section>
  );
}

function TitleLine({ children }: { children: React.ReactNode }) {
  return (
    <div className="text-[13px] font-semibold">
      {children}
    </div>
  );
}

function BodyLine({
  children,
  preserveWhitespace = false,
}: {
  children: React.ReactNode;
  preserveWhitespace?: boolean;
}) {
  return (
    <p
      className={`text-[13px] leading-relaxed text-[color:var(--storefront-text,var(--ink-900))]/80 ${
        preserveWhitespace ? "whitespace-pre-wrap" : ""
      }`}
    >
      {children}
    </p>
  );
}

function MetaLine({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <p className="text-[12px] text-[color:var(--storefront-text,var(--ink-900))]/65">
      <span className="font-medium opacity-80">{label}:</span> {children}
    </p>
  );
}

function Mono({ children }: { children: React.ReactNode }) {
  return (
    <span className="font-mono tracking-tight text-[12px] opacity-80">
      {children}
    </span>
  );
}
