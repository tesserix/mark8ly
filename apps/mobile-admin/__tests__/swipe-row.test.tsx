// `react-native-gesture-handler` is globally mocked (see
// `__mocks__/react-native-gesture-handler.js`) with a `GestureDetector` that
// passes through its `gesture` prop via `__getLastGesture()`. That lets these
// tests invoke the same `onUpdate`/`onEnd` worklet bodies SwipeRow wires up
// to `Gesture.Pan()`, without driving a real drag (which RNTL/jest cannot
// do — there is no native Gesture Handler runtime under test).
import { act, fireEvent, render } from "@testing-library/react-native";
import { Text as RNText } from "react-native";
import * as GestureHandler from "react-native-gesture-handler";
import { SwipeRow, type SwipeAction } from "@/components/ui/SwipeRow";
import { MAX_FONT_SCALE } from "@/components/ui/Text";

// `__getLastGesture` is a test-only escape hatch the global mock
// (`__mocks__/react-native-gesture-handler.js`) adds — it isn't part of the
// real module's type surface, so it's read off the namespace import via a
// loose cast rather than a named import TypeScript would reject.
const __getLastGesture = (
  GestureHandler as unknown as {
    __getLastGesture: () => {
      handlers: {
        enabled?: boolean;
        // Recorded by the mock's chainable builder — see the axis-arbitration
        // suite at the bottom of this file for why SwipeRow sets these.
        activeOffsetX?: [number, number];
        failOffsetY?: [number, number];
        onUpdate: (event: { translationX: number }) => void;
        onEnd: (event: { translationX: number }) => void;
      };
    } | null;
  }
).__getLastGesture;

jest.mock("@repo/mobile-shared/haptics/feedback", () => ({
  adminHaptics: {
    swipeThreshold: jest.fn(() => Promise.resolve()),
  },
}));

import { adminHaptics } from "@repo/mobile-shared/haptics/feedback";

const ROW_WIDTH = 400;
// Reveal threshold is 40% of row width; full-swipe auto-fire threshold is
// 85% — deliberately far apart so "past reveal" and "past full swipe" are
// distinct, testable zones.
const PAST_THRESHOLD = ROW_WIDTH * 0.4 + 1;
const BELOW_THRESHOLD = ROW_WIDTH * 0.4 - 1;
const PAST_FULL_SWIPE = ROW_WIDTH * 0.85 + 1;
const ACTION_WIDTH = 84;

function action(overrides: Partial<SwipeAction> = {}): SwipeAction {
  return {
    key: "approve",
    label: "Approve",
    icon: <RNText>icon</RNText>,
    tone: "accent",
    onPress: jest.fn(),
    ...overrides,
  };
}

async function renderRow(props: Partial<React.ComponentProps<typeof SwipeRow>> = {}) {
  const utils = await render(
    <SwipeRow {...props}>
      <RNText>Row content</RNText>
    </SwipeRow>,
  );
  const rowNode = utils.getByTestId("swipe-row");
  // Establish the row's measured width before any gesture is driven — the
  // component reads it from a shared value written in `onLayout`, and the
  // 40% threshold is meaningless (always 0) until this fires.
  await act(() => {
    rowNode.props.onLayout({
      nativeEvent: { layout: { width: ROW_WIDTH, height: 64, x: 0, y: 0 } },
    });
  });
  const gesture = __getLastGesture();
  if (!gesture) {
    throw new Error("SwipeRow did not register a pan gesture");
  }
  return { ...utils, gesture };
}

beforeEach(() => {
  jest.clearAllMocks();
});

describe("SwipeRow", () => {
  it("settles OPEN on release past the reveal threshold, without firing anything", async () => {
    const trailing = action({ key: "cancel", label: "Cancel", tone: "danger" });
    const { gesture, getByTestId, rerender } = await renderRow({ trailingActions: [trailing] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: -PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: -PAST_THRESHOLD });
    });

    // Critical 2 (fixed): a full-40%-threshold release used to fire the
    // trailing action unconditionally. It must not — this is Cancel order /
    // Block customer / Reject review territory and this app has no undo.
    expect(trailing.onPress).not.toHaveBeenCalled();

    await rerender(
      <SwipeRow trailingActions={[trailing]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );
    const content = getByTestId("swipe-row-content");
    const transform = content.props.style.find(
      (s: Record<string, unknown> | null | undefined) => s && "transform" in s,
    );
    // Rests open wide enough to show the one trailing action (Critical 1 fix
    // — previously this always snapped back to 0, making revealed buttons
    // unreachable on release).
    expect(transform.transform[0].translateX).toBe(-ACTION_WIDTH * 1);
  });

  it("settles OPEN on the leading side too, without firing", async () => {
    const leading = action({ key: "approve", tone: "accent" });
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
  });

  it("derives the resting-open width from the action count, not a fixed fraction", async () => {
    // 2 actions * 84pt ACTION_WIDTH = 168pt, comfortably more than the 40%
    // reveal distance would be on a narrow row — the rest position must
    // still be exactly action-count-driven.
    const first = action({ key: "approve", tone: "accent" });
    const second = action({ key: "flag", label: "Flag", tone: "neutral" });
    const { gesture, getByTestId, rerender } = await renderRow({
      leadingActions: [first, second],
    });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });

    await rerender(
      <SwipeRow leadingActions={[first, second]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );
    const content = getByTestId("swipe-row-content");
    const transform = content.props.style.find(
      (s: Record<string, unknown> | null | undefined) => s && "transform" in s,
    );
    expect(transform.transform[0].translateX).toBe(ACTION_WIDTH * 2);
  });

  it("fires a revealed action's onPress on tap and closes the row afterward", async () => {
    const primary = action({ key: "approve", label: "Approve", tone: "accent" });
    const second = action({ key: "flag", label: "Flag", tone: "neutral" });
    const { gesture, getByTestId, rerender } = await renderRow({
      leadingActions: [primary, second],
    });

    // Open the row first — this is the only way the buttons are meant to be
    // reached in real one-handed use (Critical 1).
    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });
    await rerender(
      <SwipeRow leadingActions={[primary, second]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );

    await fireEvent.press(getByTestId("swipe-row-action-approve"));

    expect(primary.onPress).toHaveBeenCalledTimes(1);
    expect(second.onPress).not.toHaveBeenCalled();

    await rerender(
      <SwipeRow leadingActions={[primary, second]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );
    const content = getByTestId("swipe-row-content");
    const transform = content.props.style.find(
      (s: Record<string, unknown> | null | undefined) => s && "transform" in s,
    );
    expect(transform.transform[0].translateX).toBe(0);
  });

  it("a second action on the same side is independently reachable and fires", async () => {
    const primary = action({ key: "approve", label: "Approve", tone: "accent" });
    const second = action({ key: "flag", label: "Flag", tone: "neutral" });
    const { gesture, getByTestId, rerender } = await renderRow({
      leadingActions: [primary, second],
    });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });
    await rerender(
      <SwipeRow leadingActions={[primary, second]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );

    await fireEvent.press(getByTestId("swipe-row-action-flag"));

    expect(second.onPress).toHaveBeenCalledTimes(1);
    expect(primary.onPress).not.toHaveBeenCalled();
  });

  it("does not auto-fire on release past the reveal threshold but under the full-swipe threshold, even when opted in", async () => {
    const trailing = action({
      key: "archive",
      label: "Archive",
      tone: "neutral",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ trailingActions: [trailing] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: -PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: -PAST_THRESHOLD });
    });

    expect(trailing.onPress).not.toHaveBeenCalled();
  });

  it("auto-fires past the full-swipe threshold when the action opts in", async () => {
    const trailing = action({
      key: "archive",
      label: "Archive",
      tone: "neutral",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ trailingActions: [trailing] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: -PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: -PAST_FULL_SWIPE });
    });

    expect(trailing.onPress).toHaveBeenCalledTimes(1);
  });

  it("never auto-fires an action that didn't opt in, even past the full-swipe threshold", async () => {
    const trailing = action({ key: "cancel", label: "Cancel", tone: "danger" });
    const { gesture } = await renderRow({ trailingActions: [trailing] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: -PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: -PAST_FULL_SWIPE });
    });

    expect(trailing.onPress).not.toHaveBeenCalled();
  });

  it("hard-blocks auto-fire for tone: danger even when autoFireOnFullSwipe is set", async () => {
    const trailing = action({
      key: "cancel",
      label: "Cancel",
      tone: "danger",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ trailingActions: [trailing] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: -PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: -PAST_FULL_SWIPE });
    });

    expect(trailing.onPress).not.toHaveBeenCalled();
  });

  // --- leading-side auto-fire guard --------------------------------------
  //
  // The four tests below are the mirror image of the trailing-side ones
  // above. They exist because the leading branch's guard
  // (`autoFireOnFullSwipe` set AND tone !== "danger") had NO coverage at all:
  // replacing it with a bare `passedFullSwipe && !!primaryLeading` left all
  // 15 swipe-row tests and all 22 dashboard tests green, while permitting a
  // full right-swipe to fire `useConfirmOrder` with no tap and no undo.
  // Verified red→green by that exact mutation (see inc2-task-8-report.md).

  it("does not auto-fire the LEADING action past reveal but under the full-swipe threshold, even when opted in", async () => {
    const leading = action({
      key: "archive",
      label: "Archive",
      tone: "neutral",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
  });

  it("auto-fires the LEADING action past the full-swipe threshold when it opts in", async () => {
    const leading = action({
      key: "archive",
      label: "Archive",
      tone: "neutral",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: PAST_FULL_SWIPE });
    });

    expect(leading.onPress).toHaveBeenCalledTimes(1);
  });

  it("never auto-fires a LEADING action that didn't opt in, even past the full-swipe threshold", async () => {
    // This is the live Dashboard shape: Approve is a leading `accent` action
    // that never sets autoFireOnFullSwipe. A full right-swipe must NOT
    // confirm an order.
    const leading = action({ key: "approve", label: "Approve", tone: "accent" });
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: PAST_FULL_SWIPE });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
  });

  it("hard-blocks LEADING auto-fire for tone: danger even when autoFireOnFullSwipe is set", async () => {
    const leading = action({
      key: "destroy",
      label: "Destroy",
      tone: "danger",
      autoFireOnFullSwipe: true,
    });
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_FULL_SWIPE });
      gesture.handlers.onEnd({ translationX: PAST_FULL_SWIPE });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
  });

  it("does not fire the action on release below the threshold", async () => {
    const leading = action();
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: BELOW_THRESHOLD });
      gesture.handlers.onEnd({ translationX: BELOW_THRESHOLD });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
  });

  it("springs back to rest on release below the threshold", async () => {
    const leading = action();
    const { gesture, getByTestId, rerender } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: BELOW_THRESHOLD });
      gesture.handlers.onEnd({ translationX: BELOW_THRESHOLD });
    });

    await rerender(
      <SwipeRow leadingActions={[leading]}>
        <RNText>Row content</RNText>
      </SwipeRow>,
    );
    const content = getByTestId("swipe-row-content");
    const transform = content.props.style.find(
      (s: Record<string, unknown> | null | undefined) => s && "transform" in s,
    );
    expect(transform.transform[0].translateX).toBe(0);
  });

  it("fires the threshold haptic exactly once per crossing, not per frame", async () => {
    const leading = action();
    const { gesture } = await renderRow({ leadingActions: [leading] });

    await act(() => {
      // Below threshold — no crossing yet.
      gesture.handlers.onUpdate({ translationX: BELOW_THRESHOLD });
      // Crosses the threshold — fires once.
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      // Still past threshold on subsequent frames — must NOT re-fire.
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD + 10 });
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD + 20 });
    });
    expect(adminHaptics.swipeThreshold).toHaveBeenCalledTimes(1);

    await act(() => {
      // Drops back below threshold, then crosses again — a SECOND crossing.
      gesture.handlers.onUpdate({ translationX: BELOW_THRESHOLD });
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
    });
    expect(adminHaptics.swipeThreshold).toHaveBeenCalledTimes(2);
  });

  it("disables the gesture when enabled is false", async () => {
    const leading = action();
    const { gesture } = await renderRow({ leadingActions: [leading], enabled: false });

    await act(() => {
      gesture.handlers.onUpdate({ translationX: PAST_THRESHOLD });
      gesture.handlers.onEnd({ translationX: PAST_THRESHOLD });
    });

    expect(leading.onPress).not.toHaveBeenCalled();
    expect(adminHaptics.swipeThreshold).not.toHaveBeenCalled();
    expect(gesture.handlers.enabled).toBe(false);
  });
});

/**
 * Found on device (inc2 Task 8): dragging VERTICALLY anywhere on a queue row
 * scrolled nothing at all — the Dashboard, which is mostly swipeable rows,
 * could not be scrolled by dragging on its own list. An unconstrained
 * `Gesture.Pan()` activates on any direction, so it claimed every vertical
 * drag and starved the enclosing ScrollView.
 *
 * The pan must therefore declare its axis: activate only after a horizontal
 * movement, and FAIL outright on a vertical one so the scroll view wins.
 * Asserted on the gesture configuration because that IS the fix — RNTL has
 * no native gesture arena to observe the arbitration in.
 */
describe("SwipeRow — axis arbitration against a parent scroll view", () => {
  // The VALUES, not merely their presence. Asserting `toBeDefined()` let a
  // mutation to activeOffsetX 400 / failOffsetY 1 — a configuration in which
  // a horizontal swipe is effectively impossible and every drag becomes a
  // scroll — pass green. Both numbers are load-bearing UX, so both are
  // pinned here; changing either is a deliberate act that must update this
  // test and SwipeRow's own rationale comment together.
  it("activates the pan only after 12px of horizontal movement, symmetrically", async () => {
    const { gesture } = await renderRow({ leadingActions: [action()] });
    expect(gesture.handlers.activeOffsetX).toEqual([-12, 12]);
  });

  it("fails the pan after 8px of vertical movement so the scroll view keeps the gesture", async () => {
    const { gesture } = await renderRow({ leadingActions: [action()] });
    expect(gesture.handlers.failOffsetY).toEqual([-8, 8]);
  });

  it("keeps the vertical fail distance SHORTER than the horizontal activate distance", async () => {
    // The invariant behind the two numbers: an ambiguous diagonal drag must
    // resolve to a scroll, not to a row swipe that reveals a destructive
    // action. Invert the two and every diagonal opens a row instead.
    const { gesture } = await renderRow({ leadingActions: [action()] });
    const [, activateX] = gesture.handlers.activeOffsetX ?? [0, 0];
    const [, failY] = gesture.handlers.failOffsetY ?? [0, 0];
    expect(failY).toBeLessThan(activateX);
  });
});

// The action panel is a FIXED 84pt wide and exactly as tall as the row it
// belongs to — neither dimension grows with the merchant's text size. An
// uncapped, unbounded-line-count label therefore has nowhere to go: "Approve"
// (the longest label this app ships) broke onto a second line past ~1.87×
// and pushed the icon out of the panel. A shared primitive with a fixed-size
// box has to state its own cap; inheriting Text's app-wide 200% is not
// enough here.
describe("SwipeRow — the action label inside a fixed-width panel", () => {
  it("keeps every action label on one line, under a tighter cap than the app default", async () => {
    const { getByText } = await renderRow({
      // `icon: null` so the only Text nodes in each panel are the labels
      // themselves — the shared `action()` helper's placeholder icon is also
      // a Text.
      leadingActions: [
        action({ key: "approve", label: "Approve", tone: "accent", icon: null }),
      ],
      trailingActions: [
        action({ key: "cancel", label: "Cancel", tone: "danger", icon: null }),
      ],
    });

    for (const text of ["Approve", "Cancel"]) {
      const label = getByText(text);
      expect(label.props.numberOfLines).toBe(1);
      expect(label.props.maxFontSizeMultiplier).toBeLessThan(MAX_FONT_SCALE);
      expect(label.props.maxFontSizeMultiplier).toBeGreaterThan(1);
    }
  });
});
