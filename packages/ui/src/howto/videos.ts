export type HowToPlacement =
  | "checklist" | "empty-products" | "empty-orders" | "payments" | "shipping"
  | "branding" | "policies" | "product-page" | "dashboard-share"

export interface HowToVideo {
  id: string
  order: number
  title: string
  summary: string
  seconds: number
  recorded: boolean
  /** ISO date the files were last uploaded; set when recorded. */
  uploaded?: string
  checklistKeys: string[]
  placements: HowToPlacement[]
  /** Admin path the video shows. */
  screen: string
}

export const HOW_TO_VIDEOS: readonly HowToVideo[] = [
  { id: "add-product", order: 1, title: "Add your first product", summary: "Add a photo, a name and a price, then save.", seconds: 60, recorded: false, checklistKeys: ["has_product"], placements: ["checklist", "empty-products"], screen: "/products/new" },
  { id: "copy-product", order: 2, title: "Make another product from one you have", summary: "Copy a product and change only what differs.", seconds: 45, recorded: false, checklistKeys: [], placements: ["product-page"], screen: "/products" },
  { id: "logo-and-theme", order: 3, title: "Add your logo and choose a theme", summary: "Upload your logo and pick how your shop looks.", seconds: 32, recorded: true, uploaded: "2026-12-14", checklistKeys: ["has_brand_assets", "has_storefront_theme"], placements: ["checklist", "branding"], screen: "/settings/themes" },
  { id: "policies", order: 4, title: "Write your return policy and other pages", summary: "Fill in your return policy and shop pages.", seconds: 33, recorded: true, uploaded: "2026-12-14", checklistKeys: ["has_return_policy"], placements: ["checklist", "policies"], screen: "/settings/themes?tab=policies" },
  { id: "payments", order: 5, title: "Connect payments", summary: "Connect a payment provider so customers can pay you.", seconds: 60, recorded: false, checklistKeys: ["has_payment_provider"], placements: ["checklist", "payments"], screen: "/settings/payments" },
  { id: "shipping", order: 6, title: "Set up shipping", summary: "Choose a carrier and set your shipping rates.", seconds: 31, recorded: true, uploaded: "2026-12-14", checklistKeys: ["has_shipping_carrier"], placements: ["checklist", "shipping"], screen: "/settings/shipping" },
  { id: "share-link", order: 7, title: "Share your shop link", summary: "Copy your shop link and send it to customers.", seconds: 31, recorded: true, uploaded: "2026-12-14", checklistKeys: [], placements: ["dashboard-share"], screen: "/settings/stores" },
  { id: "first-order", order: 8, title: "Your first order: pack, ship, mark fulfilled", summary: "Open an order, pack it, ship it and mark it fulfilled.", seconds: 31, recorded: true, uploaded: "2026-12-14", checklistKeys: ["has_first_order"], placements: ["checklist", "empty-orders"], screen: "/orders" },
]

export function recordedVideos(): HowToVideo[] {
  return HOW_TO_VIDEOS.filter((v) => v.recorded).sort((a, b) => a.order - b.order)
}

export function videoFor(placement: HowToPlacement): HowToVideo | undefined {
  return recordedVideos().find((v) => v.placements.includes(placement))
}

export function videoForChecklistKey(key: string): HowToVideo | undefined {
  return recordedVideos().find((v) => v.checklistKeys.includes(key))
}

export function videoUrl(base: string, id: string, kind: "mp4" | "jpg" | "vtt"): string {
  const ext = kind === "vtt" ? "en.vtt" : kind
  return `${base.replace(/\/+$/, "")}/video/howto/${id}.${ext}`
}

export function minutesOnly(seconds: number): string {
  return `${Math.max(1, Math.ceil(seconds / 60))} min`
}

export function minutesLabel(seconds: number): string {
  return `Watch how · ${minutesOnly(seconds)}`
}
