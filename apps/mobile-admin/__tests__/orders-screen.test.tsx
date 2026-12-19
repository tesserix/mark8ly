// Orders = the gesture-triage screen (inc2 Task 9). Pins the three things
// the brief calls out — a filter change refetches, the swipe actions reach
// the right mutations, and a long press opens the menu — plus the two
// judgement calls that carry real risk: which actions are LEGAL for a given
// order (this app has no undo, and a 409 is not a recoverable outcome for a
// merchant mid-triage), and the deliberate absence of an optimistic hide.
//
// Everything below the import block is mocked at the module boundary: this
// is a screen test, not an integration test.
jest.mock("lucide-react-native", () => new Proxy({}, { get: () => () => null }));


jest.mock("expo-image", () => {
  const { View } = require("react-native");
  return { Image: View };
});

jest.mock("react-native-safe-area-context", () => {
  const mock = require("react-native-safe-area-context/jest/mock");
  return { __esModule: true, ...mock.default };
});

const mockPush = jest.fn();
jest.mock("expo-router", () => ({ useRouter: () => ({ push: mockPush }) }));

jest.mock("@repo/mobile-shared/haptics/feedback", () => ({
  adminHaptics: {
    actionSucceeded: jest.fn(() => Promise.resolve()),
    actionFailed: jest.fn(() => Promise.resolve()),
    swipeThreshold: jest.fn(() => Promise.resolve()),
    menuOpen: jest.fn(() => Promise.resolve()),
    selectionChanged: jest.fn(() => Promise.resolve()),
  },
}));

jest.mock("@repo/mobile-shared/stores/tenant-store", () => ({
  useTenantStore: (selector: (s: unknown) => unknown) =>
    selector({ activeStore: { id: "s1", name: "Bondi Supply", currency_code: "AUD" } }),
}));

// --- controllable order list -------------------------------------------
// `useOrders` is called TWICE by the screen: once for the visible list and
// once, pinned to status "pending", for the header count. The mock keys off
// the params so the two can be asserted on independently — and so the count
// query can be proven not to disturb the list.
interface ListCall {
  status?: string;
  payment_status?: string;
  search?: string;
}
const mockListCalls: ListCall[] = [];
let mockOrders: unknown[] = [];
let mockPendingTotal = 0;
let mockIsError = false;
let mockIsLoading = false;
const mockRefetch = jest.fn();
const mockFetchNextPage = jest.fn();

jest.mock("@/lib/hooks/use-orders", () => ({
  useOrders: (params: ListCall = {}) => {
    mockListCalls.push(params);
    const isCountQuery = params.status === "pending" && params.search === undefined;
    const data = isCountQuery
      ? { pages: [{ data: [], meta: { page: 1, total: mockPendingTotal, total_pages: 1 } }] }
      : {
          pages: [
            {
              data: mockOrders.filter(
                (o) => !params.status || (o as { status: string }).status === params.status,
              ),
              meta: { page: 1, total: mockOrders.length, total_pages: 1 },
            },
          ],
        };
    return {
      data: mockIsError ? undefined : data,
      isError: mockIsError,
      isLoading: mockIsLoading,
      isRefetching: false,
      isFetchingNextPage: false,
      hasNextPage: false,
      refetch: mockRefetch,
      fetchNextPage: mockFetchNextPage,
    };
  },
}));

// --- controllable shipment ---------------------------------------------
// Keyed BY ORDER, and honouring `enabled`, because both are load-bearing:
// the screen drives one lazy probe whose key is derived from whichever
// sheet/menu is open, so "which order is being probed" and "is the probe on
// at all" are exactly the properties under test. A mock that returned the
// same shipment for every id, enabled or not, could not tell a correct probe
// from a probe pointed at the wrong order — or at nothing.
let mockShipments: Record<string, unknown> = {};
const mockUseShipment = jest.fn();
jest.mock("@/lib/hooks/use-shipment", () => ({
  useShipment: (orderId: string, enabled?: boolean) => {
    mockUseShipment(orderId, enabled);
    return { data: enabled && orderId ? mockShipments[orderId] : undefined };
  },
}));

// --- controllable mutations --------------------------------------------
const mockConfirmOrder = jest.fn();
const mockFulfillOrder = jest.fn();
const mockCancelOrder = jest.fn();
const mockRefundOrder = jest.fn();
const mockEmailLabel = jest.fn();

const mockPending = {
  confirmOrder: false,
  fulfillOrder: false,
  cancelOrder: false,
  refundOrder: false,
};

// Sticky, never-reset mutation errors — react-query does not clear them. If
// a sheet is ever bound straight back to `mutation.error`, the "does not
// leak between orders" suite goes red on the first open. Same trap the
// Dashboard shipped once.
const mockStickyError = new Error("a mutation that failed some time ago");

jest.mock("@/lib/admin-api/order-actions", () => ({
  useConfirmOrder: () => ({ mutate: mockConfirmOrder, isPending: mockPending.confirmOrder }),
  useFulfillOrder: () => ({ mutate: mockFulfillOrder, isPending: mockPending.fulfillOrder }),
  useCancelOrder: () => ({
    mutate: mockCancelOrder,
    isPending: mockPending.cancelOrder,
    error: mockStickyError,
  }),
  useRefundOrder: () => ({
    mutate: mockRefundOrder,
    isPending: mockPending.refundOrder,
    error: mockStickyError,
  }),
}));

jest.mock("@/lib/admin-api/shipment-actions", () => ({
  useEmailLabel: () => ({ mutate: mockEmailLabel, isPending: false }),
}));

import { act, fireEvent, render } from "@testing-library/react-native";
import { FlatList, StyleSheet } from "react-native";
import Animated from "react-native-reanimated";
import { adminHaptics } from "@repo/mobile-shared/haptics/feedback";
import OrdersScreen from "../app/(tabs)/orders/index";
import { MAX_FONT_SCALE } from "@/components/ui";
import { theme } from "@/lib/theme";
import {
  CONSTRUCTIVE_TONE,
  DESTRUCTIVE_TONE,
  assertNoAutoFire,
  assertSwipeConvention,
  swipeRow,
  type RowActions,
} from "../test-utils/swipe-convention";
import type { Order } from "@repo/mobile-shared/api/types";
import { composite } from "../test-utils/composite";

// jest-expo mocks `react-native-reanimated` with a stub whose default
// `Animated` export provides ONLY `View` and `ScrollView`. The real library
// also exports `Animated.FlatList`, which this screen uses so the
// CollapsingHeader can be scroll-driven from a VIRTUALIZED list — the
// Dashboard could use a plain `Animated.ScrollView` because its queue is
// capped at a handful of rows, whereas Orders pages at 50 and scrolls
// infinitely. Rendering the undefined export crashes inside nativewind's
// interop with "Cannot read properties of undefined (reading 'displayName')".
//
// Patched onto the existing stub rather than re-mocking the module
// (`react-native-reanimated/mock` re-enters the real source, which needs the
// native Worklets runtime and throws under jest) and rather than downgrading
// the screen to a plain FlatList with a JS-thread `onScroll` — the gap is in
// the test environment, not the app. `Animated.FlatList` is read per render,
// not at module load, so assigning it here is early enough. Promote to
// lib/test-support/ if a second animated list needs it.
(Animated as unknown as Record<string, unknown>).FlatList = FlatList;

function order(over: Partial<Order> = {}): Order {
  return {
    id: "o1",
    order_number: "1042",
    customer_email: "ana@example.com",
    customer_name: "Ana Ruiz",
    status: "pending",
    payment_status: "pending",
    fulfillment_status: "unfulfilled",
    grand_total: 189,
    refunded_amount: 0,
    currency_code: "AUD",
    placed_at: new Date(Date.now() - 12 * 60_000).toISOString(),
    ...over,
  } as unknown as Order;
}

const PENDING = order();
const CONFIRMED = order({ id: "o2", order_number: "1043", status: "confirmed", payment_status: "paid" });
const FULFILLED = order({ id: "o3", order_number: "1044", status: "fulfilled", payment_status: "paid" });
const CANCELLED = order({ id: "o4", order_number: "1045", status: "cancelled" });

beforeEach(() => {
  jest.clearAllMocks();
  mockListCalls.length = 0;
  mockOrders = [PENDING, CONFIRMED, FULFILLED, CANCELLED];
  mockPendingTotal = 5;
  mockIsError = false;
  mockIsLoading = false;
  mockShipments = {};
  mockPending.confirmOrder = false;
  mockPending.fulfillOrder = false;
  mockPending.cancelOrder = false;
  mockPending.refundOrder = false;
});

/** Opens the long-press menu on a given row. */
async function longPress(getByTestId: (id: string) => unknown, id: string) {
  await fireEvent(getByTestId(`order-row-${id}`) as never, "longPress");
}

describe("Orders — header", () => {
  it("titles the screen and carries the pending count in the right slot", async () => {
    const { getAllByText, getByTestId } = await render(<OrdersScreen />);
    // CollapsingHeader mounts both the expanded and the collapsed layer.
    expect(getAllByText("Inbox").length).toBeGreaterThan(0);
    expect(getByTestId("orders-pending-count")).toHaveTextContent("5 pending");
  });

  it("hides the count entirely when nothing is pending", async () => {
    mockPendingTotal = 0;
    const { queryByTestId } = await render(<OrdersScreen />);
    expect(queryByTestId("orders-pending-count")).toBeNull();
  });

  it("sources the count from its own status-pinned query, not the visible list", async () => {
    await render(<OrdersScreen />);
    expect(mockListCalls).toContainEqual({ status: "pending" });
  });

  // `CollapsingHeader` computes its container height from MAX_FONT_SCALE and
  // gives every line it draws itself a known allowance. A `rightSlot` is
  // outside that loop, so an uncapped, unbounded-line-count text slot is
  // measured against a box that was never sized for it — the primitive's
  // Dynamic Type contract broken from the caller's side. Asserted here
  // because the Gate-A run that would have caught it only ever exercised the
  // Dashboard's fixed 40pt monogram slot.
  it("honours the header's Dynamic Type contract in the slot it fills", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    const count = getByTestId("orders-pending-count");
    expect(count.props.maxFontSizeMultiplier).toBe(MAX_FONT_SCALE);
    expect(count.props.numberOfLines).toBe(1);
  });
});

describe("Orders — filters", () => {
  const LABELS = ["All", "Pending", "Confirmed", "Completed", "Cancelled"];

  // Scoped to the chip testIDs, not `getByText`: "Pending" and "Cancelled"
  // are also order-status badge copy in the rows below.
  it("renders the filter set as pill chips", async () => {
    const { getByTestId, getByText } = await render(<OrdersScreen />);
    const keys = ["all", "pending", "confirmed", "completed", "cancelled"];
    for (const key of keys) expect(getByTestId(`filter-chip-${key}`)).toBeTruthy();
    expect(getByText("All")).toBeTruthy();
    expect(getByText("Completed")).toBeTruthy();
    expect(LABELS).toHaveLength(keys.length);
  });

  it("refetches under the new status when a chip is tapped", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    mockListCalls.length = 0;
    await fireEvent.press(getByTestId("filter-chip-confirmed-target"));
    expect(mockListCalls).toContainEqual({ status: "confirmed" });
  });

  it("maps Completed onto the real 'fulfilled' status", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    mockListCalls.length = 0;
    await fireEvent.press(getByTestId("filter-chip-completed-target"));
    expect(mockListCalls).toContainEqual({ status: "fulfilled" });
  });

  it("fires the selection haptic on a filter change", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("filter-chip-confirmed-target"));
    expect(adminHaptics.selectionChanged).toHaveBeenCalled();
  });

  // The hard-won constraint: the backend matches status EXACTLY
  // (orders.go:170 `status = ?`), so a comma-joined "pending,confirmed"
  // silently matches NOTHING. One real status per chip, forever.
  it("never sends a comma-joined status", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    for (const key of ["all", "pending", "confirmed", "completed", "cancelled"]) {
      await fireEvent.press(getByTestId(`filter-chip-${key}-target`));
    }
    for (const call of mockListCalls) {
      expect(call.status ?? "").not.toContain(",");
    }
  });
});

// Search is PINNED — visible at rest, outside the list. It briefly lived
// inside the scroll content with the list parked past it; on device that
// left it with no affordance of any kind and it was undiscoverable. These
// pin the revert so nobody re-hides it by reintroducing either half of the
// mechanism (a list header, or a non-zero contentOffset).
describe("Orders — the search field is pinned", () => {
  it("renders the search field", async () => {
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    expect(getByTestId("orders-search-block")).toBeTruthy();
    expect(getByLabelText("Search orders")).toBeTruthy();
  });

  it("does not park the list past a hidden search field", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    const list = getByTestId("orders-list");
    // Either absent, or explicitly at the top — never a positive y, which is
    // what scrolled the field out of view.
    expect(list.props.contentOffset?.y ?? 0).toBe(0);
  });

  it("keeps the field out of the list, so scrolling can never take it away", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    expect(getByTestId("orders-list").props.ListHeaderComponent).toBeFalsy();
  });

  // The field is visible on a list WITH rows and on an empty one alike. The
  // old behaviour differed between the two: `flexGrow: 1` made an empty
  // list's content exactly viewport height, so the contentOffset could not
  // be honoured and the field showed at rest only when there was nothing to
  // search — the screen was inconsistent with itself.
  it("shows the field on an empty store too", async () => {
    mockOrders = [];
    const { getByTestId, getByText } = await render(<OrdersScreen />);
    expect(getByTestId("orders-search-block")).toBeTruthy();
    expect(getByText("No orders found")).toBeTruthy();
  });

  it("reads the scroll offset straight through, with no rebase to cancel", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    // A rebase (`contentOffset.y - SEARCH_BLOCK_HEIGHT`) only ever existed
    // to undo the park. Both go together; neither should come back alone.
    expect(getByTestId("orders-list").props.onScroll).toBeTruthy();
    expect(getByTestId("orders-list").props.contentOffset?.y ?? 0).toBe(0);
  });
});

describe("Orders — rows", () => {
  it("renders a row per order", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    for (const o of [PENDING, CONFIRMED, FULFILLED, CANCELLED]) {
      expect(getByTestId(`order-row-${o.id}`)).toBeTruthy();
    }
  });

  it("opens the order on tap", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("order-row-o1"));
    expect(mockPush).toHaveBeenCalledWith("/(tabs)/orders/o1");
  });
});

describe("Orders — swipe actions", () => {
  it("Approve on a pending order confirms it (there is no approve endpoint)", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    expect(mockConfirmOrder).toHaveBeenCalledTimes(1);
    expect(mockConfirmOrder.mock.calls[0][0]).toMatchObject({ id: "o1" });
  });

  // Confirming an already-confirmed order is a guaranteed 409, and this app
  // has no undo. The leading edge is empty rather than armed with a mistake.
  it("offers no Approve on an order that is already confirmed", async () => {
    const { queryByTestId } = await render(<OrdersScreen />);
    expect(queryByTestId("swipe-o2-action-approve")).toBeNull();
  });

  it("offers Cancel while an order can still be cancelled", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    expect(getByTestId("swipe-o1-action-cancel")).toBeTruthy();
    expect(getByTestId("swipe-o2-action-cancel")).toBeTruthy();
  });

  it("offers no swipe at all on a terminal order", async () => {
    const { queryByTestId } = await render(<OrdersScreen />);
    expect(queryByTestId("swipe-o3-action-cancel")).toBeNull();
    expect(queryByTestId("swipe-o3-action-approve")).toBeNull();
    expect(queryByTestId("swipe-o4-action-cancel")).toBeNull();
  });

  // `ordersApi.cancel(id, reason)` has a REQUIRED reason — omitting it is an
  // unconditional 400. The revealed Cancel opens the sheet, exactly as the
  // order detail screen does.
  it("Cancel opens the reason sheet instead of firing the mutation", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    expect(mockCancelOrder).not.toHaveBeenCalled();
  });

  it("submits the reason from the sheet to the cancel mutation", async () => {
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    await fireEvent.changeText(getByLabelText("Cancellation reason"), "Out of stock");
    await fireEvent.press(getByLabelText("Cancel order"));
    expect(mockCancelOrder).toHaveBeenCalledTimes(1);
    expect(mockCancelOrder.mock.calls[0][0]).toEqual({ id: "o1", reason: "Out of stock" });
  });

  it("never opts any action into full-swipe auto-fire (this app has no undo)", async () => {
    const { container: unsafeContainer } = await render(<OrdersScreen />);
    assertNoAutoFire(composite(unsafeContainer));
  });
});

// WHICH SIDE and WHICH COLOUR, not just "the action exists" — the full
// rationale now lives with the shared assertion in
// `test-utils/swipe-convention.tsx`, which this screen and the Dashboard
// both call. What stays HERE is the part the helper deliberately does not
// cover: the positive, screen-specific facts about Orders' own two actions,
// including the paint assertion that catches a tone→colour drift.
describe("Orders — the swipe convention", () => {
  it("puts Approve on the LEADING edge (drag right) in the accent tone", async () => {
    const { container: unsafeContainer } = await render(<OrdersScreen />);
    const row = swipeRow(composite(unsafeContainer), "swipe-o1")?.props as RowActions;
    expect(row.leadingActions).toHaveLength(1);
    expect(row.leadingActions?.[0]).toMatchObject({
      key: "approve",
      tone: CONSTRUCTIVE_TONE,
    });
  });

  it("puts Cancel on the TRAILING edge (drag left) in the danger tone", async () => {
    const { container: unsafeContainer } = await render(<OrdersScreen />);
    const row = swipeRow(composite(unsafeContainer), "swipe-o1")?.props as RowActions;
    expect(row.trailingActions).toHaveLength(1);
    expect(row.trailingActions?.[0]).toMatchObject({
      key: "cancel",
      tone: DESTRUCTIVE_TONE,
    });
  });

  // The invariant stated as an invariant, over every row rather than one:
  // nothing destructive may ever be reachable by the constructive gesture.
  // Shared with every other list screen — see test-utils/swipe-convention.
  it("never puts a destructive action on the leading edge, on any row", async () => {
    const { container: unsafeContainer } = await render(<OrdersScreen />);
    assertSwipeConvention(composite(unsafeContainer));
  });

  // Tone → paint, so a tone swap is caught at the pixel and not only at the
  // prop. Moss is the screen's ONE accent and it is spent here; the active
  // filter chip is deliberately ink (see filter-chips.test.tsx).
  it("paints Approve moss and Cancel danger", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    const approve = StyleSheet.flatten(getByTestId("swipe-o1-action-approve").props.style);
    const cancel = StyleSheet.flatten(getByTestId("swipe-o1-action-cancel").props.style);
    expect(approve.backgroundColor).toBe(theme.colors.accent);
    expect(cancel.backgroundColor).toBe(theme.colors.danger);
    expect(approve.backgroundColor).not.toBe(cancel.backgroundColor);
  });
});

describe("Orders — no optimistic hide", () => {
  // Unlike the Dashboard, this list is the authority on its own contents:
  // `useOrders` is keyed ["orders","list",…] and every order mutation
  // invalidates the ["orders"] prefix, so the refetch removes (or re-badges)
  // the row by itself. Hiding it locally would only re-introduce the
  // watermark problem the Dashboard needed four rounds to get right.
  it("leaves the row on screen after Approve — the refetch is the authority", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    expect(getByTestId("order-row-o1")).toBeTruthy();
  });

  // Without a hide, the row stays swipeable — so the in-flight window is
  // closed by DISABLING the gesture, not by faking the result. This keys on
  // the mutation lifecycle only ("stop blocking the control"), never on
  // "fresh data arrived".
  it("disables that row's swipe while its own mutation is in flight", async () => {
    const { getByTestId, rerender, container: unsafeContainer } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    mockPending.confirmOrder = true;
    await rerender(<OrdersScreen />);

    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).toBe(false);
    // Only the row being acted on — the rest of the list stays live.
    expect(swipeRow(composite(unsafeContainer), "swipe-o2")?.props.enabled).not.toBe(false);
  });

  it("re-enables the row once the mutation settles", async () => {
    const { getByTestId, rerender, container: unsafeContainer } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await act(() => (mockConfirmOrder.mock.calls[0][1].onSuccess as () => void)());
    await rerender(<OrdersScreen />);

    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).not.toBe(false);
  });

  // The guard is per ROW, and triage is a queue: a merchant fires the next
  // row long before the previous one's request comes back. Held in a single
  // slot, the second action overwrote the first's guard, and the FIRST
  // order's `onSuccess` then cleared the slot outright — re-arming the
  // second row while its own request was still open, which is exactly the
  // double-fire the guard exists to prevent.
  it("guards two in-flight rows at once", async () => {
    const { getByTestId, container: unsafeContainer } = await render(<OrdersScreen />);

    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await longPress(getByTestId, "o2");
    await fireEvent.press(getByTestId("action-sheet-item-fulfil"));

    expect(mockConfirmOrder).toHaveBeenCalledTimes(1);
    expect(mockFulfillOrder).toHaveBeenCalledTimes(1);
    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).toBe(false);
    expect(swipeRow(composite(unsafeContainer), "swipe-o2")?.props.enabled).toBe(false);
  });

  it("releases only the row that settled, leaving the other still guarded", async () => {
    const { getByTestId, container: unsafeContainer } = await render(<OrdersScreen />);

    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await longPress(getByTestId, "o2");
    await fireEvent.press(getByTestId("action-sheet-item-fulfil"));

    await act(() => (mockConfirmOrder.mock.calls[0][1].onSuccess as () => void)());

    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).not.toBe(false);
    expect(swipeRow(composite(unsafeContainer), "swipe-o2")?.props.enabled).toBe(false);
  });

  // The swipe guard alone left a SECOND, ungated route onto an in-flight
  // row: the long-press menu, whose Fulfil fires a mutation directly. Today's
  // blast radius is small (the backend's CanTransitionTo rejects the second
  // call and `fulfilled` is terminal) — but this row is the template
  // increment 3's long-press menus copy, and Archive / Delete / Disable are
  // not idempotent the same way. Both routes onto a row must read the same
  // guard.
  it("suppresses the long-press menu on a row whose own mutation is in flight", async () => {
    const { getByTestId, queryByTestId } = await render(<OrdersScreen />);

    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    expect(mockConfirmOrder).toHaveBeenCalledTimes(1);

    // The gesture no longer resolves to a handler, so no sheet opens and
    // there is no second Fulfil to press.
    await longPress(getByTestId, "o1");
    expect(queryByTestId("action-sheet-item-fulfil")).toBeNull();
    expect(mockFulfillOrder).not.toHaveBeenCalled();

    // A DIFFERENT row is untouched — the guard is per row, like the swipe's.
    await longPress(getByTestId, "o2");
    expect(getByTestId("action-sheet-item-fulfil")).toBeTruthy();
  });

  it("restores the long-press menu once that row's mutation settles", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await act(() => (mockConfirmOrder.mock.calls[0][1].onSuccess as () => void)());

    await longPress(getByTestId, "o1");
    expect(getByTestId("action-sheet-item-fulfil")).toBeTruthy();
  });

  it("releases a row on failure too, so a failed action is retryable", async () => {
    const { getByTestId, container: unsafeContainer } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).toBe(false);

    await act(() => (mockConfirmOrder.mock.calls[0][1].onError as (e: Error) => void)(new Error("500")));
    expect(swipeRow(composite(unsafeContainer), "swipe-o1")?.props.enabled).not.toBe(false);
  });

  it("fires the success and failure haptics", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await act(() => (mockConfirmOrder.mock.calls[0][1].onSuccess as () => void)());
    expect(adminHaptics.actionSucceeded).toHaveBeenCalled();

    await fireEvent.press(getByTestId("swipe-o1-action-approve"));
    await act(() => (mockConfirmOrder.mock.calls[1][1].onError as (e: Error) => void)(new Error("x")));
    expect(adminHaptics.actionFailed).toHaveBeenCalled();
  });
});

describe("Orders — long-press menu", () => {
  it("opens on long press with all four actions", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o1");
    for (const key of ["fulfil", "email-label", "refund", "cancel"]) {
      expect(getByTestId(`action-sheet-item-${key}`)).toBeTruthy();
    }
  });

  // Fulfil is the ONE action in the menu that fires a mutation directly —
  // it needs no extra input. The other three open their existing sheets.
  it("Fulfil fires the fulfil mutation directly on a confirmed order", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o2");
    await fireEvent.press(getByTestId("action-sheet-item-fulfil"));
    expect(mockFulfillOrder).toHaveBeenCalledTimes(1);
    expect(mockFulfillOrder.mock.calls[0][0]).toBe("o2");
  });

  it("disables Fulfil on an order that is not yet confirmed", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o1");
    await fireEvent.press(getByTestId("action-sheet-item-fulfil"));
    expect(mockFulfillOrder).not.toHaveBeenCalled();
  });

  // NB: the shared gorhom mock renders a sheet's children unconditionally,
  // so "the amount field is on screen" is true whether or not the sheet was
  // ever presented and proves nothing. These assert on what the sheet's
  // submit actually reaches instead.
  it("Refund opens the refund sheet rather than firing a bare mutation", async () => {
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o2");
    await fireEvent.press(getByTestId("action-sheet-item-refund"));
    expect(mockRefundOrder).not.toHaveBeenCalled();

    await fireEvent.press(getByLabelText("Issue refund"));
    expect(mockRefundOrder).toHaveBeenCalledTimes(1);
    expect(mockRefundOrder.mock.calls[0][0]).toMatchObject({ id: "o2" });
  });

  it("disables Refund on an unpaid order", async () => {
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o1");
    expect(getByTestId("action-sheet-item-refund").props.accessibilityState.disabled).toBe(true);

    await fireEvent.press(getByTestId("action-sheet-item-refund"));
    // No target was armed, so even driving the always-mounted sheet's submit
    // reaches nothing.
    await fireEvent.press(getByLabelText("Issue refund"));
    expect(mockRefundOrder).not.toHaveBeenCalled();
  });

  it("Cancel opens the reason sheet rather than firing a bare mutation", async () => {
    const { getByTestId, getByLabelText, getAllByLabelText } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o1");
    await fireEvent.press(getByTestId("action-sheet-item-cancel"));
    expect(mockCancelOrder).not.toHaveBeenCalled();

    // Two controls answer to "Cancel order" once the menu is open: the menu
    // ITEM and the reason sheet's SUBMIT. Only one is reachable at a time in
    // the real app (the sheet is modal), but the shared gorhom mock mounts
    // sheet children unconditionally, so the submit is picked out by
    // excluding the menu item's testID rather than by position.
    await fireEvent.changeText(getByLabelText("Cancellation reason"), "Duplicate");
    const submit = getAllByLabelText("Cancel order").find(
      (node) => node.props.testID !== "action-sheet-item-cancel",
    );
    await fireEvent.press(submit as never);
    expect(mockCancelOrder.mock.calls[0][0]).toEqual({ id: "o1", reason: "Duplicate" });
  });

  // "Email label" emails a label that belongs to a SHIPMENT — an id the
  // orders LIST payload does not carry. It is fetched lazily for the
  // long-pressed order only, and the item stays disabled until one exists.
  it("fetches the shipment only for the long-pressed order", async () => {
    const { getByTestId } = await render(<OrdersScreen />);
    expect(mockUseShipment).toHaveBeenCalledWith("", false);
    mockUseShipment.mockClear();
    await longPress(getByTestId, "o2");
    expect(mockUseShipment).toHaveBeenCalledWith("o2", true);
  });

  it("disables Email label when the order has no shipment", async () => {
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o2");
    expect(getByTestId("action-sheet-item-email-label").props.accessibilityState.disabled).toBe(
      true,
    );

    await fireEvent.press(getByTestId("action-sheet-item-email-label"));
    await fireEvent.changeText(getByLabelText("Recipient email"), "warehouse@example.com");
    await fireEvent.press(getByLabelText("Send label"));
    expect(mockEmailLabel).not.toHaveBeenCalled();
  });

  it("emails the label for the shipment once one exists", async () => {
    mockShipments = { o2: { id: "sh1", provider: "delhivery" } };
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await longPress(getByTestId, "o2");
    await fireEvent.press(getByTestId("action-sheet-item-email-label"));
    await fireEvent.changeText(getByLabelText("Recipient email"), "warehouse@example.com");
    await fireEvent.press(getByLabelText("Send label"));
    expect(mockEmailLabel).toHaveBeenCalledTimes(1);
    expect(mockEmailLabel.mock.calls[0][0]).toMatchObject({
      orderId: "o2",
      shipmentId: "sh1",
      recipient: "warehouse@example.com",
    });
  });
});

// The lazy shipment probe drives IRREVERSIBLE copy, so "which order is it
// pointed at" is a correctness property, not a performance one.
//
// A full refund also cancels or returns the shipment at the carrier. The
// refund sheet says so — but only if it is told the order has a shipment,
// and the probe key was built from the menu order and the cancel target
// only. Tapping Refund dismisses the menu, which cleared the menu order, so
// by the time the sheet rendered the probe was disabled and the warning
// silently did not render: a merchant refunding a shipped order in full was
// never told, on a screen with no undo.
//
// The mirror-image failure is a target that is never released: neither sheet
// could report its own dismissal, so backing out of a cancel left that order
// pinned for the life of the screen — and it is ALSO what intermittently
// masked the bug above, since a stale cancel target kept the probe alive and
// made the warning appear on orders it had no business describing.
describe("Orders — the shipment probe follows the open sheet", () => {
  const CARRIER_WARNING =
    "A full refund will also cancel or return this shipment with the carrier.";
  const SHIPMENT = { id: "sh1", provider: "delhivery" };

  /** Long-presses an order and taps Refund — the path that clears the menu. */
  async function openRefundFromMenu(getByTestId: (id: string) => unknown, id: string) {
    await longPress(getByTestId, id);
    await fireEvent.press(getByTestId(`action-sheet-item-refund`) as never);
  }

  it("warns that a full refund cancels the carrier shipment", async () => {
    mockShipments = { o2: SHIPMENT };
    const { getByTestId, getByText } = await render(<OrdersScreen />);
    await openRefundFromMenu(getByTestId, "o2");
    expect(getByText(CARRIER_WARNING)).toBeTruthy();
  });

  it("keeps probing the refunded order after the menu that opened it closes", async () => {
    mockShipments = { o2: SHIPMENT };
    const { getByTestId } = await render(<OrdersScreen />);
    await openRefundFromMenu(getByTestId, "o2");
    // Not "was o2 ever probed" — the menu probed it too. The LAST call is
    // the one the sheet renders against.
    expect(mockUseShipment.mock.calls.at(-1)).toEqual(["o2", true]);
  });

  it("says nothing about a carrier when the order never shipped", async () => {
    mockShipments = {};
    const { getByTestId, queryByText } = await render(<OrdersScreen />);
    await openRefundFromMenu(getByTestId, "o2");
    expect(queryByText(CARRIER_WARNING)).toBeNull();
  });

  it("names the carrier on the cancel sheet for a shipped order", async () => {
    mockShipments = { o1: SHIPMENT };
    const { getByTestId, getByText } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    expect(getByText(/The Delhivery shipment will also be cancelled\./)).toBeTruthy();
  });

  it("releases the cancel target when the sheet is dismissed without submitting", async () => {
    mockShipments = { o1: SHIPMENT };
    const { getByTestId, getByLabelText } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    await fireEvent.press(getByLabelText("Keep order"));
    expect(mockCancelOrder).not.toHaveBeenCalled();
    expect(mockUseShipment.mock.calls.at(-1)).toEqual(["", false]);
  });

  // The exact sequence the reviewer reproduced: order A shipped, order B
  // not. Back out of A's cancel sheet, then refund B — B's sheet must not
  // inherit A's carrier warning.
  it("does not carry a dismissed cancel target's shipment into another order's refund", async () => {
    mockShipments = { o1: SHIPMENT };
    const { getByTestId, getByLabelText, queryByText } = await render(<OrdersScreen />);

    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    await fireEvent.press(getByLabelText("Keep order"));

    await openRefundFromMenu(getByTestId, "o2");
    expect(queryByText(CARRIER_WARNING)).toBeNull();
  });

  it("releases the refund target when the refund sheet is dismissed without submitting", async () => {
    mockShipments = { o2: SHIPMENT };
    const { getByTestId, queryByText } = await render(<OrdersScreen />);

    await openRefundFromMenu(getByTestId, "o2");
    expect(queryByText(CARRIER_WARNING)).toBeTruthy();

    await fireEvent.press(getByTestId("refund-sheet-dismiss"));
    expect(mockRefundOrder).not.toHaveBeenCalled();
    expect(queryByText(CARRIER_WARNING)).toBeNull();
    expect(mockUseShipment.mock.calls.at(-1)).toEqual(["", false]);
  });

  // Still lazy: nothing is probed while a merchant is only scrolling.
  it("probes nothing until a merchant asks for an action", async () => {
    mockShipments = { o1: SHIPMENT, o2: SHIPMENT };
    await render(<OrdersScreen />);
    for (const call of mockUseShipment.mock.calls) expect(call).toEqual(["", false]);
  });
});

describe("Orders — the cancel error does not leak between orders", () => {
  const ERROR_COPY = "Couldn't cancel this order. Try again.";

  it("shows no error on first open, despite a sticky mutation error", async () => {
    const { getByTestId, queryByText } = await render(<OrdersScreen />);
    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    expect(queryByText(ERROR_COPY)).toBeNull();
  });

  it("clears the error when the sheet is re-opened for a DIFFERENT order", async () => {
    const { getByTestId, getByLabelText, getByText, queryByText } = await render(<OrdersScreen />);

    await fireEvent.press(getByTestId("swipe-o1-action-cancel"));
    await fireEvent.changeText(getByLabelText("Cancellation reason"), "Out of stock");
    await fireEvent.press(getByLabelText("Cancel order"));
    await act(() => (mockCancelOrder.mock.calls[0][1].onError as (e: Error) => void)(new Error("500")));
    expect(getByText(ERROR_COPY)).toBeTruthy();

    await fireEvent.press(getByTestId("swipe-o2-action-cancel"));
    expect(queryByText(ERROR_COPY)).toBeNull();
  });
});

describe("Orders — load and failure states", () => {
  it("offers a retry when the list fails outright", async () => {
    mockIsError = true;
    mockOrders = [];
    const { getByText } = await render(<OrdersScreen />);
    await fireEvent.press(getByText("Try again"));
    expect(mockRefetch).toHaveBeenCalled();
  });

  it("shows the empty state when there are no orders", async () => {
    mockOrders = [];
    const { getByText } = await render(<OrdersScreen />);
    expect(getByText("No orders found")).toBeTruthy();
  });
});

/**
 * Task 14 retrofit — a failed approve/fulfil is EXPLAINED.
 *
 * Orders shipped the silence this task removes: `settleCallbacks` fired
 * `actionFailed()` and nothing else, so a merchant whose approve was refused
 * saw the row come back looking exactly as it had. Every fixture below drives
 * `onError` — the success path proves nothing about this surface.
 */
describe("Orders — surfacing a failed action", () => {
  function apiError(status: number, code: string, message: string): Error {
    const err = new Error(message) as Error & { status: number; code: string };
    err.name = "ApiError";
    err.status = status;
    err.code = code;
    return err;
  }

  async function failApprove(root: Awaited<ReturnType<typeof render>>, error: unknown) {
    await fireEvent.press(root.getByTestId("swipe-o1-action-approve"));
    await act(() => (mockConfirmOrder.mock.calls.at(-1)?.[1].onError as (e: unknown) => void)(error));
  }

  it("says nothing until something fails", async () => {
    const root = await render(<OrdersScreen />);
    await fireEvent.press(root.getByTestId("swipe-o1-action-approve"));
    expect(root.queryByTestId("action-failure-notice")).toBeNull();
  });

  it("names the action, and prefers the server's own reason", async () => {
    const root = await render(<OrdersScreen />);
    await failApprove(root, apiError(409, "invalid_transition", "cannot transition from cancelled to confirmed"));
    expect(root.getByTestId("action-failure-title")).toHaveTextContent("Couldn't approve this order");
    expect(root.getByTestId("action-failure-detail")).toHaveTextContent(
      /cannot transition from cancelled to confirmed/,
    );
  });

  it("tells a dead network apart from a refusal", async () => {
    const root = await render(<OrdersScreen />);
    await failApprove(root, new TypeError("Network request failed"));
    expect(root.getByTestId("action-failure-detail")).toHaveTextContent(/reach the server/i);
  });

  it("keeps two failures down to one message", async () => {
    const root = await render(<OrdersScreen />);
    await failApprove(root, new Error("x"));
    await failApprove(root, new Error("x"));
    expect(root.getAllByTestId("action-failure-notice")).toHaveLength(1);
  });

  it("clears itself on dismiss", async () => {
    const root = await render(<OrdersScreen />);
    await failApprove(root, new Error("x"));
    await fireEvent.press(root.getByTestId("action-failure-dismiss"));
    expect(root.queryByTestId("action-failure-notice")).toBeNull();
  });

  // Cancel and Refund keep their own inline sheet errors, which sit beside
  // the input the merchant typed. Raising the floating strip as well would
  // report the same failure twice, once behind an open sheet.
  it("leaves the cancel sheet's inline error to the sheet", async () => {
    const root = await render(<OrdersScreen />);
    await fireEvent.press(root.getByTestId("swipe-o1-action-cancel"));
    await fireEvent.changeText(root.getByLabelText("Cancellation reason"), "Out of stock");
    await fireEvent.press(root.getByLabelText("Cancel order"));
    await act(() => (mockCancelOrder.mock.calls.at(-1)?.[1].onError as () => void)());
    expect(root.queryByTestId("action-failure-notice")).toBeNull();
  });
});
