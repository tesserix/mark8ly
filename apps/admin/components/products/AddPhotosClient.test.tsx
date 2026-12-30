import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { AddPhotosClient } from "./AddPhotosClient";

const products = [
  { id: "p1", title: "Linen Apron", handle: "linen-apron", photos: 1 },
  { id: "p2", title: "Canvas Tote", handle: "canvas-tote", photos: 0 },
];
const img = (name: string, type = "image/jpeg") => new File(["x"], name, { type });

describe("AddPhotosClient", () => {
  it("matches photos by name, leaves the rest for the seller, and adds them after the product's photos", async () => {
    const upload = vi.fn(async () => ({}) as never);
    const { container } = render(<AddPhotosClient storeId="s1" products={products} upload={upload} />);
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, [
      img("linen-apron-1.jpg"), img("linen-apron-2.jpg"), img("banner.png", "image/png"),
    ]);
    expect(screen.getByText("2 photos matched to 1 product")).toBeInTheDocument();
    expect(screen.getByText("banner.png")).toBeInTheDocument();
    expect(screen.getByText("Not added unless you pick a product")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Add 2 photos" }));
    await waitFor(() => expect(upload).toHaveBeenCalledTimes(2));
    expect(upload).toHaveBeenNthCalledWith(1, expect.objectContaining({ storeId: "s1", productId: "p1", position: 1 }));
    expect(upload).toHaveBeenNthCalledWith(2, expect.objectContaining({ productId: "p1", position: 2 }));
    expect(await screen.findByRole("status")).toHaveTextContent("Added 2 photos to 1 product.");
  });

  it("refuses a file type product photos cannot use", async () => {
    const { container } = render(<AddPhotosClient storeId="s1" products={products} upload={vi.fn()} />);
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, [img("logo.gif", "image/gif")], { applyAccept: false });
    expect(screen.getByRole("alert")).toHaveTextContent("logo.gif: use jpg, png or webp");
  });

  it("says when a photo did not upload, and keeps it to retry", async () => {
    const upload = vi.fn(async () => { throw new Error("The upload didn't go through. Please try again."); });
    const { container } = render(<AddPhotosClient storeId="s1" products={products} upload={upload} />);
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, [img("canvas-tote.jpg")]);
    await userEvent.click(screen.getByRole("button", { name: "Add 1 photo" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("canvas-tote.jpg: The upload didn't go through");
    expect(screen.getByRole("button", { name: "Add 1 photo" })).toBeEnabled();
  });
});
