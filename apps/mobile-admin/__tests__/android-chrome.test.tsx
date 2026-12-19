// Android-only chrome: card clipping, sheet bottom inset, handle height and
// the in-flow navigation bar's clearance. Each module reads Platform.OS at
// import time, so every case loads a fresh copy under the platform it tests,
// and the iOS case pins that iOS output did not move.
import { Platform, StyleSheet, Text } from "react-native";
import { render } from "@testing-library/react-native";

const ORIGINAL_OS = Platform.OS;
const BOTTOM_INSET = 24;

jest.mock("react-native-safe-area-context", () => ({
  useSafeAreaInsets: () => ({ top: 0, right: 0, bottom: 24, left: 0 }),
}));

function load<T>(os: "android" | "ios", path: string): T {
  Platform.OS = os;
  let mod: T | undefined;
  jest.isolateModules(() => {
    // The isolated registry gets its own react-native; set the OS on that copy.
    require("react-native").Platform.OS = os;
    mod = require(path) as T;
  });
  return mod as T;
}

afterEach(() => {
  Platform.OS = ORIGINAL_OS;
});

describe("Card", () => {
  type CardModule = typeof import("@/components/ui/Card");

  it("clips its rows to the rounded shape on Android", async () => {
    const { Card } = load<CardModule>("android", "@/components/ui/Card");
    const { toJSON } = await render(<Card padding={0}><Text>row</Text></Card>);
    const style = StyleSheet.flatten((toJSON() as unknown as { props: { style: object } }).props.style);
    expect(style).toMatchObject({ overflow: "hidden", borderRadius: 12 });
    expect(style).not.toHaveProperty("elevation");
  });

  it("stays unclipped on iOS", async () => {
    const { Card } = load<CardModule>("ios", "@/components/ui/Card");
    const { toJSON } = await render(<Card padding={0}><Text>row</Text></Card>);
    const style = StyleSheet.flatten((toJSON() as unknown as { props: { style: object } }).props.style);
    expect(style).not.toHaveProperty("overflow");
  });
});

describe("SheetNavSpacer", () => {
  type SpacerModule = typeof import("@/components/ui/SheetNavSpacer");

  it("reserves the navigation bar's height on Android", async () => {
    const { SheetNavSpacer } = load<SpacerModule>("android", "@/components/ui/SheetNavSpacer");
    const view = await render(<SheetNavSpacer />);
    expect(StyleSheet.flatten(view.getByTestId("sheet-nav-spacer").props.style)).toEqual({
      height: BOTTOM_INSET,
    });
  });

  it("renders nothing on iOS", async () => {
    const { SheetNavSpacer } = load<SpacerModule>("ios", "@/components/ui/SheetNavSpacer");
    const view = await render(<SheetNavSpacer />);
    expect(view.toJSON()).toBeNull();
  });
});

describe("sheetChrome", () => {
  it("keeps the Android handle area at the height sheets budget for", () => {
    const { sheetChrome, SHEET_HANDLE_HEIGHT } = load<typeof import("@/lib/material")>(
      "android",
      "@/lib/material",
    );
    const handle = StyleSheet.flatten(sheetChrome.handleStyle);
    const indicator = StyleSheet.flatten(sheetChrome.handleIndicatorStyle);
    expect(
      Number(handle?.paddingTop) + Number(indicator?.height) + Number(handle?.paddingBottom),
    ).toBe(SHEET_HANDLE_HEIGHT);
  });
});

describe("useDockClearance", () => {
  type Metrics = typeof import("@/components/navigation/dock-metrics");

  function clearance(os: "android" | "ios") {
    const { useDockClearance } = load<Metrics>(os, "@/components/navigation/dock-metrics");
    let value = -1;
    function Probe() {
      value = useDockClearance();
      return null;
    }
    return render(<Probe />).then(() => value);
  }

  it("is only a gap on Android, where the bar sits below the screen", async () => {
    expect(await clearance("android")).toBe(12);
  });

  it("still clears the floating dock on iOS", async () => {
    expect(await clearance("ios")).toBe(BOTTOM_INSET + 4 + 64 + 12);
  });
});
