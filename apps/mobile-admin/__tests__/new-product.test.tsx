// The create screen renders CategoryField, which mounts a real
// @gorhom/bottom-sheet BottomSheetModal — that pulls in react-native-reanimated,
// which throws under jest without a full worklets/logger setup this project
// doesn't have. `@gorhom/bottom-sheet` is globally mapped in jest.config.js
// to lib/test-support/gorhom-bottom-sheet-mock.tsx (NOT under __tests__/, or
// jest-expo's default testMatch would try to run it as a test file with zero
// tests and fail) — unlike category-field.test.tsx, which never drives a
// real row selection, this file exercises the actual pick-a-category flow,
// which is exactly why that shared mock's BottomSheetFlatList maps `data`
// through `renderItem` like a real FlatList rather than stubbing it out.
// No local jest.mock() needed here (or anywhere else) any more — a local
// factory that itself `require()`s the same globally-mapped module recurses
// infinitely, since Jest resolves the mock factory's own module id through
// the same moduleNameMapper entry it's trying to mock.

// `@/components/ui`'s barrel re-exports SearchField/BackHeader, which import
// icons from lucide-react-native's ESM build — not covered by jest-expo's
// default transformIgnorePatterns, so requiring it unmocked throws
// "Unexpected token 'export'". Stub every icon export with a no-op component.
jest.mock("lucide-react-native", () => new Proxy({}, { get: () => () => null }));

jest.mock("expo-haptics", () => ({
  selectionAsync: jest.fn(),
  notificationAsync: jest.fn(),
  NotificationFeedbackType: { Success: "success" },
}));

// `@/components/ui`'s `Screen` calls `useSafeAreaInsets()`, which throws
// without a `<SafeAreaProvider>` ancestor. react-native-safe-area-context
// ships an official jest mock for exactly this (same fix as
// __tests__/TenantGate.test.tsx and __tests__/security.test.tsx).
jest.mock("react-native-safe-area-context", () => {
  const mock = require("react-native-safe-area-context/jest/mock");
  return { __esModule: true, ...mock.default };
});

const mockReplace = jest.fn();
jest.mock("expo-router", () => ({
  useRouter: () => ({ replace: mockReplace, back: jest.fn(), push: jest.fn() }),
}));

const mockCreateMutate = jest.fn();
const mockUpdateMutate = jest.fn();
const mockCategories = [
  { id: "cat-1", store_id: "s1", name: "Ceramics", slug: "ceramics", position: 0, is_active: true, featured: false, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" },
];
jest.mock("@/lib/admin-api/product-crud", () => ({
  useCreateProduct: () => ({ mutate: mockCreateMutate, isPending: false }),
  useUpdateProduct: () => ({ mutate: mockUpdateMutate, isPending: false }),
  useCategories: () => ({
    data: mockCategories,
    isLoading: false,
    error: undefined,
    refetch: jest.fn(),
  }),
  useCreateCategory: () => ({ mutateAsync: jest.fn(), isPending: false }),
}));

import { render, fireEvent } from "@testing-library/react-native";
import { Alert, Platform, StyleSheet } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import NewProductScreen from "../app/(tabs)/products/new";
import { theme } from "@/lib/theme";

// tsconfig scopes `types` to ["jest"] only, so Node's ambient globals aren't
// picked up automatically — declare the one the density-and-type describe
// block below needs (same fix as product-detail-sections.test.tsx).
declare const __dirname: string;

const FAKE_PRODUCT = { id: "product-1", title: "Ceramic Mug" };

beforeEach(() => {
  mockReplace.mockClear();
  mockCreateMutate.mockReset();
  mockUpdateMutate.mockReset();
  jest.spyOn(Alert, "alert").mockImplementation(() => {});
});

afterEach(() => {
  jest.restoreAllMocks();
});

describe("NewProductScreen — submission body", () => {
  it("submits title/price/status/variant with the derived SKU when SKU is left blank", async () => {
    const { getByLabelText, getByText } = await render(<NewProductScreen />);

    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");
    await fireEvent.changeText(getByLabelText("Stock"), "10");

    await fireEvent.press(getByText("Create product"));

    expect(mockCreateMutate).toHaveBeenCalledTimes(1);
    const [body] = mockCreateMutate.mock.calls[0]!;
    expect(body).toEqual({
      title: "Ceramic Mug",
      description: undefined,
      status: "draft",
      variants: [
        {
          sku: "CERAMIC-MUG-1",
          price: 24.5,
          currency_code: "AUD",
          inventory_quantity: 10,
          position: 0,
        },
      ],
    });
  });

  it("uses the entered SKU when one is provided, and honours the Active status toggle", async () => {
    const { getByLabelText, getByText } = await render(<NewProductScreen />);

    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");
    await fireEvent.changeText(getByLabelText("SKU"), "MUG-001");
    await fireEvent.press(getByText("Active"));

    await fireEvent.press(getByText("Create product"));

    const [body] = mockCreateMutate.mock.calls[0]!;
    expect(body.status).toBe("active");
    expect(body.variants[0].sku).toBe("MUG-001");
  });

  it("defaults stock to 0 when left blank", async () => {
    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");

    await fireEvent.press(getByText("Create product"));

    const [body] = mockCreateMutate.mock.calls[0]!;
    expect(body.variants[0].inventory_quantity).toBe(0);
  });

  it("'Save as draft' forces status to draft regardless of the segmented control", async () => {
    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");
    await fireEvent.press(getByText("Active"));

    await fireEvent.press(getByText("Save as draft"));

    const [body] = mockCreateMutate.mock.calls[0]!;
    expect(body.status).toBe("draft");
  });
});

describe("NewProductScreen — inline validation", () => {
  it("blocks submission and shows an inline error when title is empty — no Alert", async () => {
    const { getByLabelText, getByText, queryByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "10");

    await fireEvent.press(getByText("Create product"));

    expect(mockCreateMutate).not.toHaveBeenCalled();
    expect(Alert.alert).not.toHaveBeenCalled();
    expect(queryByText("Title is required.")).toBeTruthy();
  });

  it("blocks submission and shows an inline error when price is negative — no Alert", async () => {
    const { getByLabelText, getByText, queryByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "-5");

    await fireEvent.press(getByText("Create product"));

    expect(mockCreateMutate).not.toHaveBeenCalled();
    expect(Alert.alert).not.toHaveBeenCalled();
    expect(queryByText("Enter a valid, non-negative price.")).toBeTruthy();
  });

  it("blocks submission when price is blank", async () => {
    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");

    await fireEvent.press(getByText("Create product"));

    expect(mockCreateMutate).not.toHaveBeenCalled();
  });
});

describe("NewProductScreen — hand-off on success", () => {
  it("replaces to the edit screen with the new id and created=1 when no category was picked", async () => {
    mockCreateMutate.mockImplementation((_body, opts) => {
      opts.onSuccess(FAKE_PRODUCT);
    });
    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");

    await fireEvent.press(getByText("Create product"));

    expect(mockUpdateMutate).not.toHaveBeenCalled();
    expect(mockReplace).toHaveBeenCalledWith({
      pathname: "/(tabs)/products/[id]",
      params: { id: "product-1", created: "1" },
    });
  });

  it("surfaces a create failure via Alert and does not navigate", async () => {
    mockCreateMutate.mockImplementation((_body, opts) => {
      opts.onError(new Error("network down"));
    });
    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");

    await fireEvent.press(getByText("Create product"));

    expect(Alert.alert).toHaveBeenCalled();
    expect(mockReplace).not.toHaveBeenCalled();
  });

  it("fires the category PATCH before replacing when a category was selected, then replaces on its success", async () => {
    mockCreateMutate.mockImplementation((_body, opts) => {
      opts.onSuccess(FAKE_PRODUCT);
    });
    mockUpdateMutate.mockImplementation((_args, opts) => {
      opts.onSuccess();
    });

    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");

    // Select "Ceramics" in the (real, unmocked-at-this-level) CategoryField ->
    // CategoryPickerSheet tree, then commit with Done — the sheet mock above
    // renders the sheet's content unconditionally, so these rows are already
    // in the tree without needing to "open" anything.
    await fireEvent.press(getByLabelText("Ceramics"));
    await fireEvent.press(getByLabelText("Done"));

    await fireEvent.press(getByText("Create product"));

    expect(mockCreateMutate).toHaveBeenCalledTimes(1);
    expect(mockUpdateMutate).toHaveBeenCalledTimes(1);
    const [args] = mockUpdateMutate.mock.calls[0]!;
    expect(args).toEqual({ id: "product-1", body: { category_ids: ["cat-1"] } });
    expect(mockReplace).toHaveBeenCalledWith({
      pathname: "/(tabs)/products/[id]",
      params: { id: "product-1", created: "1" },
    });
  });

  it("still replaces to edit, with an alert, when the follow-up category PATCH fails", async () => {
    mockCreateMutate.mockImplementation((_body, opts) => {
      opts.onSuccess(FAKE_PRODUCT);
    });
    mockUpdateMutate.mockImplementation((_args, opts) => {
      opts.onError(new Error("categories failed"));
    });

    const { getByLabelText, getByText } = await render(<NewProductScreen />);
    await fireEvent.changeText(getByLabelText("Title"), "Ceramic Mug");
    await fireEvent.changeText(getByLabelText("Price (AUD)"), "24.50");
    await fireEvent.press(getByLabelText("Ceramics"));
    await fireEvent.press(getByLabelText("Done"));

    await fireEvent.press(getByText("Create product"));

    expect(mockUpdateMutate).toHaveBeenCalledTimes(1);
    expect(Alert.alert).toHaveBeenCalled();
    expect(mockReplace).toHaveBeenCalledWith({
      pathname: "/(tabs)/products/[id]",
      params: { id: "product-1", created: "1" },
    });
  });
});

describe("NewProductScreen — density and type (task 10)", () => {
  const source = require("fs").readFileSync(
    require("path").join(__dirname, "../app/(tabs)/products/new.tsx"),
    "utf8",
  );

  it("widens the card gutter to the screen's own 20pt inset", () => {
    expect(source).toMatch(/card:\s*\{\s*marginHorizontal:\s*theme\.spacing\.xl,/);
  });

  it("defines a screen-level eyebrowGutter style at the card's own 20pt gutter", () => {
    expect(source).toContain("eyebrowGutter: { paddingHorizontal: theme.spacing.xl },");
  });

  it("gives all three eyebrows (Essentials, Status, Category) the same 20pt gutter", () => {
    expect(source.match(/style=\{styles\.eyebrowGutter\}/g)?.length).toBe(3);
  });
});

/**
 * B6 — the create screen is the app's ONLY `presentation: "modal"` route
 * (products/_layout.tsx) and the ONLY caller that passes `topInset={false}`.
 * That was justified by "the modal card is already presented below the notch",
 * which is TRUE ON iOS ONLY: react-native-screens presents an Android modal
 * FULL-SCREEN with no inset of its own, so skipping `Screen`'s
 * `paddingTop: insets.top` put the header UNDER the status bar and the camera
 * cutout. Measured on a Pixel 8 Pro emulator before the fix: topmost header
 * text at y=24, against a reported statusBars inset of 84px and a 151px
 * display cutout — and the back chevron became a tap target beneath system UI.
 *
 * 🔴 FIXTURE TRAP, and it is the whole reason these tests can fail at all:
 * `react-native-safe-area-context/jest/mock` returns insets of ALL ZEROES, so
 * asserting `paddingTop === insets.top` against the default mock compares 0 to
 * 0 and passes whether the fix is present or not. The mock's
 * `useSafeAreaInsets` reads `SafeAreaInsetsContext` when one exists, so these
 * tests inject a REAL notch inset via `SafeAreaProvider initialMetrics`.
 * Without that wrapper this whole describe block would be a test that cannot
 * fail.
 */
describe("NewProductScreen — safe-area top inset differs by platform (B6)", () => {
  const ORIGINAL_PLATFORM_OS = Platform.OS;
  const NOTCH_TOP = 47;
  const METRICS = {
    frame: { x: 0, y: 0, width: 393, height: 852 },
    insets: { top: NOTCH_TOP, left: 0, right: 0, bottom: 34 },
  };

  afterEach(() => {
    Platform.OS = ORIGINAL_PLATFORM_OS;
  });

  /**
   * `Screen`'s own root is the node carrying BOTH `flex: 1` and the paper
   * background — specific enough not to collide with the scroll container or
   * the sticky bar, neither of which sets a background.
   */
  function screenRootPaddingTop(node: unknown): number | undefined {
    let found: number | undefined;
    const visit = (n: any): void => {
      if (!n || typeof n !== "object") return;
      const flat = StyleSheet.flatten(n.props?.style) as
        | { flex?: number; backgroundColor?: string; paddingTop?: number }
        | undefined;
      if (
        flat?.flex === 1 &&
        flat.backgroundColor === theme.colors.background &&
        found === undefined
      ) {
        found = flat.paddingTop;
      }
      (n.children ?? []).forEach(visit);
    };
    visit(node);
    return found;
  }

  async function renderWithNotch() {
    return await render(
      <SafeAreaProvider initialMetrics={METRICS}>
        <NewProductScreen />
      </SafeAreaProvider>,
    );
  }

  it("pads the top by the status-bar inset on Android, where the modal is full-screen", async () => {
    Platform.OS = "android";
    const { toJSON } = await renderWithNotch();
    expect(screenRootPaddingTop(toJSON())).toBe(NOTCH_TOP);
  });

  it("still skips the inset on iOS, where the modal card already sits below the notch", async () => {
    Platform.OS = "ios";
    const { toJSON } = await renderWithNotch();
    expect(screenRootPaddingTop(toJSON())).toBeUndefined();
  });
});
