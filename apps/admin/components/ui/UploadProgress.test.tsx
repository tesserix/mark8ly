import { render, screen, fireEvent } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { UploadProgress, type UploadJob } from "./UploadProgress";

const job = (over: Partial<UploadJob>): UploadJob => ({ path: "a.csv", size: 1000, loaded: 0, state: "queued", ...over });

describe("UploadProgress", () => {
  it("shows running count and percent", () => {
    render(<UploadProgress jobs={[job({ state: "done" }), job({ path: "b.jpg", state: "uploading", loaded: 500 })]} />);
    expect(screen.getByText("Uploading 1 of 2 files")).toBeTruthy();
    expect(screen.getByText("50%")).toBeTruthy();
  });

  it("shows retry attempts", () => {
    render(<UploadProgress jobs={[job({ state: "retrying", attempt: 3 })]} />);
    expect(screen.getByText(/Retrying \(attempt 3\)/)).toBeTruthy();
  });

  it("shows a success summary when all done", () => {
    render(<UploadProgress jobs={[job({ state: "done" })]} />);
    expect(screen.getByText(/1 file uploaded successfully/)).toBeTruthy();
  });

  it("offers retry for failed files", () => {
    const onRetry = vi.fn();
    render(<UploadProgress jobs={[job({ state: "failed", error: "boom" })]} onRetry={onRetry} />);
    fireEvent.click(screen.getByText("Retry 1 failed"));
    expect(onRetry).toHaveBeenCalledWith(["a.csv"]);
    expect(screen.getByRole("alert").textContent).toBe("boom");
  });
});
