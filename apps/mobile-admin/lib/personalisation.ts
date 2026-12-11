import type {
  CreatePersonalisationFieldBody,
  PersonalisationField,
  PersonalisationKind,
} from "@repo/mobile-shared/api/personalisation";

/** Same choices and wording as the web editor (apps/admin .../kinds.ts). */
export const KIND_CHOICES: ReadonlyArray<{ value: PersonalisationKind; label: string; blurb: string }> = [
  { value: "image", label: "Image upload", blurb: "The buyer uploads a photo or artwork." },
  { value: "text", label: "Short text", blurb: "One line. A name to engrave, initials, a date." },
  { value: "textarea", label: "Long text", blurb: "Several lines. A gift message, an inscription." },
  { value: "select", label: "Choice", blurb: "The buyer picks one of your options. Each can add to the price." },
  { value: "checkbox", label: "Add-on", blurb: "A yes/no extra, like gift wrap. Can add to the price." },
];

export function kindLabel(kind: PersonalisationKind): string {
  return KIND_CHOICES.find((k) => k.value === kind)?.label ?? kind;
}

/** Machine key from a label, matching the API's ^[a-z0-9]+(?:_[a-z0-9]+)*$ check. */
export function keyFromLabel(label: string): string {
  return (
    label
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "_")
      .replace(/^_+|_+$/g, "")
      .slice(0, 60)
      .replace(/_+$/, "") || "field"
  );
}

/** One line on what the field asks of a buyer. Mirrors the web editor. */
export function fieldSummary(field: PersonalisationField, currencyCode: string): string {
  switch (field.kind) {
    case "image": {
      const parts = [field.max_images && field.max_images > 1 ? `up to ${field.max_images} images` : "one image"];
      if (field.mockup_storage_key) parts.push("previewed on your mockup");
      return parts.join(" · ");
    }
    case "text":
    case "textarea":
      return `up to ${field.max_length ?? 0} characters`;
    case "select": {
      const options = field.options ?? [];
      if (options.length === 0) return "no choices yet";
      const paid = options.filter((o) => Number.parseFloat(o.price_delta) > 0).length;
      return paid === 0 ? `${options.length} choices, all free` : `${options.length} choices, ${paid} priced`;
    }
    case "checkbox": {
      const delta = Number.parseFloat(field.price_delta ?? "0");
      return delta > 0 ? `adds ${currencyCode} ${field.price_delta}` : "free add-on";
    }
    default:
      return "";
  }
}

/** A decimal string the API accepts ("0", "2.5", "10.00"), or null. */
export function normalisePrice(input: string): string | null {
  const v = input.trim();
  if (v === "") return "0";
  return /^\d{1,7}(\.\d{1,2})?$/.test(v) ? v : null;
}

export interface FieldDraft {
  kind: PersonalisationKind;
  label: string;
  required: boolean;
  maxLength: string;
  maxImages: string;
  price: string;
  options: { label: string; price: string }[];
}

export function emptyDraft(kind: PersonalisationKind = "text"): FieldDraft {
  return { kind, label: "", required: true, maxLength: "", maxImages: "1", price: "", options: [{ label: "", price: "" }] };
}

/**
 * The create body for a draft, or the first problem to show. Only the
 * columns the kind uses are sent; the API fills its own defaults (100
 * characters, one image) for anything left blank.
 */
export function buildCreateBody(d: FieldDraft): { body: CreatePersonalisationFieldBody } | { error: string } {
  const label = d.label.trim();
  if (!label) return { error: "Give the field a label." };
  const body: CreatePersonalisationFieldBody = { key: keyFromLabel(label), label, kind: d.kind, required: d.required };
  const int = (s: string, min: number, max: number) => {
    if (s.trim() === "") return undefined;
    const n = Number(s);
    return Number.isInteger(n) && n >= min && n <= max ? n : null;
  };
  if (d.kind === "text" || d.kind === "textarea") {
    const n = int(d.maxLength, 1, 2000);
    if (n === null) return { error: "Character limit must be a whole number from 1 to 2000." };
    if (n !== undefined) body.max_length = n;
  }
  if (d.kind === "image") {
    const n = int(d.maxImages, 1, 10);
    if (n === null) return { error: "Images must be a whole number from 1 to 10." };
    if (n !== undefined) body.max_images = n;
  }
  if (d.kind === "checkbox") {
    const p = normalisePrice(d.price);
    if (p === null) return { error: "Price must be an amount like 2.50." };
    body.price_delta = p;
    body.required = false;
  }
  if (d.kind === "select") {
    const opts = d.options.filter((o) => o.label.trim() !== "");
    if (opts.length < 2) return { error: "Add at least two choices." };
    const seen = new Set<string>();
    body.options = [];
    for (const [i, o] of opts.entries()) {
      const p = normalisePrice(o.price);
      if (p === null) return { error: `Price for "${o.label.trim()}" must be an amount like 2.50.` };
      const value = keyFromLabel(o.label);
      if (seen.has(value)) return { error: "Two choices have the same name." };
      seen.add(value);
      body.options.push({ value, label: o.label.trim(), price_delta: p, position: i });
    }
  }
  return { body };
}
