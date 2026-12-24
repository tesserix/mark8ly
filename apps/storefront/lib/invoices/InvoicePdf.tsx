// InvoicePdf / ReceiptPdf — react-pdf templates.
//
// Single layout, two title variants, switched on `doc.kind`:
//   • invoice → "INVOICE" + "Amount due"
//   • receipt → "RECEIPT" + "Paid in full"
//
// Designed to look like a proper business document: serif title, sans-
// serif body, hairline rules, tabular figures, generous whitespace. No
// decorative blocks. The brand accent colour appears only as a thin top
// rule and on the totals divider; everything else is greyscale so it
// prints cleanly on B&W and in colour.

import { Document, Page, View, Text, Image, StyleSheet } from "@react-pdf/renderer";

import { taxRowLabel } from "@/lib/tax-label";

import type {
  DocumentAddress,
  DocumentLine,
  DocumentTotals,
  InvoiceDocument,
} from "./types";

// We use react-pdf's built-in fonts (Helvetica for body, Times-Roman for
// the document title) so no external network fetch is required at render
// time. This makes the PDF endpoint resilient — egress restrictions or a
// fonts.gstatic.com outage cannot break invoice generation.
const SANS = "Helvetica";
const SANS_BOLD = "Helvetica-Bold";
const SERIF = "Times-Roman";
const SERIF_BOLD = "Times-Bold";

// Default invoice palette. PAPER, SUBTLE_FILL, HAIRLINE stay print-safe
// (white paper, light gray hairlines) even when the merchant's live
// storefront runs in dark mode — a dark invoice would waste ink and
// look awful printed. Only the INK tone honours the merchant's
// color_text when provided, so a warm or cool tenant can match their
// print tone without losing legibility.
const DEFAULT_INK = "#0E0E0C";
const DEFAULT_PAPER = "#FFFFFF";
const DEFAULT_SUBDUED = "#5A5A55";
const DEFAULT_HAIRLINE = "#D9D7CF";
const DEFAULT_SUBTLE_FILL = "#F7F6F2";

interface InvoiceTheme {
  ink: string;
  paper: string;
  subdued: string;
  hairline: string;
  subtleFill: string;
  accent: string;
}

const HEX_RE = /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i;
function coerceHex(value: string | undefined, fallback: string): string {
  return value && HEX_RE.test(value) ? value : fallback;
}

function resolveInvoiceTheme(store: InvoiceDocument["store"]): InvoiceTheme {
  return {
    ink: coerceHex(store.color_text, DEFAULT_INK),
    paper: DEFAULT_PAPER,
    subdued: DEFAULT_SUBDUED,
    hairline: DEFAULT_HAIRLINE,
    subtleFill: DEFAULT_SUBTLE_FILL,
    accent: coerceHex(store.color_accent, DEFAULT_INK),
  };
}

// ─────────────────────────────────────────────────────────────────────────
// Styles — factory rather than module-level so the merchant's ink tone
// flows through every text node. react-pdf's StyleSheet.create is just
// identity-with-typing, so re-creating per-render is cheap.
// ─────────────────────────────────────────────────────────────────────────

function createStyles(theme: InvoiceTheme) {
  const { ink: INK, paper: PAPER, subdued: SUBDUED, hairline: HAIRLINE, subtleFill: SUBTLE_FILL } = theme;
  return StyleSheet.create({
  page: {
    paddingTop: 48,
    paddingBottom: 56,
    paddingHorizontal: 48,
    fontFamily: SANS,
    fontSize: 9.5,
    color: INK,
    backgroundColor: PAPER,
    lineHeight: 1.5,
  },

  accentRule: { height: 3, marginBottom: 24 },

  header: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "flex-start",
    marginBottom: 28,
  },
  logo: { maxWidth: 130, maxHeight: 52, objectFit: "contain" },
  logoFallback: { fontFamily: SERIF_BOLD, fontSize: 22, color: INK, letterSpacing: 0.2 },
  storeMeta: { textAlign: "right", flexDirection: "column", gap: 2 },
  storeName: { fontFamily: SERIF_BOLD, fontSize: 11, color: INK },
  storeMetaLine: { fontSize: 8.5, color: SUBDUED },

  titleBlock: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "flex-end",
    marginBottom: 28,
    paddingBottom: 18,
    borderBottomWidth: 0.5,
    borderBottomColor: HAIRLINE,
    borderBottomStyle: "solid",
  },
  titleHeading: { fontFamily: SERIF_BOLD, fontSize: 28, letterSpacing: 4, color: INK },
  titleMeta: { flexDirection: "column", alignItems: "flex-end", gap: 4 },
  metaLabel: {
    fontFamily: SANS_BOLD,
    fontSize: 7.5,
    letterSpacing: 1.2,
    textTransform: "uppercase",
    color: SUBDUED,
  },
  metaValue: { fontSize: 11, color: INK },
  metaRow: { flexDirection: "row", alignItems: "baseline", justifyContent: "flex-end", gap: 8 },

  partiesRow: { flexDirection: "row", gap: 32, marginBottom: 28 },
  partyBlock: { flex: 1, flexDirection: "column", gap: 4 },
  partyLabel: {
    fontFamily: SANS_BOLD,
    fontSize: 7.5,
    letterSpacing: 1.2,
    textTransform: "uppercase",
    color: SUBDUED,
    marginBottom: 6,
  },
  partyName: { fontFamily: SANS_BOLD, fontSize: 10.5, color: INK },
  partyLine: { fontSize: 9.5, color: INK, lineHeight: 1.4 },
  partyEmail: { fontSize: 9, color: SUBDUED, marginTop: 2 },

  table: { flexDirection: "column", marginBottom: 22 },
  tableHeader: {
    flexDirection: "row",
    paddingVertical: 8,
    borderBottomWidth: 1,
    borderBottomColor: INK,
    borderBottomStyle: "solid",
  },
  tableRow: {
    flexDirection: "row",
    paddingVertical: 10,
    borderBottomWidth: 0.5,
    borderBottomColor: HAIRLINE,
    borderBottomStyle: "solid",
  },
  th: {
    fontFamily: SANS_BOLD,
    fontSize: 7.5,
    letterSpacing: 1.1,
    textTransform: "uppercase",
    color: SUBDUED,
  },
  td: { fontSize: 9.5, color: INK },
  tdMuted: { fontSize: 8.5, color: SUBDUED, marginTop: 1 },
  colDescription: { flex: 5, paddingRight: 10 },
  colQty: { flex: 1, textAlign: "right", paddingRight: 8 },
  colPrice: { flex: 1.6, textAlign: "right", paddingRight: 8 },
  colTotal: { flex: 1.6, textAlign: "right" },

  totalsRow: { flexDirection: "row", justifyContent: "flex-end", marginBottom: 28 },
  totalsBox: { width: 240, flexDirection: "column", gap: 6 },
  totalsLine: { flexDirection: "row", justifyContent: "space-between" },
  totalsLabel: { fontSize: 9.5, color: SUBDUED },
  totalsValue: { fontSize: 9.5, color: INK },
  grandRule: { marginVertical: 6, height: 1 },
  grandLine: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
  },
  grandLabel: { fontFamily: SANS_BOLD, fontSize: 11, color: INK },
  grandValue: { fontFamily: SERIF_BOLD, fontSize: 16, color: INK },

  statusBanner: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    paddingVertical: 10,
    borderTopWidth: 0.5,
    borderTopColor: HAIRLINE,
    borderTopStyle: "solid",
    borderBottomWidth: 0.5,
    borderBottomColor: HAIRLINE,
    borderBottomStyle: "solid",
    marginBottom: 24,
  },
  statusLabel: {
    fontFamily: SERIF_BOLD,
    fontSize: 12,
    letterSpacing: 1.4,
    textTransform: "uppercase",
  },
  statusMeta: { fontSize: 8.5, color: SUBDUED },

  notes: {
    backgroundColor: SUBTLE_FILL,
    padding: 12,
    fontSize: 8.5,
    color: SUBDUED,
    marginBottom: 24,
    lineHeight: 1.55,
  },

  // Tax breakdown block — sits between the items table and totals,
  // detailed per-jurisdiction rendering for GST/VAT/sales tax.
  taxBlock: { marginBottom: 18 },
  taxHeading: {
    fontFamily: SANS_BOLD,
    fontSize: 8,
    letterSpacing: 1.4,
    textTransform: "uppercase",
    marginBottom: 6,
  },
  taxTable: {
    flexDirection: "column",
    borderWidth: 0.5,
    borderColor: HAIRLINE,
    borderStyle: "solid",
  },
  taxHeaderRow: {
    flexDirection: "row",
    paddingVertical: 6,
    paddingHorizontal: 10,
    backgroundColor: SUBTLE_FILL,
    borderBottomWidth: 0.5,
    borderBottomColor: HAIRLINE,
    borderBottomStyle: "solid",
  },
  taxRow: {
    flexDirection: "row",
    paddingVertical: 6,
    paddingHorizontal: 10,
    borderBottomWidth: 0.5,
    borderBottomColor: HAIRLINE,
    borderBottomStyle: "solid",
  },
  taxTh: {
    fontFamily: SANS_BOLD,
    fontSize: 7,
    letterSpacing: 1,
    textTransform: "uppercase",
    color: SUBDUED,
  },
  taxTd: { fontSize: 9, color: INK },
  taxTdMuted: { fontSize: 7.5, color: SUBDUED, marginTop: 1 },
  taxColDesc: { flex: 4 },
  taxColRate: { flex: 1, textAlign: "right", paddingRight: 8 },
  taxColAmount: { flex: 1.6, textAlign: "right" },

  // Receipt-only: filled status banner so the document reads visually
  // distinct from the invoice at a glance.
  statusBannerFilled: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    paddingVertical: 14,
    paddingHorizontal: 18,
    marginBottom: 24,
  },
  statusLabelFilled: {
    fontFamily: SERIF_BOLD,
    fontSize: 13,
    letterSpacing: 1.6,
    textTransform: "uppercase",
    color: PAPER,
  },
  statusMetaFilled: { fontSize: 9, color: PAPER, opacity: 0.85 },

  footer: {
    position: "absolute",
    bottom: 32,
    left: 48,
    right: 48,
    paddingTop: 10,
    borderTopWidth: 0.5,
    borderTopColor: HAIRLINE,
    borderTopStyle: "solid",
    flexDirection: "row",
    justifyContent: "space-between",
    fontSize: 7.5,
    color: SUBDUED,
  },
  pageNum: { fontSize: 7.5, color: SUBDUED },
  });
}

type InvoiceStyles = ReturnType<typeof createStyles>;

// ─────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────

export function formatCurrency(amount: string | number, currency: string): string {
  const n = typeof amount === "string" ? Number.parseFloat(amount) : amount;
  if (Number.isNaN(n)) return `${currency} ${amount}`;
  try {
    const fmt = (currencyDisplay: "symbol" | "code") =>
      new Intl.NumberFormat("en-US", {
        style: "currency",
        currency,
        currencyDisplay,
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
      }).format(n);
    const withSymbol = fmt("symbol");
    // The built-in PDF fonts only draw Latin-1 and €; others (₹, ₩, ₺…)
    // came out as stray glyphs, so those currencies print their code.
    return /[^\u0000-\u00ff€]/.test(withSymbol) ? fmt("code").replace(/\u00a0/g, " ") : withSymbol;
  } catch {
    return `${currency} ${n.toFixed(2)}`;
  }
}

function formatDate(iso: string): string {
  try {
    return new Date(iso).toLocaleDateString("en-GB", {
      day: "2-digit",
      month: "short",
      year: "numeric",
    });
  } catch {
    return iso;
  }
}

function isPaid(status: string): boolean {
  return status === "paid" || status === "captured" || status === "partially_refunded";
}

function ItemRow({
  line,
  currency,
  styles,
}: {
  line: DocumentLine;
  currency: string;
  styles: InvoiceStyles;
}) {
  return (
    <View style={styles.tableRow} wrap={false}>
      <View style={styles.colDescription}>
        <Text style={styles.td}>{line.description}</Text>
        {line.sku && <Text style={styles.tdMuted}>{line.sku}</Text>}
      </View>
      <Text style={[styles.td, styles.colQty]}>{line.quantity}</Text>
      <Text style={[styles.td, styles.colPrice]}>{formatCurrency(line.unit_price, currency)}</Text>
      <Text style={[styles.td, styles.colTotal]}>{formatCurrency(line.line_total, currency)}</Text>
    </View>
  );
}

function PartyBlock({
  label,
  address,
  email,
  styles,
}: {
  label: string;
  address: DocumentAddress;
  email?: string;
  styles: InvoiceStyles;
}) {
  return (
    <View style={styles.partyBlock}>
      <Text style={styles.partyLabel}>{label}</Text>
      <Text style={styles.partyName}>{address.name}</Text>
      <Text style={styles.partyLine}>{address.line1}</Text>
      {address.line2 ? <Text style={styles.partyLine}>{address.line2}</Text> : null}
      <Text style={styles.partyLine}>
        {address.city}
        {address.region ? `, ${address.region}` : ""}
        {address.postal_code ? ` ${address.postal_code}` : ""}
      </Text>
      <Text style={styles.partyLine}>{address.country_code}</Text>
      {address.phone ? <Text style={styles.partyLine}>{address.phone}</Text> : null}
      {email ? <Text style={styles.partyEmail}>{email}</Text> : null}
    </View>
  );
}

function Totals({
  totals,
  styles,
  ink,
}: {
  totals: DocumentTotals;
  styles: InvoiceStyles;
  ink: string;
}) {
  const refunded = totals.refunded_amount ? Number.parseFloat(totals.refunded_amount) : 0;
  const ccy = totals.currency_code;
  const hasBreakdown = !!(totals.tax_lines && totals.tax_lines.length > 0);
  // Prices include GST/VAT (F153): the tax is a note under the total, not a
  // row that adds up to it.
  const inclusive = totals.tax_inclusive === true;
  return (
    <View style={styles.totalsRow}>
      <View style={styles.totalsBox}>
        <View style={styles.totalsLine}>
          <Text style={styles.totalsLabel}>Subtotal</Text>
          <Text style={styles.totalsValue}>{formatCurrency(totals.subtotal, ccy)}</Text>
        </View>
        <View style={styles.totalsLine}>
          <Text style={styles.totalsLabel}>Shipping</Text>
          <Text style={styles.totalsValue}>{formatCurrency(totals.shipping_total, ccy)}</Text>
        </View>
        {/* When the per-jurisdiction breakdown is available, render each
            line individually and skip the aggregate "Tax" row to avoid
            double-counting visually. Falls back to a single Tax row for
            orders pre-dating the persistence wiring. */}
        {inclusive ? null : hasBreakdown ? (
          totals.tax_lines!.map((tl, i) => (
            <View key={i} style={styles.totalsLine}>
              <Text style={styles.totalsLabel}>{tl.description}</Text>
              <Text style={styles.totalsValue}>{formatCurrency(tl.amount, ccy)}</Text>
            </View>
          ))
        ) : (
          <View style={styles.totalsLine}>
            <Text style={styles.totalsLabel}>Tax</Text>
            <Text style={styles.totalsValue}>{formatCurrency(totals.tax_total, ccy)}</Text>
          </View>
        )}
        {Number.parseFloat(totals.discount_total) > 0 && (
          <View style={styles.totalsLine}>
            <Text style={styles.totalsLabel}>Discount</Text>
            <Text style={styles.totalsValue}>−{formatCurrency(totals.discount_total, ccy)}</Text>
          </View>
        )}
        {Number.parseFloat(totals.gift_card_total ?? "0") > 0 && (
          <View style={styles.totalsLine}>
            <Text style={styles.totalsLabel}>Paid by gift card</Text>
            <Text style={styles.totalsValue}>−{formatCurrency(totals.gift_card_total ?? "0", ccy)}</Text>
          </View>
        )}
        <View style={[styles.grandRule, { backgroundColor: ink }]} />
        <View style={styles.grandLine}>
          <Text style={styles.grandLabel}>Total</Text>
          <Text style={styles.grandValue}>{formatCurrency(totals.grand_total, ccy)}</Text>
        </View>
        {inclusive && (
          <View style={[styles.totalsLine, { marginTop: 6 }]}>
            <Text style={styles.totalsLabel}>{taxRowLabel(true, ccy)}</Text>
            <Text style={styles.totalsLabel}>{formatCurrency(totals.tax_total, ccy)}</Text>
          </View>
        )}
        {refunded > 0 && (
          <View style={[styles.totalsLine, { marginTop: 6 }]}>
            <Text style={styles.totalsLabel}>Refunded</Text>
            <Text style={styles.totalsValue}>−{formatCurrency(refunded, ccy)}</Text>
          </View>
        )}
      </View>
    </View>
  );
}

// TaxBreakdownBlock renders the full per-jurisdiction breakdown above
// the totals strip — useful for India GST where customers + auditors
// expect to see CGST + SGST or IGST split out with HSN/rate context.
// Heading switches to "GST breakdown" when the seller country is IN.
function TaxBreakdownBlock({
  totals,
  countryCode,
  accent,
  styles,
}: {
  totals: DocumentTotals;
  countryCode?: string;
  accent: string;
  styles: InvoiceStyles;
}) {
  if (!totals.tax_lines || totals.tax_lines.length === 0) return null;
  const heading = countryCode === "IN" ? "GST breakdown" : "Tax breakdown";
  return (
    <View style={styles.taxBlock}>
      <Text style={[styles.taxHeading, { color: accent }]}>{heading}</Text>
      <View style={styles.taxTable}>
        <View style={styles.taxHeaderRow}>
          <Text style={[styles.taxTh, styles.taxColDesc]}>Component</Text>
          <Text style={[styles.taxTh, styles.taxColRate]}>Rate</Text>
          <Text style={[styles.taxTh, styles.taxColAmount]}>Amount</Text>
        </View>
        {totals.tax_lines.map((tl, i) => (
          <View key={i} style={styles.taxRow}>
            <View style={styles.taxColDesc}>
              <Text style={styles.taxTd}>{tl.description}</Text>
              {tl.jurisdiction ? <Text style={styles.taxTdMuted}>{tl.jurisdiction}</Text> : null}
            </View>
            <Text style={[styles.taxTd, styles.taxColRate]}>{formatRate(tl.rate)}</Text>
            <Text style={[styles.taxTd, styles.taxColAmount]}>{formatCurrency(tl.amount, totals.currency_code)}</Text>
          </View>
        ))}
      </View>
    </View>
  );
}

/** `rate` is the API's fraction ("0.0825"); renders "8.25%", up to 3 decimals. */
export function formatRate(rate: string): string {
  const n = Number.parseFloat(rate);
  if (Number.isNaN(n)) return rate;
  // toFixed(3) absorbs float noise (0.07 * 100 = 7.000000000000001); Number() trims zeros.
  return `${Number((n * 100).toFixed(3))}%`;
}

// ─────────────────────────────────────────────────────────────────────────
// Document
// ─────────────────────────────────────────────────────────────────────────

interface PdfProps {
  doc: InvoiceDocument;
}

export function InvoicePdf({ doc }: PdfProps) {
  const theme = resolveInvoiceTheme(doc.store);
  const styles = createStyles(theme);
  const { ink: INK, accent } = theme;
  const isReceipt = doc.kind === "receipt";
  const titleText = isReceipt ? "RECEIPT" : "INVOICE";
  // Invoice statuses pivot on whether the customer has settled payment.
  // Receipts are only ever issued post-delivery, so the banner reads as
  // a confirmation rather than a request.
  const statusLabel = isReceipt
    ? "DELIVERED"
    : isPaid(doc.payment_status)
      ? "PAID"
      : "AMOUNT DUE";
  const statusMeta = isReceipt
    ? `Order delivered ${doc.payment_date ? formatDate(doc.payment_date) : formatDate(doc.issue_date)}`
    : isPaid(doc.payment_status)
      ? `Payment received ${formatDate(doc.issue_date)}`
      : `Please remit ${formatCurrency(doc.totals.grand_total, doc.totals.currency_code)} on or before this date`;

  const ship = doc.ship_to ?? doc.bill_to;
  const showShipBlock = doc.ship_to && JSON.stringify(doc.ship_to) !== JSON.stringify(doc.bill_to);

  return (
    <Document
      title={`${titleText} ${doc.document_number}`}
      author={doc.store.name}
      subject={`${titleText} for ${doc.order_number}`}
      creator={doc.store.name}
      producer={doc.store.name}
    >
      <Page size="A4" style={styles.page}>
        {/* Accent strip — thin for invoice, taller for receipt so the
            two documents read visually distinct at a glance. */}
        <View
          style={[styles.accentRule, { backgroundColor: accent, height: isReceipt ? 8 : 3 }]}
          fixed
        />

        {/* Header — logo + store identity */}
        <View style={styles.header}>
          {doc.store.logo_url ? (
            <Image style={styles.logo} src={doc.store.logo_url} />
          ) : (
            <Text style={styles.logoFallback}>{doc.store.name}</Text>
          )}
          <View style={styles.storeMeta}>
            <Text style={styles.storeName}>{doc.store.name}</Text>
            {doc.store.tagline ? <Text style={styles.storeMetaLine}>{doc.store.tagline}</Text> : null}
            {doc.store.contact_email ? <Text style={styles.storeMetaLine}>{doc.store.contact_email}</Text> : null}
          </View>
        </View>

        {/* Title + meta — receipt picks up the accent colour on the
            heading so it reads as the celebratory "you're done" moment
            rather than the matter-of-fact "here's the bill" of an invoice. */}
        <View style={styles.titleBlock}>
          <Text style={[styles.titleHeading, { color: isReceipt ? accent : INK }]}>{titleText}</Text>
          <View style={styles.titleMeta}>
            {/* One line each; "No." because the built-in font has no "№". */}
            {([
              [`${titleText} No.`, doc.document_number],
              ["Issued", formatDate(doc.issue_date)],
              ["Order", doc.order_number],
            ] as const).map(([label, value]) => (
              <View key={label} style={styles.metaRow}>
                <Text style={styles.metaLabel}>{label}</Text>
                <Text style={styles.metaValue}>{value}</Text>
              </View>
            ))}
          </View>
        </View>

        {/* Parties */}
        <View style={styles.partiesRow}>
          <PartyBlock label="Bill to" address={doc.bill_to} email={doc.customer_email} styles={styles} />
          {showShipBlock && <PartyBlock label="Ship to" address={ship} styles={styles} />}
        </View>

        {/* Line items */}
        <View style={styles.table}>
          <View style={styles.tableHeader}>
            <Text style={[styles.th, styles.colDescription]}>Description</Text>
            <Text style={[styles.th, styles.colQty]}>Qty</Text>
            <Text style={[styles.th, styles.colPrice]}>Unit price</Text>
            <Text style={[styles.th, styles.colTotal]}>Amount</Text>
          </View>
          {doc.lines.map((line, i) => (
            <ItemRow key={i} line={line} currency={doc.totals.currency_code} styles={styles} />
          ))}
        </View>

        {/* Per-jurisdiction tax breakdown — GST/VAT/sales-tax detail. */}
        <TaxBreakdownBlock
          totals={doc.totals}
          countryCode={doc.store.country_code}
          accent={accent}
          styles={styles}
        />

        {/* Totals */}
        <Totals totals={doc.totals} styles={styles} ink={INK} />

        {/* Status banner — receipts get a filled accent banner so the
            document reads as the official "delivered & paid" record at
            a glance; invoices get the quieter hairline-rule banner. */}
        {isReceipt ? (
          <View style={[styles.statusBannerFilled, { backgroundColor: accent }]}>
            <Text style={styles.statusLabelFilled}>{statusLabel}</Text>
            <Text style={styles.statusMetaFilled}>{statusMeta}</Text>
          </View>
        ) : (
          <View style={styles.statusBanner}>
            <Text style={[styles.statusLabel, { color: isPaid(doc.payment_status) ? accent : INK }]}>
              {statusLabel}
            </Text>
            <Text style={styles.statusMeta}>{statusMeta}</Text>
          </View>
        )}

        {/* Notes */}
        {doc.notes ? <View style={styles.notes}><Text>{doc.notes}</Text></View> : null}

        {/* Footer (fixed on every page) */}
        <View style={styles.footer} fixed>
          <Text>
            {doc.store.name}
            {doc.store.contact_email ? ` · ${doc.store.contact_email}` : ""}
          </Text>
          <Text
            style={styles.pageNum}
            render={({ pageNumber, totalPages }) => `Page ${pageNumber} of ${totalPages}`}
          />
        </View>
      </Page>
    </Document>
  );
}

// Convenience re-export for clarity at call sites: identical layout, the
// `kind` field on the document drives the title + status copy.
export const ReceiptPdf = InvoicePdf;
