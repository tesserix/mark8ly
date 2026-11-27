import { describe, expect, it } from "vitest";
import imageLoader from "./image-loader";

describe("imageLoader", () => {
  it("serves route addresses directly with a width", () => {
    expect(imageLoader({ src: "/media/p/abc/0123456789ab", width: 640 })).toBe(
      "/media/p/abc/0123456789ab?w=640",
    );
  });
  it("keeps bucket urls on the optimiser", () => {
    expect(
      imageLoader({ src: "https://storage.googleapis.com/b/k.jpg", width: 640 }),
    ).toBe("/_next/image?url=https%3A%2F%2Fstorage.googleapis.com%2Fb%2Fk.jpg&w=640&q=75");
  });
});
