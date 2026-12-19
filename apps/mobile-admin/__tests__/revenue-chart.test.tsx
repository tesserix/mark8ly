import { Children, isValidElement, type ReactElement } from "react";
import { act, render, type RenderResult } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import Svg, { Circle, Line, Path, Polyline } from "react-native-svg";
import type { RenderResult as RNTLRenderResult } from "@testing-library/react-native";
type ReactTestInstance = RNTLRenderResult["container"];
import { RevenueChart, type RevenueChartProps } from "@/components/dashboard/RevenueChart";
import { theme } from "@/lib/theme";
import { getAllByType, getByType, queryAllByType, type CompositeNode } from "../test-utils/composite";

const LABEL = "Revenue trend, last 7 days";

// Mirrors the pattern __tests__/swipe-row.test.tsx uses for components that
// measure their own width via `onLayout`: RNTL/jest never runs a real
// native layout pass, so the test drives `onLayout` directly to populate
// the width the chart needs before it can compute any geometry.
async function renderChart(props: Partial<RevenueChartProps> = {}, measuredWidth = 320) {
  const height = props.height ?? 104;
  const utils = await render(<RevenueChart data={[]} accessibilityLabel={LABEL} {...props} />);
  const container = utils.getByTestId("revenue-chart");
  await act(async () => {
    container.props.onLayout({
      nativeEvent: { layout: { width: measuredWidth, height, x: 0, y: 0 } },
    });
  });
  return { ...utils, container };
}

function containerHeight(container: ReactTestInstance): number | undefined {
  return (StyleSheet.flatten(container.props.style) as { height?: number }).height;
}

function yCoordsOf(pointsAttr: string): number[] {
  return pointsAttr.split(" ").map((pair) => Number(pair.split(",")[1]));
}

// react-native-svg's `extractProps` rewrites colour strings into a processed
// `{payload, type}` colour object before they land on the underlying native
// host node, and geometry props (`points`, `d`) don't survive onto that host
// node at all — so querying by testID (which RNTL resolves to the deepest
// host component) returns props that don't match what the component
// actually passed. Querying by component TYPE instead reads `.props` off
// the composite fiber, which still holds the original, unprocessed values.
function typeCount<P>(utils: RenderResult, type: React.ComponentType<P>): number {
  return queryAllByType(utils.container, type).length;
}

function lastOfType<P>(utils: RenderResult, type: React.ComponentType<P>): CompositeNode {
  const matches = queryAllByType(utils.container, type);
  const match = matches[matches.length - 1];
  if (!match) {
    throw new Error(`No instance of ${type.toString()} found`);
  }
  return match;
}

// react-native-svg's `Polyline` renders itself AS a `Path` internally
// (Polyline.js: `React.createElement(Path, { d: ..., ...props })`), so a
// tree that has both the chart's own area `<Path>` and a `<Polyline>` line
// contains TWO `Path` composites — the area, then Polyline's internal one
// (which inherits `fill="none"` from the Polyline props). The area is
// always the first `Path` in render order since it's rendered before the
// line in RevenueChart's JSX.
function areaPathOf(utils: RenderResult): CompositeNode {
  const match = getAllByType(utils.container, Path)[0];
  if (!match) {
    throw new Error("No area Path found");
  }
  return match;
}

/**
 * The `<Svg>`'s direct children in SOURCE order, which for SVG IS paint
 * order — later siblings paint over earlier ones.
 *
 * Read off the JSX children rather than via `UNSAFE_queryAllByType`, because
 * per-type queries can't see interleaving: the halo and the dot are both
 * `Circle`s and keep their relative order no matter where the `Polyline`
 * sits between them, so every existing assertion in this file survives the
 * halo being moved on top of the line. That is the exact regression this
 * guards.
 */
const HALO_R = 9;

type PaintRole = "gridline" | "area" | "line" | "halo" | "dot";

async function paintOrder(utils: RenderResult): Promise<PaintRole[]> {
  const svg = await getByType(utils.container, Svg);
  return Children.toArray(svg.props.children as never)
    .filter(isValidElement)
    .map((element): PaintRole | null => {
      const { type, props } = element as ReactElement<{ r?: number }>;
      if (type === Line) return "gridline";
      if (type === Path) return "area";
      if (type === Polyline) return "line";
      if (type === Circle) return props.r === HALO_R ? "halo" : "dot";
      return null;
    })
    .filter((role): role is PaintRole => role !== null);
}

describe("RevenueChart", () => {
  describe("accessibility", () => {
    it("announces the chart as a single labeled image instead of hiding it from screen readers", async () => {
      const { container } = await renderChart({ data: [10, 20, 15, 30] });
      expect(container.props.accessible).toBe(true);
      expect(container.props.accessibilityRole).toBe("image");
      expect(container.props.accessibilityLabel).toBe(LABEL);
      // The interface REQUIRES accessibilityLabel, meaning this chart is
      // meant to be announced — unlike Sparkline, which hides itself
      // entirely via these two props.
      expect(container.props.accessibilityElementsHidden).not.toBe(true);
      expect(container.props.importantForAccessibility).not.toBe("no-hide-descendants");
    });
  });

  describe("edge case: empty array", () => {
    it("renders no area, line, halo, or dot", async () => {
      const utils = await renderChart({ data: [] });
      expect(typeCount(utils, Path)).toBe(0);
      expect(typeCount(utils, Polyline)).toBe(0);
      expect(typeCount(utils, Circle)).toBe(0);
    });

    it("still reserves the full 104pt height and renders three gridlines", async () => {
      const utils = await renderChart({ data: [] });
      expect(typeCount(utils, Line)).toBe(3);
      expect(await containerHeight(utils.container)).toBe(104);
    });
  });

  describe("edge case: single point", () => {
    it("renders only a centered dot and halo — no area or line to draw a trend from", async () => {
      const utils = await renderChart({ data: [42] }, 320);
      expect(typeCount(utils, Path)).toBe(0);
      expect(typeCount(utils, Polyline)).toBe(0);

      const circles = queryAllByType(utils.container, Circle);
      expect(circles).toHaveLength(2); // halo + dot
      for (const circle of circles) {
        expect(circle.props.cx).toBe(160); // width / 2
      }
    });
  });

  describe("edge case: all-zero series", () => {
    it("draws a flat line through the vertical middle instead of a divide-by-zero NaN", async () => {
      const utils = await renderChart({ data: [0, 0, 0, 0] }, 300);
      const line = await lastOfType(utils, Polyline);
      const area = await areaPathOf(utils);

      expect(line.props.points as string).not.toMatch(/NaN/);
      expect(area.props.d as string).not.toMatch(/NaN/);

      const yValues = await yCoordsOf(line.props.points as string);
      expect(new Set(yValues.map((y) => y.toFixed(2))).size).toBe(1);
      expect(yValues[0]).toBeCloseTo(52); // height (104) / 2
    });
  });

  describe("normal series", () => {
    const DATA = [10, 40, 25, 60];

    it("draws a moss area + stroke line with one point per data value", async () => {
      const utils = await renderChart({ data: DATA }, 300);
      const line = await lastOfType(utils, Polyline);
      const area = await areaPathOf(utils);

      expect(line.props.stroke).toBe(theme.colors.accent);
      expect(line.props.strokeWidth).toBe(2.25);
      expect(area.props.fill).toBe(theme.colors.accentTint);
      expect((line.props.points as string).split(" ")).toHaveLength(DATA.length);
    });

    it("places the endpoint dot and its halo at the last data point, dot smaller than halo", async () => {
      const utils = await renderChart({ data: DATA }, 300);
      const circles = queryAllByType(utils.container, Circle);
      expect(circles).toHaveLength(2);
      const [halo, dot] = circles as [CompositeNode, CompositeNode];

      // Last point sits inset from the measured width by PAD_X (11 = halo
      // radius 9 + 2), not flush against the edge — otherwise the halo
      // clips into a quarter-circle against the card boundary (caught on a
      // real device screenshot, not by any prop assertion).
      expect(dot.props.cx).toBe(289);
      expect(halo.props.cx).toBe(289);
      expect(dot.props.fill).toBe(theme.colors.accent);
      expect(halo.props.fill).toBe(theme.colors.accentTint);
      expect(dot.props.r as number).toBeLessThan(halo.props.r as number);
    });

    it("draws higher values nearer the top of the chart (smaller y)", async () => {
      const utils = await renderChart({ data: [10, 60] }, 200);
      const line = await lastOfType(utils, Polyline);
      const [firstY, secondY] = await yCoordsOf(line.props.points as string);
      expect(secondY).toBeLessThan(firstY as number);
    });

    it("renders exactly three gridlines using the shared hairline token, not a new colour", async () => {
      const utils = await renderChart({ data: DATA }, 300);
      const gridlines = queryAllByType(utils.container, Line);
      expect(gridlines).toHaveLength(3);
      for (const gridline of gridlines) {
        expect(gridline.props.stroke).toBe(theme.colors.hairline);
      }
    });

    // Same class of gap as the PAD_Y halo-containment tests above: a purely
    // visual property that no colour, geometry or a11y assertion can see.
    // The halo MUST paint before the stroke — with it on top, the 2.25pt
    // moss line visibly terminates ~9pt short of the endpoint dot, and on
    // descending/flat series the halo bulges outside the area-fill
    // silhouette onto bare paper like an eraser blot (RevenueChart review
    // round 1, finding 2). Moving the halo back after the `Polyline` left
    // all 14 pre-existing tests in this file green, because the halo and the
    // dot are both `Circle`s and keep their relative order regardless.
    it("paints area, then halo, then line, then dot — halo BEHIND the stroke, never over it", async () => {
      const utils = await renderChart({ data: DATA }, 300);
      expect(await paintOrder(utils)).toEqual([
        "gridline",
        "gridline",
        "gridline",
        "area",
        "halo",
        "line",
        "dot",
      ]);
    });

    it("stretches the SVG to the measured container width, since the interface has no width prop", async () => {
      const { getByTestId } = await renderChart({ data: DATA }, 300);
      expect(getByTestId("revenue-chart-svg").props.width).toBe(300);
    });
  });

  describe("endpoint halo containment (vertical)", () => {
    // Mirrors HALO_RADIUS in RevenueChart.tsx — kept as a local literal the
    // same way the "places the endpoint dot" test above hardcodes PAD_X
    // (11), since neither constant is exported from the component.
    const HALO_RADIUS = 9;
    const HEIGHT = 104;

    it("keeps the halo inside the viewport when the last point is the series max", async () => {
      // Ascending series: last point is the max, which normalizes to the
      // TOP of the chart (smallest y) — the halo's top edge (cy - r) is the
      // one at risk of clipping above y=0.
      const utils = await renderChart({ data: [10, 20, 30, 90], height: HEIGHT }, 300);
      const [halo] = queryAllByType(utils.container, Circle);
      const cy = (halo as CompositeNode).props.cy as number;
      expect(cy).toBeGreaterThanOrEqual(HALO_RADIUS);
      expect(cy).toBeLessThanOrEqual(HEIGHT - HALO_RADIUS);
    });

    it("keeps the halo inside the viewport when the last point is the series min", async () => {
      // Descending-to-a-low series: last point is the min, which normalizes
      // to the BOTTOM of the chart (largest y) — the halo's bottom edge
      // (cy + r) is the one at risk of clipping below y=height.
      const utils = await renderChart({ data: [90, 20, 10, 5], height: HEIGHT }, 300);
      const [halo] = queryAllByType(utils.container, Circle);
      const cy = (halo as CompositeNode).props.cy as number;
      expect(cy).toBeGreaterThanOrEqual(HALO_RADIUS);
      expect(cy).toBeLessThanOrEqual(HEIGHT - HALO_RADIUS);
    });
  });

  describe("height prop", () => {
    it("defaults to 104pt", async () => {
      const { container } = await renderChart({ data: [1, 2] });
      expect(await containerHeight(container)).toBe(104);
    });

    it("honours a custom height", async () => {
      const { container } = await renderChart({ data: [1, 2], height: 60 }, 200);
      expect(await containerHeight(container)).toBe(60);
    });
  });
});
