// apps/admin/lib/api/settings-api.ts
//
// Typed API client for payment, shipping, and tax settings endpoints.
// Follows the same calling convention as marketplace-api.ts — server
// components pass SessionHeaders from getServerSessionContext().

import type {
  SessionHeaders,
  MutationResult,
  MutationError,
} from "./marketplace-api";

const MARKETPLACE_API_URL =
  process.env.MARKETPLACE_API_URL ?? "http://localhost:8088";

// MARKETPLACE_INTERNAL_AUTH_SECRET, when set on the marketplace-api side,
// requires every admin request to carry a matching X-Internal-Auth header.
// Without this, settings endpoints 401 with "authentication required".
// Mirrors the wiring already in marketplace-api.ts and shipping-api.ts.
function marketplaceInternalAuth(): string {
  return process.env.MARKETPLACE_INTERNAL_AUTH_SECRET ?? "";
}

// ─────────────────────────────────────────────────────────────────────────
// Wire DTOs — match the backend JSON shapes in settings.go
// ─────────────────────────────────────────────────────────────────────────

export interface PaymentConfig {
  id: string;
  provider: string;
  api_key: string; // masked
  secret_key: string; // masked
  webhook_secret: string; // masked; empty when not configured
  /** "connect" when the seller connected Stripe by signing in; else "keys". */
  connection?: "connect" | "keys";
  /** The connected Stripe account (acct_…), when connection is "connect". */
  stripe_account_id?: string;
  /** The connected Square account (merchant id), when connection is "connect". */
  square_merchant_id?: string;
  mode: "test" | "live";
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface PaymentConfigUpsertInput {
  api_key: string;
  secret_key?: string;
  // webhook_secret semantics match the backend pointer:
  //   undefined (omit)    → preserve existing value
  //   ""       (empty)    → clear the column (fall back to API secret)
  //   "sk_..." (non-empty) → set the dedicated webhook signing secret
  webhook_secret?: string;
  mode: "test" | "live";
  is_active: boolean;
}

export interface TestConnectionResult {
  success: boolean;
  error?: string;
}

export interface StationReadiness {
  carriers: number;
  warehouse: "missing" | "matched" | "created" | "conflict";
}

export interface ShippingConfig {
  shipstation?: StationReadiness;
  ownership?: "platform" | "merchant";
  simulation?: boolean;
  id: string;
  provider: string;
  api_key: string; // masked
  secret_key: string; // masked
  mode: "test" | "live";
  enabled: boolean;
  handling_fee: string;
  free_shipping_threshold: string;
  /**
   * Fallback weight for products with none of their own. Defaults to
   * 500 — exactly what checkout used to hardcode — so an existing store
   * quotes identically until the merchant changes it.
   */
  default_parcel_weight_grams?: number;
  /**
   * Which warehouse this carrier ships from (#177 PR 5d). The
   * warehouse_* fields below are that warehouse's address, resolved by
   * the backend for display; this id is what the picker binds to.
   */
  warehouse_id?: string;
  warehouse_name?: string;
  warehouse_line1?: string;
  warehouse_line2?: string;
  warehouse_city?: string;
  warehouse_region?: string;
  warehouse_postal?: string;
  warehouse_country?: string;
  warehouse_phone?: string;
  warehouse_contact_person?: string;
  warehouse_email?: string;
  /** Whether a Delhivery pickup is auto-scheduled when a label is created. */
  auto_schedule_pickup?: boolean;
  /** "HH:MM:SS" — pickup slot start; fed back to Delhivery as pickup_time. */
  default_pickup_slot_start?: string;
  /** "HH:MM:SS" — UI-only slot end, rendered in the admin pickup row. */
  default_pickup_slot_end?: string;
  created_at: string;
  updated_at: string;
}

export interface ShippingConfigUpsertInput {
  check_shipstation?: boolean;
  publish_warehouse?: boolean;
  api_key: string;
  secret_key?: string;
  mode: "test" | "live";
  is_active: boolean;
  handling_fee: number;
  free_shipping_min: number;
  /** 0 leaves the stored value untouched. */
  default_parcel_weight_grams?: number;
  /**
   * The warehouse to ship from. Since #177 PR 5d this is what the admin
   * sends; it takes precedence over the warehouse_* fields below, which
   * the backend keeps only for clients that have not been updated.
   */
  warehouse_id?: string;
  warehouse_name?: string;
  warehouse_line1?: string;
  warehouse_line2?: string;
  warehouse_city?: string;
  warehouse_region?: string;
  warehouse_postal?: string;
  warehouse_country?: string;
  warehouse_phone?: string;
  warehouse_contact_person?: string;
  warehouse_email?: string;
  auto_schedule_pickup?: boolean;
  default_pickup_slot_start?: string;
  default_pickup_slot_end?: string;
}

export interface TaxConfig {
  strategy: string;
  rate?: number;
  taxjar?: {
    configured: boolean;
    api_key?: string;
    mode?: string;
    is_active: boolean;
  };
  india_gst?: {
    description: string;
  };
}

export interface TaxJarUpsertInput {
  api_key: string;
  mode: "test" | "live";
}

// SupportedProviders is the country-driven catalogue of payment gateways,
// shipping carriers, and tax strategy allowed for a store. The admin UI
// renders one configuration card per entry in payment_providers and
// shipping_carriers, turning the previously empty state into a live picker.
export interface SupportedProviders {
  easyship_live_pilot?: boolean;
  easyship_mode?: "test" | "live";
  shippit_manual_setup?: boolean;
  manual_delivery?: boolean;
  country_code: string;
  country_name: string;
  currency_code: string;
  payment_providers: string[];
  shipping_carriers: string[];
  tax_strategy: string;
  tax_rate?: number;
}

// ─────────────────────────────────────────────────────────────────────────
// Helpers — same patterns as marketplace-api.ts
// ─────────────────────────────────────────────────────────────────────────

function commonHeaders(session: SessionHeaders): HeadersInit {
  const headers: Record<string, string> = {
    "X-User-Id": session.userId,
    "X-Tenant-Id": session.tenantId,
    Accept: "application/json",
    "Content-Type": "application/json",
  };
  if (marketplaceInternalAuth()) {
    headers["X-Internal-Auth"] = marketplaceInternalAuth();
  }
  return headers;
}

function readHeaders(session: SessionHeaders): HeadersInit {
  const headers: Record<string, string> = {
    "X-User-Id": session.userId,
    "X-Tenant-Id": session.tenantId,
    Accept: "application/json",
  };
  if (marketplaceInternalAuth()) {
    headers["X-Internal-Auth"] = marketplaceInternalAuth();
  }
  return headers;
}

interface ApiError {
  error: string;
  message: string;
  details?: Record<string, unknown>;
}

async function parseMutationError(res: Response): Promise<MutationError> {
  const body = (await res.json().catch(() => null)) as ApiError | null;
  return {
    code: body?.error ?? "unknown_error",
    message: body?.message || "Something went wrong. Please try again.",
    field:
      typeof body?.details?.field === "string"
        ? (body.details.field as string)
        : undefined,
    details: body?.details,
  };
}

function settingsUrl(storeId: string, path: string): string {
  return `${MARKETPLACE_API_URL}/api/v1/admin/stores/${storeId}/settings/${path}`;
}

// ─────────────────────────────────────────────────────────────────────────
// Settings metadata — country-driven provider catalogue
// ─────────────────────────────────────────────────────────────────────────

// getSupportedProviders fetches the payment providers, shipping carriers,
// and tax strategy allowed for the store's country. Returns null when the
// store or country is not configured — the UI renders an error state.
export async function getSupportedProviders(
  storeId: string,
  session: SessionHeaders,
): Promise<SupportedProviders | null> {
  const res = await fetch(settingsUrl(storeId, "supported-providers"), {
    cache: "no-store",
    headers: readHeaders(session),
  });
  if (res.status === 401 || res.status === 403 || res.status === 404) {
    return null;
  }
  if (!res.ok) {
    throw new Error(`marketplace-api: getSupportedProviders ${res.status}`);
  }
  const body = (await res.json()) as { data: SupportedProviders };
  return body.data ?? null;
}

// ─────────────────────────────────────────────────────────────────────────
// Payment settings
// ─────────────────────────────────────────────────────────────────────────

export async function listPaymentConfigs(
  storeId: string,
  session: SessionHeaders,
): Promise<PaymentConfig[]> {
  const res = await fetch(settingsUrl(storeId, "payments"), {
    cache: "no-store",
    headers: readHeaders(session),
  });
  if (res.status === 401 || res.status === 403 || res.status === 404) {
    return [];
  }
  if (!res.ok) {
    throw new Error(`marketplace-api: listPaymentConfigs ${res.status}`);
  }
  const body = (await res.json()) as { data: PaymentConfig[] };
  return body.data ?? [];
}

export async function upsertPaymentConfig(
  storeId: string,
  provider: string,
  body: PaymentConfigUpsertInput,
  session: SessionHeaders,
): Promise<MutationResult<PaymentConfig>> {
  const res = await fetch(
    settingsUrl(storeId, `payments/${encodeURIComponent(provider)}`),
    {
      method: "PUT",
      cache: "no-store",
      headers: commonHeaders(session),
      body: JSON.stringify(body),
    },
  );
  if (!res.ok) {
    return { ok: false, error: await parseMutationError(res) };
  }
  const data = (await res.json()) as { data: PaymentConfig };
  return { ok: true, data: data.data };
}

export async function deletePaymentConfig(
  storeId: string,
  provider: string,
  session: SessionHeaders,
): Promise<MutationResult<true>> {
  const res = await fetch(
    settingsUrl(storeId, `payments/${encodeURIComponent(provider)}`),
    {
      method: "DELETE",
      cache: "no-store",
      // readHeaders, not a hand-rolled literal: it carries X-Internal-Auth,
      // which marketplace-api requires. Both DELETEs omitted it and were
      // rejected 401 every time — removing a payment or shipping config
      // never worked, and the UI discarded the error so it looked like
      // nothing happened.
      headers: readHeaders(session),
    },
  );
  if (res.status === 204 || res.ok) {
    return { ok: true, data: true };
  }
  return { ok: false, error: await parseMutationError(res) };
}

export async function testPaymentConnection(
  storeId: string,
  provider: string,
  session: SessionHeaders,
): Promise<TestConnectionResult> {
  const res = await fetch(
    settingsUrl(storeId, `payments/${encodeURIComponent(provider)}/test`),
    {
      method: "POST",
      cache: "no-store",
      headers: commonHeaders(session),
    },
  );
  if (!res.ok) {
    return {
      success: false,
      error: "Something went wrong. Please try again.",
    };
  }
  const body = (await res.json()) as { data: TestConnectionResult };
  return body.data;
}

// ─────────────────────────────────────────────────────────────────────────
// Shipping settings
// ─────────────────────────────────────────────────────────────────────────

export async function listShippingConfigs(
  storeId: string,
  session: SessionHeaders,
): Promise<ShippingConfig[]> {
  const res = await fetch(settingsUrl(storeId, "shipping"), {
    cache: "no-store",
    headers: readHeaders(session),
  });
  if (res.status === 401 || res.status === 403 || res.status === 404) {
    return [];
  }
  if (!res.ok) {
    throw new Error(`marketplace-api: listShippingConfigs ${res.status}`);
  }
  const body = (await res.json()) as { data: ShippingConfig[] };
  return body.data ?? [];
}

export async function upsertShippingConfig(
  storeId: string,
  provider: string,
  body: ShippingConfigUpsertInput,
  session: SessionHeaders,
): Promise<MutationResult<Pick<ShippingConfig, "shipstation">>> {
  const { check_shipstation: checkOnly, ...payload } = body;
  const path = checkOnly ? "shipping/shipstation/check" : `shipping/${encodeURIComponent(provider)}`;
  const res = await fetch(
    settingsUrl(storeId, path),
    {
      method: checkOnly ? "POST" : "PUT",
      redirect: "error",
      cache: "no-store",
      headers: commonHeaders(session),
      body: JSON.stringify(payload),
    },
  );
  if (!res.ok) {
    return { ok: false, error: await parseMutationError(res) };
  }
  const data = (await res.json()) as { data: Pick<ShippingConfig, "shipstation"> };
  return { ok: true, data: data.data };
}

export async function deleteShippingConfig(
  storeId: string,
  provider: string,
  session: SessionHeaders,
): Promise<MutationResult<true>> {
  const res = await fetch(
    settingsUrl(storeId, `shipping/${encodeURIComponent(provider)}`),
    {
      method: "DELETE",
      cache: "no-store",
      // readHeaders, not a hand-rolled literal: it carries X-Internal-Auth,
      // which marketplace-api requires. Both DELETEs omitted it and were
      // rejected 401 every time — removing a payment or shipping config
      // never worked, and the UI discarded the error so it looked like
      // nothing happened.
      headers: readHeaders(session),
    },
  );
  if (res.status === 204 || res.ok) {
    return { ok: true, data: true };
  }
  return { ok: false, error: await parseMutationError(res) };
}

// ─────────────────────────────────────────────────────────────────────────
// Tax settings
// ─────────────────────────────────────────────────────────────────────────

export async function getTaxConfig(
  storeId: string,
  session: SessionHeaders,
): Promise<TaxConfig | null> {
  const res = await fetch(settingsUrl(storeId, "tax"), {
    cache: "no-store",
    headers: readHeaders(session),
  });
  if (res.status === 401 || res.status === 403 || res.status === 404) {
    return null;
  }
  if (!res.ok) {
    throw new Error(`marketplace-api: getTaxConfig ${res.status}`);
  }
  const body = (await res.json()) as { data: TaxConfig };
  return body.data;
}

export async function upsertTaxJarConfig(
  storeId: string,
  body: TaxJarUpsertInput,
  session: SessionHeaders,
): Promise<MutationResult<true>> {
  const res = await fetch(settingsUrl(storeId, "tax/taxjar"), {
    method: "PUT",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    return { ok: false, error: await parseMutationError(res) };
  }
  return { ok: true, data: true };
}

// ─────────────────────────────────────────────────────────────────────────
// Stripe Connect — the seller signs in to their own Stripe account.
// ─────────────────────────────────────────────────────────────────────────

/** Returns the Stripe URL to send the seller to. */
export async function startStripeConnect(
  storeId: string,
  session: SessionHeaders,
): Promise<MutationResult<string>> {
  const res = await fetch(settingsUrl(storeId, "stripe-connect"), {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
  });
  if (!res.ok) return { ok: false, error: await parseMutationError(res) };
  const body = (await res.json()) as { url: string };
  return { ok: true, data: body.url };
}

/** Finishes the connection with the code and state Stripe returned. */
export async function completeStripeConnect(
  storeId: string,
  code: string,
  state: string,
  session: SessionHeaders,
): Promise<MutationResult<PaymentConfig>> {
  const res = await fetch(settingsUrl(storeId, "stripe-connect/complete"), {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify({ code, state }),
  });
  if (!res.ok) return { ok: false, error: await parseMutationError(res) };
  const body = (await res.json()) as { data: PaymentConfig };
  return { ok: true, data: body.data };
}

export async function disconnectStripe(
  storeId: string,
  session: SessionHeaders,
): Promise<MutationResult<true>> {
  const res = await fetch(settingsUrl(storeId, "stripe-connect"), {
    method: "DELETE",
    cache: "no-store",
    headers: commonHeaders(session),
  });
  if (res.status === 204 || res.ok) return { ok: true, data: true };
  return { ok: false, error: await parseMutationError(res) };
}

/** Starts Connect with Square: returns the Square URL to send the seller to. */
export async function startSquareConnect(
  storeId: string,
  session: SessionHeaders,
): Promise<MutationResult<string>> {
  const res = await fetch(settingsUrl(storeId, "square-connect"), {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
  });
  if (!res.ok) return { ok: false, error: await parseMutationError(res) };
  const body = (await res.json()) as { url: string };
  return { ok: true, data: body.url };
}

/** Finishes Connect with Square with the code and state Square returned. */
export async function completeSquareConnect(
  storeId: string,
  code: string,
  state: string,
  session: SessionHeaders,
): Promise<MutationResult<PaymentConfig>> {
  const res = await fetch(settingsUrl(storeId, "square-connect/complete"), {
    method: "POST",
    cache: "no-store",
    headers: commonHeaders(session),
    body: JSON.stringify({ code, state }),
  });
  if (!res.ok) return { ok: false, error: await parseMutationError(res) };
  const body = (await res.json()) as { data: PaymentConfig };
  return { ok: true, data: body.data };
}

/** Disconnects Square, revoking Mark8ly's access in Square too. */
export async function disconnectSquare(
  storeId: string,
  session: SessionHeaders,
): Promise<MutationResult<true>> {
  const res = await fetch(settingsUrl(storeId, "square-connect"), {
    method: "DELETE",
    cache: "no-store",
    headers: commonHeaders(session),
  });
  if (res.status === 204 || res.ok) return { ok: true, data: true };
  return { ok: false, error: await parseMutationError(res) };
}

export async function configureShippitTracking(
  storeId: string,
  session: SessionHeaders,
): Promise<boolean> {
  const response = await fetch(settingsUrl(storeId, "shipping/shippit/webhook"), {
    method: "POST",
    headers: commonHeaders(session),
    cache: "no-store",
    redirect: "error",
    signal: AbortSignal.timeout(24000),
  });
  return response.ok && (await response.json()).data?.configured === true;
}
