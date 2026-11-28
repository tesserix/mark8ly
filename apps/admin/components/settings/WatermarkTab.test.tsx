import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import type { StoreBranding } from "@/lib/api/marketplace-api";
import { WatermarkTab } from "./WatermarkTab";

const base = {
  logo_url: "https://storage.googleapis.com/b/logo.png",
  watermark_enabled: true,
  watermark_mark: "logo",
  watermark_placement: "bottom-right",
  watermark_size: "medium",
  watermark_opacity: 30,
  watermark_color: "original",
  watermark_direction: "diagonal",
} as StoreBranding;

function setup(over: Partial<StoreBranding> = {}, editable = true) {
  const patch = vi.fn();
  const utils = render(
    <WatermarkTab
      form={{ ...base, ...over }}
      patch={patch}
      editable={editable}
      previewImageUrl="https://example.com/p.jpg"
      storeName="Acme"
    />,
  );
  return { patch, ...utils };
}

describe("WatermarkTab", () => {
  it("shows the help text verbatim", () => {
    setup();
    expect(
      screen.getByText("Makes copying your photos harder. It can't stop screenshots or someone determined to remove it."),
    ).toBeTruthy();
  });

  it("Shop logo is disabled with hint when no logo", () => {
    setup({ logo_url: null });
    expect((screen.getByRole("radio", { name: "Shop logo" }) as HTMLInputElement).disabled).toBe(true);
    expect(screen.getByText("Add a shop logo on the Identity tab to use it here.")).toBeTruthy();
  });

  it("hints at transparent logos only for a logo mark in White or Dark", () => {
    const hint = "White and Dark work best with a logo that has a transparent background. Otherwise use Shop name.";
    const { rerender } = setup({ watermark_color: "dark" });
    expect(screen.getByText(hint)).toBeTruthy();
    const props = { patch: vi.fn(), editable: true, previewImageUrl: null, storeName: "Acme" };
    rerender(<WatermarkTab form={{ ...base, watermark_color: "white" }} {...props} />);
    expect(screen.getByText(hint)).toBeTruthy();
    rerender(<WatermarkTab form={{ ...base, watermark_color: "original" }} {...props} />);
    expect(screen.queryByText(hint)).toBeNull();
    rerender(<WatermarkTab form={{ ...base, watermark_mark: "name", watermark_color: "dark" }} {...props} />);
    expect(screen.queryByText(hint)).toBeNull();
  });

  it("changing opacity patches watermark_opacity", () => {
    const { patch } = setup();
    fireEvent.change(screen.getByRole("slider", { name: /opacity/i }), { target: { value: "40" } });
    expect(patch).toHaveBeenCalledWith({ watermark_opacity: 40 });
    expect(screen.getByText("30%")).toBeTruthy();
  });

  it("changing a placement and the toggle patch", () => {
    const { patch } = setup();
    fireEvent.click(screen.getByRole("radio", { name: "Centre" }));
    expect(patch).toHaveBeenCalledWith({ watermark_placement: "centre" });
    fireEvent.click(screen.getByRole("switch", { name: "Watermark product images" }));
    expect(patch).toHaveBeenCalledWith({ watermark_enabled: false });
  });

  it("preview reflects settings", () => {
    const { container, rerender } = setup();
    expect(container.querySelector("svg > g")?.getAttribute("opacity")).toBe("0.3");
    expect(container.innerHTML).not.toContain("<pattern");
    rerender(
      <WatermarkTab
        form={{ ...base, watermark_placement: "repeated" }}
        patch={vi.fn()}
        editable
        previewImageUrl={null}
        storeName="Acme"
      />,
    );
    expect(container.innerHTML).toContain("<pattern");
  });

  it.each(["javascript:alert(1)", "http://evil.example/x.png", "https://evil.example/x.png"])(
    "never renders a non-allowlisted logo_url: %s",
    (logo_url) => {
      const { container } = setup({ logo_url });
      expect(container.innerHTML).not.toContain(logo_url);
      expect(container.innerHTML).not.toContain("evil");
      expect(container.innerHTML).toContain("Acme");
    },
  );

  it("renders an allowlisted logo href", () => {
    const { container } = setup();
    expect(container.innerHTML).toContain("storage.googleapis.com/b/logo.png");
  });

  it("colour radios patch and recolour the preview", () => {
    const { patch, container, rerender } = setup({ watermark_mark: "name" });
    expect(container.innerHTML).toContain('stroke="#000"');
    fireEvent.click(screen.getByRole("radio", { name: "Dark" }));
    expect(patch).toHaveBeenCalledWith({ watermark_color: "dark" });
    rerender(
      <WatermarkTab form={{ ...base, watermark_mark: "name", watermark_color: "dark" }} patch={vi.fn()} editable previewImageUrl={null} storeName="Acme" />,
    );
    expect(container.innerHTML).toContain('fill="#1a1a1a"');
    expect(container.innerHTML).not.toContain("stroke");
  });

  it("direction shows only for repeated, patches and drives the preview", () => {
    setup();
    expect(screen.queryByRole("radio", { name: "Vertical" })).toBeNull();
    const { patch, container } = setup({ watermark_placement: "repeated", watermark_direction: "vertical" });
    expect(container.innerHTML).toContain('patternTransform="rotate(-90)"');
    fireEvent.click(screen.getAllByRole("radio", { name: "Horizontal" })[0]!);
    expect(patch).toHaveBeenCalledWith({ watermark_direction: "horizontal" });
  });

  it("read-only when not editable (including direction)", () => {
    setup({ watermark_placement: "repeated" }, false);
    expect(screen.getByRole("radio", { name: "Vertical" })).toBeTruthy();
    const controls = [...screen.getAllByRole("radio"), screen.getByRole("slider"), screen.getByRole("switch")];
    expect(controls.length).toBeGreaterThan(10);
    for (const c of controls) expect((c as HTMLInputElement).disabled).toBe(true);
  });
});
