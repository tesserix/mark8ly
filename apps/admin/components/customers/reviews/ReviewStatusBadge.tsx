import type { ReviewStatus } from "@/lib/api/marketplace-api";
import { StatusBadge, type StatusTone } from "@/components/ui/StatusBadge";

interface ReviewStatusBadgeProps {
  status: ReviewStatus;
}

const CONFIG: Record<ReviewStatus, { label: string; tone: StatusTone }> = {
  pending: { label: "Pending", tone: "pending" },
  approved: { label: "Approved", tone: "success" },
  rejected: { label: "Rejected", tone: "danger" },
};

export function ReviewStatusBadge({ status }: ReviewStatusBadgeProps) {
  return <StatusBadge tone={CONFIG[status].tone}>{CONFIG[status].label}</StatusBadge>;
}
