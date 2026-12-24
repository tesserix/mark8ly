// app/orders/[id]/page.tsx
//
// Order detail page. Server component fetches the order via getOrder and
// composes the editorial detail layout: header (number + status badges) →
// items table → addresses → totals → actions bar (client component).

import {
  noAccess,
  ReadOnlyFor,
  WriteControls,
} from "@/components/layout/NoAccess";
import { notFound } from "next/navigation";

import { Breadcrumbs } from "@/components/layout";
import { OrderActionsBar } from "@/components/orders/OrderActionsBar";
import { OrderArtworkPanel } from "@/components/orders/OrderArtworkPanel";
import { ShipStationExport } from "@/components/orders/ShipStationExport";
import { easyshipOrderEnabled } from "@/lib/settings/easyship-orders";
import { listShippingConfigs } from "@/lib/api/settings-api";
import { MarkShippedPanel } from "@/components/orders/MarkShippedPanel";
import { ShippingLabelPanel } from "@/components/orders/ShippingLabelPanel";
import { ShipAnotherWay } from "@/components/orders/ShipAnotherWay";
import { OrderAddressCard } from "@/components/orders/OrderAddressCard";
import { OrderDetailHeader } from "@/components/orders/OrderDetailHeader";
import { OrderDocumentsPanel } from "@/components/orders/OrderDocumentsPanel";
import { OrderItemsTable } from "@/components/orders/OrderItemsTable";
import { OrderLifecycleStepper } from "@/components/orders/OrderLifecycleStepper";
import { OrderTotalsCard } from "@/components/orders/OrderTotalsCard";
import { OutsideRefundForm } from "@/components/orders/OutsideRefundForm";
import {
  InStoreSaleCard,
  showsShipping,
} from "@/components/orders/InStoreSaleCard";
import { InStoreReceiptCard } from "@/components/orders/InStoreReceiptCard";
import { getOrder } from "@/lib/api/marketplace-api";
import { getDeliverySettings } from "@/lib/api/delivery-api";
import { getOrderShipment } from "@/lib/api/shipping-api";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { canEdit, canView } from "@/lib/auth/page-access";

interface PageProps {
  params: Promise<{ id: string }>;
}

export default async function OrderDetailPage({ params }: PageProps) {
  const denied = await noAccess("/orders/[id]");
  if (denied) return denied;

  const { id } = await params;
  const session = await getServerSessionContext();
  const { tenantName, email, currentStore, userId, tenantId, role } = session;

  if (!currentStore) {
    notFound();
  }

  const order = await getOrder(currentStore.id, id, { userId, tenantId });
  if (!order) {
    notFound();
  }
  // Receipt availability is gated on shipment delivery, so we look it up
  // in parallel-friendly fashion. Failures (no shipment yet) yield null
  // and the documents panel renders the receipt as not-yet-available.
  const shipment = await getOrderShipment(currentStore.id, id, {
    userId,
    tenantId,
  }).catch(() => null);

  const delivery = await getDeliverySettings(currentStore.id, {
    userId,
    tenantId,
  });
  const manualDelivery = delivery?.manual_delivery ?? true;
  const easyship = order.shipping_carrier === "easyship";
  // A carrier order shipped another way is an own shipment from then on.
  // Voided labels keep their status; cancel_* says the carrier cancelled them.
  const deadShipment = !shipment || shipment.status === "cancelled" ||
    (shipment.cancel_action === "cancel_forward" && shipment.cancel_status === "succeeded");
  const shippedAnotherWay = shipment?.provider === "own" && !deadShipment;
  const ownDelivery = manualDelivery || easyship || order.shipping_carrier === "own" || shippedAnotherWay;
  const noLiveLabel = deadShipment;
  const canShip = order.status !== "cancelled" && (
    order.payment_status === "paid" || order.payment_status === "partially_refunded" ||
    (order.payment_status === "pending" && Number(order.grand_total) === 0)
  );
  const exportable = !shipment && order.status === "confirmed" && order.payment_status === "paid";
  const eligible = (role === "owner" || role === "admin") && !manualDelivery &&
    ((easyship && canShip) || (order.shipping_carrier === "own" && exportable));
  const configs = eligible
    ? await listShippingConfigs(currentStore.id, { userId, tenantId }).catch(() => [])
    : [];
  const canExport = order.shipping_carrier === "own" &&
    configs.some(cfg => cfg.provider === "shipengine" && cfg.mode === "live" && !cfg.simulation);
  const canCheckEasyship = easyshipOrderEnabled(order.shipping_carrier, configs);
  const couriers = delivery?.couriers ?? [];

  return (
    <main className="flex flex-col gap-8" aria-labelledby="order-heading">
      <Breadcrumbs
        items={[
          { label: "Orders", href: "/orders" },
          { label: order.order_number },
        ]}
      />
      <ReadOnlyFor route="/orders/[id]" />

      {/* Masthead — serif order number + serif grand total on a single
          baseline. Meta row carries placed date, customer, item count. */}
      <OrderDetailHeader order={order} />

      {/* Lifecycle rail — the canonical status signal. Directly under
          the masthead so a merchant can read "where is this order" in
          one glance. No duplicated status badges above. */}
      <OrderLifecycleStepper
        order={order}
        shipmentStatus={shipment?.status ?? null}
        shippedAt={shipment?.shipped_at ?? null}
        deliveredAt={shipment?.delivered_at ?? null}
      />

      <div className="grid grid-cols-1 gap-10 lg:grid-cols-[minmax(0,1fr)_360px]">
        {/* Main column — tighter rhythm between financial sections
            (items → totals), looser at the section boundary into
            addresses. Creates grouping without adding chrome. */}
        <div className="flex min-w-0 flex-col gap-6">
          <OrderItemsTable
            items={order.items}
            currencyCode={order.currency_code}
          />
          {/* Directly under the items, above the money: for a custom
              order this is the production brief, and a merchant opening
              the page to find out what to make should not have to scroll
              past totals and addresses to reach it. Renders nothing when
              no line carries buyer input (#968). */}
          <OrderArtworkPanel
            storeId={currentStore.id}
            orderId={order.id}
            items={order.items}
          />
          <div className="border-t border-border-subtle pt-6">
            <OrderTotalsCard order={order} />
          </div>
          {showsShipping(order) ? (
            <div className="mt-4 border-t border-border-subtle pt-8">
              <OrderAddressCard addresses={order.addresses} />
            </div>
          ) : null}
        </div>

        {/* Aside — sticky action workspace. All three sections use the
            hairline system; no elevated cards inside. */}
        <aside className="flex flex-col gap-8 lg:sticky lg:top-8 lg:self-start">
          <WriteControls route="/orders/[id]" className="flex flex-col gap-8">
            <InStoreSaleCard order={order} />
            <OrderActionsBar
              order={order}
              shipmentStatus={shipment?.status ?? null}
              moneyActions={role === "owner" || role === "admin"}
            />
          </WriteControls>
          {showsShipping(order) ? (
            <div className="border-t border-border-subtle pt-8">
              {!canShip && (!shipment || shipment.status === "cancelled") ? (
                <p role="status" className="text-sm">
                  {order.status === "cancelled" || order.payment_status === "refunded"
                    ? "Shipping is unavailable for cancelled or fully refunded orders."
                    : "Wait for payment confirmation before creating a shipment or buying a label."}
                </p>
              ) : ownDelivery ? (
                delivery ? (
                  <WriteControls route="/orders/[id]">
                    {canCheckEasyship && (
                      <ShipStationExport easyship readOnly={!exportable} key={order.id} storeId={currentStore.id} orderId={order.id} />
                    )}
                    {canExport && <ShipStationExport key={order.id} storeId={currentStore.id} orderId={order.id} />}
                    <MarkShippedPanel
                      key={`${currentStore.id}:${order.id}`}
                      storeId={currentStore.id}
                      orderId={order.id}
                      orderStatus={order.status}
                      couriers={couriers}
                      initialShipment={shipment}
                      optionName={order.shipping_option_name}
                      optionEstimate={order.shipping_option_estimate}
                      canManageCouriers={canView(role, "/settings/shipping")}
                    />
                  </WriteControls>
                ) : (
                  <p role="alert" className="text-sm">
                    Delivery settings could not be loaded. Refresh the page
                    before recording a shipment.
                  </p>
                )
              ) : (
                <>
                  <ShippingLabelPanel
                    storeId={currentStore.id}
                    orderId={order.id}
                    orderStatus={order.status}
                    customerCarrier={order.shipping_carrier}
                    customerService={order.shipping_service}
                    readOnly={!canEdit(role, "/orders/[id]")}
                  />
                  {noLiveLabel && delivery && canEdit(role, "/orders/[id]") && (
                    <ShipAnotherWay>
                      <MarkShippedPanel
                        key={`${currentStore.id}:${order.id}:another`}
                        storeId={currentStore.id}
                        orderId={order.id}
                        orderStatus={order.status}
                        couriers={couriers}
                        initialShipment={null}
                        optionName={order.shipping_option_name}
                        optionEstimate={order.shipping_option_estimate}
                        canManageCouriers={canView(role, "/settings/shipping")}
                      />
                    </ShipAnotherWay>
                  )}
                </>
              )}
            </div>
          ) : null}
          <WriteControls route="/orders/[id]" className="flex flex-col gap-8">
            <InStoreReceiptCard
              storeId={currentStore.id}
              orderId={order.id}
              channel={order.channel}
            />
            {/* Refunds made outside mark8ly (#1110): in-store sales, owner and admin. */}
            {order.channel === "in_store" &&
            (role === "owner" || role === "admin") &&
            (order.payment_status === "paid" ||
              order.payment_status === "partially_refunded") ? (
              <section
                aria-labelledby="outside-refund-heading"
                className="flex flex-col gap-4 border-t border-border-subtle pt-8"
              >
                <h2
                  id="outside-refund-heading"
                  className="text-xs font-semibold uppercase tracking-[0.16em] text-foreground-tertiary"
                >
                  Record a refund
                </h2>
                <OutsideRefundForm order={order} />
              </section>
            ) : null}
            {/* Invoice-on-accept and receipt-on-delivery are online lifecycles;
              an in-store sale has the Receipt card above instead. */}
            {showsShipping(order) ? (
              <div className="border-t border-border-subtle pt-8">
                <OrderDocumentsPanel
                  order={order}
                  shipmentStatus={shipment?.status ?? null}
                />
              </div>
            ) : null}
          </WriteControls>
        </aside>
      </div>
    </main>
  );
}
