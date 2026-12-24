// Data shape consumed by the InvoicePdf / ReceiptPdf components.
// Decoupled from the AdminOrder / Order wire types so the same generator
// works from either app (admin or storefront).

/**
 * One buyer answer, as it appears on a printed document (#968).
 *
 * `reference` is set for uploads instead of a value: a sheet of paper
 * cannot carry a photograph, but it can carry the short code that the
 * merchant matches against the downloaded file.
 */
export interface DocumentPersonalisation {
  label: string;
  value?: string;
  reference?: string;
}

export interface DocumentLine {
  description: string;
  sku?: string;
  quantity: number;
  unit_price: string;
  line_total: string;
  /**
   * What the buyer filled in (#968). Printed under the line because this
   * document travels with the goods — it is the production brief for
   * whoever packs the box, and an engraving spelled from memory is an
   * engraving spelled wrong.
   */
  personalisation?: DocumentPersonalisation[];
}

export interface DocumentAddress {
  name: string;
  line1: string;
  line2?: string;
  city: string;
  region?: string;
  postal_code?: string;
  country_code: string;
  phone?: string;
}

export interface DocumentStore {
  name: string;
  slug: string;
  // Optional store-level contact / location info pulled from branding
  // (footer_tagline / footer_copyright are good loose homes for these).
  tagline?: string;
  contact_email?: string;
  // ISO 3166-1 alpha-2 country of the seller. Drives the tax-block
  // heading: "Tax breakdown" generically, "GST breakdown" for IN.
  country_code?: string;
  // Brand surface — used to colour the accent strip and the title.
  logo_url?: string;
  color_accent?: string;
  color_text?: string;
}

// One row in the per-jurisdiction tax breakdown rendered above the
// totals strip (CGST / SGST / IGST / VAT / state+county+city splits).
export interface DocumentTaxLine {
  description: string;
  rate: string; // fraction as a decimal string, e.g. "0.09" = 9%
  amount: string; // decimal as string
  jurisdiction?: string;
}

export interface DocumentTotals {
  subtotal: string;
  shipping_total: string;
  tax_total: string;
  // tax_lines: when populated, the PDF shows each line and suppresses
  // the aggregate "Tax" row in totals (avoids double-counting on screen).
  tax_lines?: DocumentTaxLine[];
  // tax_inclusive: tax_total is inside the prices (VAT/GST countries), so
  // it prints as "Includes GST" under the total and is not added (F153).
  tax_inclusive?: boolean;
  discount_total: string;
  // gift_card_total: paid by gift card; grand_total is already net of it.
  gift_card_total?: string;
  grand_total: string;
  refunded_amount?: string;
  currency_code: string;
}

export interface InvoiceDocument {
  kind: "invoice" | "receipt";
  document_number: string;
  issue_date: string; // ISO
  payment_date?: string; // ISO — receipt only, when payment cleared
  payment_status: string;
  order_number: string;
  customer_email: string;
  customer_name?: string;
  bill_to: DocumentAddress;
  ship_to?: DocumentAddress;
  lines: DocumentLine[];
  totals: DocumentTotals;
  store: DocumentStore;
  notes?: string;
}
