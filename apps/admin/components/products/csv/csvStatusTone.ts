import type { StatusTone } from "@/components/ui/StatusBadge";
import type { CsvImportJobStatus } from "@/lib/api/csvImports";

export function csvStatusTone(status: CsvImportJobStatus): StatusTone {
  switch (status) {
    case "completed":
      return "success";
    case "failed":
      return "danger";
    case "cancelled":
      return "neutral";
    default:
      return "pending"; // queued / running
  }
}
