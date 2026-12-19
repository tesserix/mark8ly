jest.mock("lucide-react-native", () => new Proxy({}, { get: () => () => null }));
jest.mock("react-native-safe-area-context", () => {
  const mock = require("react-native-safe-area-context/jest/mock");
  return { __esModule: true, ...mock.default };
});
jest.mock("expo-router", () => ({ useRouter: () => ({ back: jest.fn() }) }));
jest.mock("react-native-svg", () => ({ SvgXml: () => null }));

const mockMutate = jest.fn();
const branding = {
  id: "b1", store_id: "s1", announcement_active: false, show_powered_by: true, created_at: "", updated_at: "",
  watermark_enabled: true, watermark_mark: "name", watermark_placement: "bottom-right", watermark_size: "medium",
  watermark_opacity: 33, watermark_color: "original", watermark_direction: "diagonal",
};
jest.mock("@/lib/hooks/use-branding", () => ({
  useBranding: () => ({ data: branding, isLoading: false, error: null }),
  useUpdateBranding: () => ({ mutate: mockMutate, isPending: false }),
}));
jest.mock("@repo/mobile-shared/stores/tenant-store", () => ({
  useTenantStore: (sel: (s: unknown) => unknown) => sel({ activeStore: { name: "Bondi" } }),
}));

import { fireEvent, render } from "@testing-library/react-native";
import WatermarkScreen from "../app/(tabs)/more/settings/watermark";

it("saves the chosen watermark settings", async () => {
  const view = await render(<WatermarkScreen />);
  await fireEvent.press(view.getByLabelText("Placement: Repeated"));
  await fireEvent.press(view.getByLabelText("Direction: Vertical"));
  await fireEvent.press(view.getByLabelText("Opacity: 50%"));
  await fireEvent.press(view.getByText("Save"));
  expect(mockMutate).toHaveBeenCalledWith(
    expect.objectContaining({
      watermark_enabled: true,
      watermark_placement: "repeated",
      watermark_direction: "vertical",
      watermark_opacity: 50,
    }),
    expect.anything(),
  );
});

it("offers the logo only when the store has one", async () => {
  const view = await render(<WatermarkScreen />);
  expect(view.getByLabelText("Mark: Logo (add one on the web)").props.accessibilityState.disabled).toBe(true);
  expect(view.queryByLabelText("Direction: Vertical")).toBeNull();
});
