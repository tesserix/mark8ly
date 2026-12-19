jest.mock("lucide-react-native", () => new Proxy({}, { get: () => () => null }));
jest.mock("@repo/mobile-shared/haptics/feedback", () => ({
  adminHaptics: { selectionChanged: jest.fn(() => Promise.resolve()) },
}));
jest.mock("react-native-safe-area-context", () => {
  const mock = require("react-native-safe-area-context/jest/mock");
  return { __esModule: true, ...mock.default };
});

import { fireEvent, render } from "@testing-library/react-native";
import { NavigationBar } from "@/components/navigation/NavigationBar";

const routes = ["index", "orders", "products", "customers", "more"].map((name) => ({ key: `${name}-k`, name }));

async function setup(index = 0) {
  const navigation = { emit: jest.fn(() => ({ defaultPrevented: false })), navigate: jest.fn() };
  const descriptors = Object.fromEntries(routes.map((r) => [r.key, { options: { title: r.name } }]));
  const view = await render(
    <NavigationBar state={{ index, routes }} descriptors={descriptors} emitter={navigation as never}
      navigateToTab={navigation.navigate} />,
  );
  return { view, navigation };
}

it("labels every tab and marks only the active one", async () => {
  const { view } = await setup(1);
  for (const label of ["Home", "Orders", "Products", "Customers", "More"]) view.getByText(label);
  expect(view.getAllByTestId("nav-indicator-active")).toHaveLength(1);
  expect(view.getByRole("tab", { selected: true }).props.accessibilityLabel).toBe("orders");
});

it("navigates on press, including the active tab", async () => {
  const { view, navigation } = await setup(0);
  await fireEvent.press(view.getByText("Products"));
  expect(navigation.navigate).toHaveBeenCalledWith("products-k");
  await fireEvent.press(view.getByText("Home"));
  expect(navigation.navigate).toHaveBeenCalledWith("index-k");
});
