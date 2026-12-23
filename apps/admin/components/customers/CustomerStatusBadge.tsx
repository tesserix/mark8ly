import type { CustomerStatus } from "@/lib/api/marketplace-api";
import { StatusBadge, type StatusTone } from "@/components/ui/StatusBadge";

interface CustomerStatusBadgeProps {
  status: CustomerStatus;
  className?: string;
}

const statusConfig: Record<CustomerStatus, { label: string; tone: StatusTone }> = {
  active: { label: "Active", tone: "success" },
  blocked: { label: "Blocked", tone: "danger" },
};

export function CustomerStatusBadge({ status, className }: CustomerStatusBadgeProps) {
  const config = statusConfig[status] ?? statusConfig.active;
  return (
    <StatusBadge tone={config.tone} className={className}>
      {config.label}
    </StatusBadge>
  );
}
