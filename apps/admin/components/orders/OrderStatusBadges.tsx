// components/orders/OrderStatusBadges.tsx
//
// Three small at-a-glance status indicators for the orders surface, built on
// the shared StatusBadge. Variant -> tone: in-progress=pending, good=success,
// between=info, closed=neutral, warn=danger.

import type {
  FulfillmentStatus,
  OrderStatus,
  PaymentStatus,
} from "@/lib/api/marketplace-api";
import { StatusBadge, type StatusTone } from "@/components/ui/StatusBadge";

type Variant = "in-progress" | "good" | "between" | "closed" | "warn";

const VARIANT_TONE: Record<Variant, StatusTone> = {
  "in-progress": "pending",
  good: "success",
  between: "info",
  closed: "neutral",
  warn: "danger",
};

function Badge({ variant, label, className }: { variant: Variant; label: string; className?: string }) {
  return (
    <StatusBadge tone={VARIANT_TONE[variant]} className={className}>
      {label}
    </StatusBadge>
  );
}

// ─────────────────────────────────────────────────────────────────────────
// OrderStatusBadge — orders.status (operational lifecycle)
// ─────────────────────────────────────────────────────────────────────────

const ORDER_STATUS_MAP: Record<
  OrderStatus,
  { variant: Variant; label: string }
> = {
  pending: { variant: "in-progress", label: "Pending" },
  confirmed: { variant: "good", label: "Confirmed" },
  fulfilled: { variant: "good", label: "Fulfilled" },
  cancelled: { variant: "closed", label: "Cancelled" },
};

interface OrderStatusBadgeProps {
  status: OrderStatus;
  className?: string;
}

export function OrderStatusBadge({ status, className }: OrderStatusBadgeProps) {
  const { variant, label } = ORDER_STATUS_MAP[status];
  return <Badge variant={variant} label={label} className={className} />;
}

// ─────────────────────────────────────────────────────────────────────────
// PaymentStatusBadge — orders.payment_status (money state)
// ─────────────────────────────────────────────────────────────────────────

const PAYMENT_STATUS_MAP: Record<
  PaymentStatus,
  { variant: Variant; label: string }
> = {
  pending: { variant: "in-progress", label: "Pending" },
  authorized: { variant: "in-progress", label: "Authorized" },
  paid: { variant: "good", label: "Paid" },
  failed: { variant: "warn", label: "Failed" },
  refunded: { variant: "closed", label: "Refunded" },
  partially_refunded: { variant: "between", label: "Partially refunded" },
};

interface PaymentStatusBadgeProps {
  status: PaymentStatus;
  className?: string;
}

export function PaymentStatusBadge({
  status,
  className,
}: PaymentStatusBadgeProps) {
  const { variant, label } = PAYMENT_STATUS_MAP[status];
  return <Badge variant={variant} label={label} className={className} />;
}

// ─────────────────────────────────────────────────────────────────────────
// FulfillmentStatusBadge — orders.fulfillment_status (shipping state)
// ─────────────────────────────────────────────────────────────────────────

const FULFILLMENT_STATUS_MAP: Record<
  FulfillmentStatus,
  { variant: Variant; label: string }
> = {
  unfulfilled: { variant: "in-progress", label: "Unfulfilled" },
  partial: { variant: "between", label: "Partial" },
  fulfilled: { variant: "good", label: "Fulfilled" },
};

interface FulfillmentStatusBadgeProps {
  status: FulfillmentStatus;
  className?: string;
}

export function FulfillmentStatusBadge({
  status,
  className,
}: FulfillmentStatusBadgeProps) {
  const { variant, label } = FULFILLMENT_STATUS_MAP[status];
  return <Badge variant={variant} label={label} className={className} />;
}
