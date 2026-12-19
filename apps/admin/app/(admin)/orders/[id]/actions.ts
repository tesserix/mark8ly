"use server";

// app/orders/[id]/actions.ts
//
// Server actions for the order detail page. Each action:
// 1. Reads the session from middleware-forwarded headers
// 2. Validates the form input minimally (the API enforces the real rules)
// 3. Calls the marketplace-api client function
// 4. Revalidates the order path on success
// 5. Returns a typed result for the client form to render inline

import { revalidatePath } from "next/cache";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { sendStationOrder } from "@/lib/api/shipping-api";
import { headers } from "next/headers";

import {
  cancelOrder,
  confirmOrder,
  fulfillOrder,
  refundOrder,
  type PaymentStatus,
} from "@/lib/api/marketplace-api";
import { recordOutsideRefund, type OutsideRefundBody } from "@/lib/api/instore-api";

export interface OrderActionResult {
  ok: boolean;
  error?: {
    code: string;
    message: string;
    field?: string;
  };
}

interface ActionContext {
  userId: string;
  tenantId: string;
  storeId: string;
}

async function readContext(storeId: string): Promise<ActionContext | null> {
  const h = await headers();
  const userId = h.get("x-session-user-id") ?? "";
  const tenantId = h.get("x-session-tenant-id") ?? "";
  if (!userId || !tenantId || !storeId) return null;
  return { userId, tenantId, storeId };
}

function noSession(): OrderActionResult {
  return {
    ok: false,
    error: {
      code: "no_session",
      message: "Your session has expired. Please sign in again.",
    },
  };
}

// ─────────────────────────────────────────────────────────────────────────
// Confirm
// ─────────────────────────────────────────────────────────────────────────

export interface ConfirmOrderActionInput {
  paymentStatus?: PaymentStatus;
  reason?: string;
}

export async function confirmOrderAction(
  storeId: string,
  orderId: string,
  input: ConfirmOrderActionInput,
): Promise<OrderActionResult> {
  const ctx = await readContext(storeId);
  if (!ctx) return noSession();

  const result = await confirmOrder(
    ctx.storeId,
    orderId,
    {
      payment_status: input.paymentStatus,
      reason: input.reason ?? "",
    },
    { userId: ctx.userId, tenantId: ctx.tenantId },
  );
  if (!result.ok) {
    return { ok: false, error: { code: result.error.code, message: result.error.message } };
  }
  revalidatePath(`/orders/${orderId}`);
  revalidatePath(`/orders`);
  return { ok: true };
}

// ─────────────────────────────────────────────────────────────────────────
// Fulfill
// ─────────────────────────────────────────────────────────────────────────

export async function fulfillOrderAction(
  storeId: string,
  orderId: string,
): Promise<OrderActionResult> {
  const ctx = await readContext(storeId);
  if (!ctx) return noSession();

  const result = await fulfillOrder(ctx.storeId, orderId, {
    userId: ctx.userId,
    tenantId: ctx.tenantId,
  });
  if (!result.ok) {
    return { ok: false, error: { code: result.error.code, message: result.error.message } };
  }
  revalidatePath(`/orders/${orderId}`);
  revalidatePath(`/orders`);
  return { ok: true };
}

// ─────────────────────────────────────────────────────────────────────────
// Cancel
// ─────────────────────────────────────────────────────────────────────────

export interface CancelOrderActionInput {
  reason: string;
}

export async function cancelOrderAction(
  storeId: string,
  orderId: string,
  input: CancelOrderActionInput,
): Promise<OrderActionResult> {
  const ctx = await readContext(storeId);
  if (!ctx) return noSession();

  if (!input.reason || input.reason.trim() === "") {
    return {
      ok: false,
      error: {
        code: "validation_failed",
        message: "Reason is required.",
        field: "reason",
      },
    };
  }

  const result = await cancelOrder(
    ctx.storeId,
    orderId,
    { reason: input.reason.trim() },
    { userId: ctx.userId, tenantId: ctx.tenantId },
  );
  if (!result.ok) {
    return { ok: false, error: { code: result.error.code, message: result.error.message } };
  }
  revalidatePath(`/orders/${orderId}`);
  revalidatePath(`/orders`);
  return { ok: true };
}

// ─────────────────────────────────────────────────────────────────────────
// Refund
// ─────────────────────────────────────────────────────────────────────────

export interface RefundOrderActionInput {
  amount: string;
  paymentStatus: PaymentStatus;
  reason?: string;
  refundRequestId: string;
}

export async function refundOrderAction(
  storeId: string,
  orderId: string,
  input: RefundOrderActionInput,
): Promise<OrderActionResult> {
  const ctx = await readContext(storeId);
  if (!ctx) return noSession();

  // Defense-in-depth: the API enforces the real rule (positive, ≤ grand_total).
  const amount = Number.parseFloat(input.amount);
  if (!Number.isFinite(amount) || amount <= 0) {
    return {
      ok: false,
      error: {
        code: "validation_failed",
        message: "Amount must be a positive number.",
        field: "amount",
      },
    };
  }
  if (
    input.paymentStatus !== "partially_refunded" &&
    input.paymentStatus !== "refunded"
  ) {
    return {
      ok: false,
      error: {
        code: "validation_failed",
        message: "Payment status target must be partially_refunded or refunded.",
        field: "payment_status",
      },
    };
  }
  if (!input.refundRequestId) {
    return {
      ok: false,
      error: {
        code: "validation_failed",
        message: "Refund request id is required.",
        field: "refund_request_id",
      },
    };
  }

  const result = await refundOrder(
    ctx.storeId,
    orderId,
    {
      amount: input.amount,
      payment_status: input.paymentStatus,
      reason: input.reason ?? "",
      refund_request_id: input.refundRequestId,
    },
    { userId: ctx.userId, tenantId: ctx.tenantId },
  );
  if (!result.ok) {
    return { ok: false, error: { code: result.error.code, message: result.error.message } };
  }
  revalidatePath(`/orders/${orderId}`);
  revalidatePath(`/orders`);
  return { ok: true };
}

// Records a refund of an in-store sale made outside mark8ly (#1110). Owner
// and admin only; the API enforces it.
export async function recordOutsideRefundAction(
  storeId: string,
  orderId: string,
  body: OutsideRefundBody,
): Promise<OrderActionResult> {
  const ctx = await readContext(storeId);
  if (!ctx) return noSession();
  const res = await recordOutsideRefund(storeId, orderId, body, { userId: ctx.userId, tenantId: ctx.tenantId });
  if (!res.ok) return { ok: false, error: res.error };
  revalidatePath(`/orders/${orderId}`);
  return { ok: true };
}

export async function exportStationOrder(storeId: string, orderId: string, easyship = false, operation: "send" | "lookup" = "send") {
  const { currentStore, userId, tenantId, role } = await getServerSessionContext();
  if ((role !== "owner" && role !== "admin") || !currentStore || currentStore.id !== storeId ||
      !/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(orderId)) return null;
  if (operation !== "send" && operation !== "lookup") return null;
  return sendStationOrder(storeId, orderId, { userId, tenantId }, easyship, operation);
}
