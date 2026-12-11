import { buildCreateBody, emptyDraft, fieldSummary, keyFromLabel, normalisePrice } from "@/lib/personalisation";

describe("keyFromLabel", () => {
  it("matches the API key format", () => {
    for (const label of ["Name to engrave", "  Gift wrap!! ", "Ünïcode ✨", "___"]) {
      expect(keyFromLabel(label)).toMatch(/^[a-z0-9]+(?:_[a-z0-9]+)*$/);
    }
    expect(keyFromLabel("Name to engrave")).toBe("name_to_engrave");
  });
});

describe("buildCreateBody", () => {
  it("needs a label", () => {
    expect(buildCreateBody(emptyDraft("text"))).toEqual({ error: "Give the field a label." });
  });

  it("sends only the columns a text field uses", () => {
    const out = buildCreateBody({ ...emptyDraft("text"), label: "Initials", maxLength: "3", price: "9" });
    expect(out).toEqual({ body: { key: "initials", label: "Initials", kind: "text", required: true, max_length: 3 } });
  });

  it("makes an add-on optional and priced", () => {
    const out = buildCreateBody({ ...emptyDraft("checkbox"), label: "Gift wrap", price: "2.50" });
    expect(out).toEqual({ body: expect.objectContaining({ kind: "checkbox", required: false, price_delta: "2.50" }) });
  });

  it("builds choices, skips blank rows and rejects duplicates and bad prices", () => {
    const base = { ...emptyDraft("select"), label: "Size" };
    expect(buildCreateBody({ ...base, options: [{ label: "Small", price: "" }] })).toEqual({ error: "Add at least two choices." });
    expect(
      buildCreateBody({ ...base, options: [{ label: "Small", price: "" }, { label: "small", price: "1" }] }),
    ).toEqual({ error: "Two choices have the same name." });
    expect(
      buildCreateBody({ ...base, options: [{ label: "Small", price: "" }, { label: "Large", price: "abc" }] }),
    ).toEqual({ error: 'Price for "Large" must be an amount like 2.50.' });
    const ok = buildCreateBody({
      ...base,
      options: [{ label: "Small", price: "" }, { label: "", price: "" }, { label: "Large", price: "5" }],
    });
    expect(ok).toEqual({
      body: expect.objectContaining({
        options: [
          { value: "small", label: "Small", price_delta: "0", position: 0 },
          { value: "large", label: "Large", price_delta: "5", position: 1 },
        ],
      }),
    });
  });

  it("bounds image counts and character limits", () => {
    expect(buildCreateBody({ ...emptyDraft("image"), label: "Photo", maxImages: "11" })).toHaveProperty("error");
    expect(buildCreateBody({ ...emptyDraft("textarea"), label: "Note", maxLength: "1.5" })).toHaveProperty("error");
  });
});

it("normalisePrice", () => {
  expect(normalisePrice("")).toBe("0");
  expect(normalisePrice("2.5")).toBe("2.5");
  expect(normalisePrice("-1")).toBeNull();
  expect(normalisePrice("1.234")).toBeNull();
});

it("fieldSummary", () => {
  const f = { id: "f", product_id: "p", key: "k", label: "L", required: true, position: 0 };
  expect(fieldSummary({ ...f, kind: "checkbox", price_delta: "2.00" }, "AUD")).toBe("adds AUD 2.00");
  expect(fieldSummary({ ...f, kind: "image", max_images: 3 }, "AUD")).toBe("up to 3 images");
  expect(
    fieldSummary({ ...f, kind: "select", options: [{ id: "a", value: "a", label: "A", price_delta: "0", position: 0 }, { id: "b", value: "b", label: "B", price_delta: "1", position: 1 }] }, "AUD"),
  ).toBe("2 choices, 1 priced");
});
