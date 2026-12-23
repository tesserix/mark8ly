/** A raw status code as a label: "in_progress" → "In progress", "" → "Unknown". */
export function statusLabel(status: string | null | undefined): string {
  const s = (status ?? "").trim().replace(/[_-]+/g, " ").toLowerCase();
  return s ? s.charAt(0).toUpperCase() + s.slice(1) : "Unknown";
}
