import type { StatusTone } from "@/components/ui/StatusBadge";
import type { TicketStatus } from "@/lib/api/marketplace-api";

export const TICKET_STATUS_TONE: Record<TicketStatus, StatusTone> = {
  open: "pending",
  in_progress: "warning",
  resolved: "success",
  closed: "neutral",
};
