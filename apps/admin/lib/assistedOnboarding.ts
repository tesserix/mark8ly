// Shared rules for assisted onboarding. The server enforces them again; these only give early feedback.

export const RETAIN_DAYS = 30;
export const ARCHIVE_DAYS = 30;
export const TEMPLATE_VERSION = "2026-12";
export const MAX_NOTE_CHARS = 2000;
export const MAX_CHANGE_NOTE_CHARS = 500;
export const MAX_DATA_BYTES = 10 * 1024 * 1024;
export const MAX_IMAGE_BYTES = 15 * 1024 * 1024;

export const CONSENT_TEXT =
  "I'm allowed to share these files, and I give the Mark8ly pre-sales and support team permission to view and download them to set up my store. I understand they are kept 30 days after setup is completed, archived 30 more days, then permanently deleted.";

export const TEMPLATE_FILES = [
  { file: "mark8ly-onboarding-template.xlsx", label: "Blank workbook", hint: "Fill this in" },
  { file: "mark8ly-onboarding-example.xlsx", label: "Filled example", hint: "A sample to copy from. Do not upload it" },
] as const;

export type AssistedStatus = "none" | "draft" | "requested" | "in_progress" | "ready_for_review" | "changes_requested" | "completed";

export interface AssistedFile {
  id: string;
  relative_path: string;
  content_type: string;
  size_bytes: number;
  uploaded_at?: string;
}

export interface AssistedRequest {
  id?: string;
  status: AssistedStatus;
  note: string;
  requested_at?: string;
  completed_at?: string;
  files_removed_at?: string;
  files_archived: boolean;
  files_deleted: boolean;
  files: AssistedFile[];
  review_requested_at?: string;
  auto_approve_at?: string;
  change_requests?: { note: string; at: string }[];
  change_rounds_used?: number;
  change_rounds_allowed?: number;
}

const IMAGE_TYPES: Record<string, string> = {
  jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", webp: "image/webp", gif: "image/gif",
};
const DATA_TYPES: Record<string, string> = {
  csv: "text/csv",
  xlsx: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
};
const IMAGE_SECTIONS = ["products", "categories", "brand", "storefront", "other"];
const SEGMENT = /^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/;

export interface PlannedFile {
  file: File;
  path: string;
  contentType: string;
}

export interface PlanResult {
  ok: PlannedFile[];
  rejected: { name: string; reason: string }[];
}

const ext = (name: string) => name.split(".").pop()?.toLowerCase() ?? "";

/** Maps chosen data files to data/<name>. */
export function planDataFiles(files: File[]): PlanResult {
  const out: PlanResult = { ok: [], rejected: [] };
  for (const file of files) {
    const type = DATA_TYPES[ext(file.name)];
    if (!type) out.rejected.push({ name: file.name, reason: "Only .csv and .xlsx files are accepted" });
    else if (!SEGMENT.test(file.name)) out.rejected.push({ name: file.name, reason: "Use letters, digits, dot, dash and underscore only" });
    else if (file.size > MAX_DATA_BYTES) out.rejected.push({ name: file.name, reason: "Larger than 10 MB" });
    else if (file.size === 0) out.rejected.push({ name: file.name, reason: "File is empty" });
    else out.ok.push({ file, path: `data/${file.name}`, contentType: type });
  }
  return out;
}

/**
 * Maps a picked folder to images/<section>/...; the picker's first path segment is the folder
 * itself (whatever it is called), so it is replaced by "images".
 */
export function planImageFiles(files: File[]): PlanResult {
  const out: PlanResult = { ok: [], rejected: [] };
  for (const file of files) {
    const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name;
    const parts = rel.split("/").slice(1);
    const name = rel;
    const type = IMAGE_TYPES[ext(file.name)];
    if (file.name.startsWith(".")) continue;
    if (!type) out.rejected.push({ name, reason: "Only jpg, png, webp and gif images are accepted" });
    else if (parts.length < 2 || !IMAGE_SECTIONS.includes(parts[0] ?? "")) out.rejected.push({ name, reason: "Place it under products/, categories/, brand/ or storefront/" });
    else if (parts.length > 5 || !parts.every((p) => SEGMENT.test(p))) out.rejected.push({ name, reason: "Folder or file name has unsupported characters" });
    else if (file.size > MAX_IMAGE_BYTES) out.rejected.push({ name, reason: "Larger than 15 MB" });
    else if (file.size === 0) out.rejected.push({ name, reason: "File is empty" });
    else out.ok.push({ file, path: `images/${parts.join("/")}`, contentType: type });
  }
  return out;
}

const UUID = "[0-9a-fA-F-]{36}";
const ALLOWED: { method: string; re: RegExp }[] = [
  { method: "GET", re: /^$/ },
  { method: "POST", re: /^uploads$/ },
  { method: "POST", re: new RegExp(`^uploads/${UUID}/complete$`) },
  { method: "DELETE", re: new RegExp(`^files/${UUID}$`) },
  { method: "POST", re: /^submit$/ },
  { method: "POST", re: /^approve$/ },
  { method: "POST", re: /^request-changes$/ },
];

/** Only these sub-paths may be proxied to marketplace-api. */
export function isAllowedProxyCall(method: string, segments: string[] | undefined): boolean {
  const path = (segments ?? []).join("/");
  return ALLOWED.some((a) => a.method === method && a.re.test(path));
}

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

/** Dashboard card: until the store has products, or during its first RETAIN_DAYS days. */
export function showDashboardAssistedCard(a: { hasProduct: boolean; createdAt?: string; now?: Date }): boolean {
  if (!a.hasProduct) return true;
  const created = a.createdAt ? Date.parse(a.createdAt) : NaN;
  if (Number.isNaN(created)) return false;
  return (a.now ?? new Date()).getTime() - created < RETAIN_DAYS * 86_400_000;
}
