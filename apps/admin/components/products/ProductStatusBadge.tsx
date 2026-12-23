import { StatusBadge, type StatusTone } from "@/components/ui/StatusBadge";

type ProductStatus = "active" | "draft" | "archived";

const CONFIG: Record<ProductStatus, { label: string; tone: StatusTone }> = {
  active: { label: "Active", tone: "success" },
  draft: { label: "Draft", tone: "neutral" },
  archived: { label: "Archived", tone: "neutral" },
};

export function ProductStatusBadge({ status }: { status: ProductStatus }) {
  const { label, tone } = CONFIG[status];
  return <StatusBadge tone={tone}>{label}</StatusBadge>;
}
