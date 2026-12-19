// The reason collector for the ONE state-changing action Customers has.
//
// `BlockCustomerRequest.Reason` is `binding:"required"` server-side, so an
// empty reason is an unconditional 400 — and a 400 the merchant could have
// been shown inline is a failure of the client, not of the API. The submit
// gate below is therefore a contract test, not a nicety.
//
// The other two contracts pinned here are the ones that were WRONG in the
// version of this sheet that shipped with the customer detail screen:
//
//  1. it dismissed itself on submit, so a failed block closed the sheet and
//     threw away the typed reason with nothing said;
//  2. it had no `onDismiss`, so a parent had no way to learn that a merchant
//     backed out — which is exactly the stale-target bug Orders shipped.
jest.mock("lucide-react-native", () => new Proxy({}, { get: () => () => null }));

jest.mock("react-native-safe-area-context", () => {
  const mock = require("react-native-safe-area-context/jest/mock");
  return { __esModule: true, ...mock.default };
});

import { createRef, type ComponentProps } from "react";
import { act, fireEvent, render } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { BottomSheetScrollView } from "@gorhom/bottom-sheet";
import {
  BlockReasonSheet,
  type BlockReasonSheetHandle,
} from "@/components/customers/BlockReasonSheet";
import { theme } from "@/lib/theme";
import { composite } from "../test-utils/composite";

type SheetProps = ComponentProps<typeof BlockReasonSheet>;

async function renderSheet(over: Partial<SheetProps> = {}) {
  const onSubmit = jest.fn();
  const onDismiss = jest.fn();
  const ref = createRef<BlockReasonSheetHandle>();
  const utils = await render(
    <BlockReasonSheet
      ref={ref}
      customerLabel="Ada Lovelace"
      onSubmit={onSubmit}
      isSubmitting={false}
      error={null}
      onDismiss={onDismiss}
      {...over}
    />,
  );
  return { ...utils, onSubmit, onDismiss, ref };
}

describe("BlockReasonSheet", () => {
  it("keeps submit disabled while the reason is empty", async () => {
    const { getByLabelText, onSubmit } = await renderSheet();
    const submit = getByLabelText("Block customer");
    expect(submit.props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(submit);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  // `strings.TrimSpace` is not what `binding:"required"` does — a reason of
  // "   " passes Go's required check and stores three spaces as the record of
  // WHY a customer was blocked. Treated as empty here instead.
  it("treats a whitespace-only reason as empty", async () => {
    const { getByLabelText, onSubmit } = await renderSheet();
    await fireEvent.changeText(getByLabelText("Block reason"), "   ");
    const submit = getByLabelText("Block customer");
    expect(submit.props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(submit);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("passes the trimmed reason to onSubmit", async () => {
    const { getByLabelText, onSubmit } = await renderSheet();
    await fireEvent.changeText(getByLabelText("Block reason"), "  Repeated chargebacks  ");
    await fireEvent.press(getByLabelText("Block customer"));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith("Repeated chargebacks");
  });

  // The parent dismisses once ITS mutation resolves. A sheet that closes on
  // submit has already discarded the typed reason by the time the request
  // fails, which is the whole reason `error` exists.
  it("does not dismiss itself on submit", async () => {
    const { getByLabelText, onDismiss } = await renderSheet();
    await fireEvent.changeText(getByLabelText("Block reason"), "Fraud");
    await fireEvent.press(getByLabelText("Block customer"));
    expect(onDismiss).not.toHaveBeenCalled();
    // Still open and still holding the reason, so a retry costs no retyping.
    expect(getByLabelText("Block reason").props.value).toBe("Fraud");
  });

  it("renders the error it is GIVEN", async () => {
    const { getByText } = await renderSheet({ error: "Couldn't block this customer. Try again." });
    expect(getByText("Couldn't block this customer. Try again.")).toBeTruthy();
  });

  // The sheet has no access to a mutation and must never grow one: react-query
  // never resets a mutation error, so a sheet bound to `mutation.error` greets
  // the merchant with the LAST customer's failure on the next customer.
  it("shows nothing when the error prop is null", async () => {
    const { queryByText } = await renderSheet({ error: null });
    expect(queryByText(/Try again/)).toBeNull();
  });

  it("clears the typed reason on every present()", async () => {
    const { ref, getByLabelText } = await renderSheet();
    await fireEvent.changeText(getByLabelText("Block reason"), "leftover");
    await act(() => ref.current?.present());
    expect(getByLabelText("Block reason").props.value).toBe("");
  });

  it("fires onDismiss when the merchant backs out", async () => {
    const { getByLabelText, onDismiss } = await renderSheet();
    await fireEvent.press(getByLabelText("Cancel"));
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it("fires onDismiss when the parent dismisses it imperatively", async () => {
    const { ref, onDismiss } = await renderSheet();
    await act(() => ref.current?.dismiss());
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  /**
   * The identity is a LINE OF ITS OWN, clamped to one line and allowed to
   * shrink — not a name interpolated into a sentence.
   *
   * A customer with no name is identified by their email, and an email is a
   * single indivisible token: wrapped inside running copy,
   * `mahesh.sangawar@gmail.com` breaks as `mahesh.sangawar@gmai` / `l.com`,
   * which reads as if the address ended at the line break. That exact break
   * is what the customer detail screen had to fix once already.
   */
  it("names the customer on one unbreakable line", async () => {
    const { getByTestId } = await renderSheet({ customerLabel: "mahesh.sangawar@gmail.com" });
    const line = getByTestId("block-sheet-customer");
    expect(line).toHaveTextContent("mahesh.sangawar@gmail.com");
    expect(line.props.numberOfLines).toBe(1);
    expect(line.props.adjustsFontSizeToFit).toBe(true);
  });

  it("omits the identity line entirely when no customer is armed", async () => {
    const { queryByTestId } = await renderSheet({ customerLabel: undefined });
    expect(queryByTestId("block-sheet-customer")).toBeNull();
  });

  /**
   * Caught on device at `content_size accessibility-large`: the body copy
   * alone grew past the sheet's fixed `52%` snap point and BOTH buttons were
   * cut off by the sheet's own bounds, with no gesture that could reveal
   * them. A percentage snap point cannot track Dynamic Type; a scrolling body
   * inside the bounded sheet can.
   *
   * Asserted on the SCROLL CONTAINER, not on a screenshot: the clipping is
   * invisible above the fold and reappears the moment someone "simplifies"
   * this back to a plain `View`.
   */
  it("puts the body in a scroll container so the actions stay reachable at any text size", async () => {
    const { container: unsafeContainer } = await renderSheet();
    // By TYPE, not testID: the shared gorhom mock renders its scroll view as
    // a bare fragment, so there is no host node to query — but the element
    // and its props are still in the tree.
    const bodies = composite(unsafeContainer).findAllByType(BottomSheetScrollView);
    expect(bodies).toHaveLength(1);
    // The content container must not be flexed to the viewport — that is what
    // pinned the content to the sheet height in the first place.
    const style = StyleSheet.flatten(bodies[0].props.contentContainerStyle);
    expect(style?.flex).toBeUndefined();
    expect(style?.padding).toBe(theme.spacing.lg);
  });

  it("locks the field and the submit while the block is in flight", async () => {
    const { getByLabelText, rerender, onSubmit } = await renderSheet();
    await fireEvent.changeText(getByLabelText("Block reason"), "Fraud");
    await rerender(
      <BlockReasonSheet
        customerLabel="Ada Lovelace"
        onSubmit={onSubmit}
        isSubmitting
        error={null}
        onDismiss={() => {}}
      />,
    );
    expect(getByLabelText("Block reason").props.editable).toBe(false);
    const submit = getByLabelText("Block customer");
    expect(submit.props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(submit);
    expect(onSubmit).not.toHaveBeenCalled();
  });
});
