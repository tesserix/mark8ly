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

export type AssistedStatus =
  | "none" | "draft" | "requested" | "in_progress" | "ready_for_review" | "changes_requested" | "completed"
  // AI setup
  | "reading" | "ready_to_check" | "creating" | "failed" | "abandoned";

export const AI_CONSENT_TEXT =
  "I'm allowed to share these files, and Mark8ly may read them with AI (Google Gemini through Mark8ly's AI gateway, processed in India) to set up my store. Only product and business text is sent; photos, payment, shipping and customer details are not. The AI gateway does not keep the content. Nothing is added to my store until I check it and press Create.";

export interface PlanIssue { sheet: string; row?: number; message: string; ref?: string }
export interface PlanVariant { sku: string; price: string; compare_at?: string; cost?: string; barcode?: string; weight_grams?: number; option1_name?: string; option1_value?: string; option2_name?: string; option2_value?: string }
export interface PlanProduct { code: string; title: string; description?: string; category?: string; status?: string; tags?: string[]; variants: PlanVariant[] }
export interface PlanCategory { code: string; name: string; parent?: string; description?: string; image?: string }
export interface PlanWarehouse { name: string; line1: string; line2?: string; city: string; region?: string; postcode?: string; country: string; contact?: string; phone?: string }
export interface PlanStock { sku: string; warehouse: string; qty: number }
export interface PlanDiscount { code: string; type: string; applies: string; target?: string; value: string; min_purchase?: string; starts?: string; ends?: string; limit?: number }
export interface SetupPlan {
  categories: PlanCategory[] | null;
  products: PlanProduct[] | null;
  warehouses: PlanWarehouse[] | null;
  stock: PlanStock[] | null;
  discounts: PlanDiscount[] | null;
  policy?: string;
  storefront?: unknown[];
  issues?: PlanIssue[];
  warnings?: PlanIssue[];
}
export interface SetupStep { step: string; created: number; already_there: number; skipped?: string[]; failed?: string[] }
export interface AIState {
  about: { site_url?: string; returns_rule?: string; description?: string; note?: string };
  plan?: SetupPlan;
  sources?: Record<string, { file: string; sheet: string; row: number }>;
  notes?: string[];
  not_imported?: { what: string; reason: string; file?: string }[];
  photos?: Record<string, string[]>;
  report?: { Steps: SetupStep[] | null; Failed: number };
  error?: string;
  progress?: string;
  pages?: PagesState;
}

export type PageStatus = "draft" | "approved" | "skipped";

/** What the dashboard and Products list show about a store's setup. */
export interface AssistedSummary {
  status: AssistedStatus;
  aiEnabled?: boolean;
  /** The latest run was an AI run (not a request to our team). */
  ai?: boolean;
  runsLeft?: number;
}

export interface PageDraft {
  slug: string;
  title: string;
  body: string;
  status: PageStatus;
  /** The store already has this page (or a return policy); kept unless replace. */
  exists?: boolean;
  replace?: boolean;
  source: "ai" | "store";
}

export interface PagesState {
  pages: PageDraft[] | null;
  store_seo: { title: string; description: string };
  product_seo?: Record<string, { title: string; description: string }>;
  error?: string;
}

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
  kind?: "ai" | "staff";
  ai_enabled?: boolean;
  /** AI runs the store has left; a run counts once its files are read (it reaches Check). */
  ai_runs_left?: number;
  /** When the seller agreed to AI reading on a finished run; a later run reuses it. */
  ai_consented_at?: string;
  ai?: AIState;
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
// Policy documents for the pages step (the server reads their text; they are never put on the site).
const DOC_TYPES: Record<string, string> = {
  md: "text/markdown", txt: "text/plain", pdf: "application/pdf",
  docx: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
};
const IMAGE_SECTIONS = ["products", "categories", "brand", "storefront", "other"];
const SEGMENT = /^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/;
// AI setup takes the seller's own file and folder names (the server allows the same).
const LOOSE_SEGMENT = /^[A-Za-z0-9][A-Za-z0-9 ._()+,&'-]{0,99}$/;
const looseOk = (s: string) => LOOSE_SEGMENT.test(s) && s === s.trim() && !s.includes("..");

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
export function planDataFiles(files: File[], opts: { loose?: boolean } = {}): PlanResult {
  const out: PlanResult = { ok: [], rejected: [] };
  for (const file of files) {
    const type = DATA_TYPES[ext(file.name)];
    if (!type) out.rejected.push({ name: file.name, reason: "Only .csv and .xlsx files are accepted" });
    else if (opts.loose ? !looseOk(file.name) : !SEGMENT.test(file.name)) out.rejected.push({ name: file.name, reason: opts.loose ? "Rename it using letters, digits, spaces and . _ ( ) - only" : "Use letters, digits, dot, dash and underscore only" });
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

/**
 * AI setup: any photo folder layout (matched to products by folder and file name).
 * The picked folder itself becomes "images".
 */
export function planPhotoFolder(files: File[]): PlanResult {
  const out: PlanResult = { ok: [], rejected: [] };
  for (const file of files) {
    const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name;
    const parts = rel.split("/").slice(1);
    if (parts.length === 0) parts.push(file.name);
    if (parts.some((p) => p.startsWith("."))) continue;
    const type = IMAGE_TYPES[ext(file.name)];
    if (!type) out.rejected.push({ name: rel, reason: "Only jpg, png, webp and gif images are accepted" });
    else if (parts.length > 5 || !parts.every(looseOk)) out.rejected.push({ name: rel, reason: "Rename it using letters, digits, spaces and . _ ( ) - only" });
    else if (file.size > MAX_IMAGE_BYTES) out.rejected.push({ name: rel, reason: "Larger than 15 MB" });
    else if (file.size === 0) out.rejected.push({ name: rel, reason: "File is empty" });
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
  { method: "POST", re: /^ai\/(start|create|ask-person|start-over)$/ },
  { method: "PUT", re: /^ai\/(plan|pages)$/ },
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

/** AI setup: one picker for everything. Spreadsheets go to data/, everything else is treated as a photo. */
export function planAIFiles(files: File[]): PlanResult {
  const isData = (f: File) => ext(f.name) in DATA_TYPES;
  const isDoc = (f: File) => ext(f.name) in DOC_TYPES;
  const data = planDataFiles(files.filter(isData), { loose: true });
  const photos = planPhotoFolder(files.filter((f) => !isData(f) && !isDoc(f)));
  const docs: PlanResult = { ok: [], rejected: [] };
  for (const file of files.filter(isDoc)) {
    if (!looseOk(file.name)) docs.rejected.push({ name: file.name, reason: "Rename it using letters, digits, spaces and . _ ( ) - only" });
    else if (file.size > MAX_DATA_BYTES) docs.rejected.push({ name: file.name, reason: "Larger than 10 MB" });
    else if (file.size === 0) docs.rejected.push({ name: file.name, reason: "File is empty" });
    else docs.ok.push({ file, path: `docs/${file.name}`, contentType: DOC_TYPES[ext(file.name)]! });
  }
  return { ok: [...data.ok, ...docs.ok, ...photos.ok], rejected: [...data.rejected, ...docs.rejected, ...photos.rejected] };
}

/** How a page blank is filled: a unit after it, the store currency before it, and a common value to offer. */
export interface BlankField { unit?: string; prefix?: string; suggest?: string; money: boolean }

export function currencySymbol(currency: string): string {
  try {
    return new Intl.NumberFormat("en-US", { style: "currency", currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? currency;
  } catch {
    return currency;
  }
}

// shortcut: reads the blank's own words (the drafter names them, e.g. [shipping fee]); a new kind of blank stays a plain box.
export function blankField(blank: string, currency: string): BlankField {
  const t = blank.slice(1, -1).toLowerCase();
  if (/\b(fee|cost|price|charge)\b/.test(t)) return { prefix: currencySymbol(currency), money: true };
  if (/return/.test(t) && /day/.test(t)) return { unit: "days", suggest: "30", money: false };
  if (/(deliver|dispatch|ship|arriv)/.test(t) && /(time|days)/.test(t)) return { unit: "business days", suggest: "3-5", money: false };
  if (/condition/.test(t) && /return/.test(t)) return { suggest: "unused, in the original packaging, with tags attached", money: false };
  return { money: false };
}

/** The text a filled blank becomes on the page: "3-5 business days", "A$10.00", or what the seller typed. */
export function blankValue(value: string, f: BlankField): string {
  const v = value.trim();
  if (!v) return "";
  if (f.money) {
    if (/^free$/i.test(v)) return "free";
    const n = Number(v.replace(/[^0-9.]/g, ""));
    return /\d/.test(v) && Number.isFinite(n) ? `${f.prefix ?? ""}${n.toFixed(2)}` : v;
  }
  return f.unit && !/(day|hour|week)/i.test(v) ? `${v} ${f.unit}` : v;
}

const slug = (s: string) =>
  s.toLowerCase().replace(/\.[a-z0-9]+$/, "").replace(/\s*\(\d+\)$/, "").replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");

/** The product a photo belongs to, by its folder or file name ("linen-apron-2.jpg", "Linen Apron/front.png"). */
export function matchPhoto(path: string, products: { id: string; title: string; handle?: string }[]): string | undefined {
  const parts = path.split("/").filter(Boolean);
  const names = [parts.at(-2), parts.at(-1)].filter((x): x is string => !!x).map(slug);
  for (const n of names) {
    for (const cand of [n, n.replace(/-\d+$/, "")]) {
      const hit = products.find((p) => (p.handle && slug(p.handle) === cand) || slug(p.title) === cand);
      if (hit) return hit.id;
    }
  }
  return undefined;
}

// Same rule as the server's (aisetup.placeholder): bracketed text with letters, not a markdown link or checkbox.
const BLANK = /\[[^\]\n]*[A-Za-z]{2}[^\]\n]*\](?!\()/g;

/** The [placeholders] an AI page draft asks the seller to fill in, each once. */
export function blanks(body: string): string[] {
  return [...new Set(body.match(BLANK) ?? [])];
}

/** Replaces every copy of each filled placeholder; blank answers leave it in place. */
export function fillBlanks(body: string, values: Record<string, string>): string {
  return body.replace(BLANK, (m) => values[m]?.trim() || m);
}

/**
 * What the setup page shows for a fetched request. A closed AI run is history, shown as a fresh
 * upload: an abandoned one, or the finished run the seller left with "Add more from files" (leftId).
 * A later run is shown as it is, so its Done screen appears.
 */
export function shownRequest(r: AssistedRequest, leftId: string | undefined): AssistedRequest {
  const closed = r.status === "abandoned" || (!!leftId && r.id === leftId && r.status === "completed" && r.kind === "ai");
  return closed ? { ...r, status: "none", files: [], ai: undefined, kind: undefined } : r;
}
