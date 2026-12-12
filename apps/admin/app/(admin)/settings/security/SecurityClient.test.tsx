import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SecurityClient } from "./SecurityClient";
import { startGoogleOnlyAction } from "./actions";
vi.mock("./actions", () => ({ startGoogleOnlyAction: vi.fn() }));
beforeEach(() => vi.clearAllMocks());
describe("Google-only security settings", () => {
  it("explains password removal and requires confirmation before starting Google", async () => {
    render(
      <SecurityClient
        initialProviders={[{ providerId: "password" }]}
        loadError={null}
      />,
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Link Google account" }),
    );
    expect(
      screen.getByText(/password sign-in and password reset will be disabled/i),
    ).toBeInTheDocument();
    expect(startGoogleOnlyAction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.queryByRole("button", { name: "Continue with Google" }),
    ).not.toBeInTheDocument();
  });
  it("shows a retryable error without changing the displayed method", async () => {
    vi.mocked(startGoogleOnlyAction).mockResolvedValue({
      ok: false,
      message: "Google is temporarily unavailable.",
    });
    render(
      <SecurityClient
        initialProviders={[{ providerId: "password" }]}
        loadError={null}
      />,
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Link Google account" }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Continue with Google" }),
    );
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Google is temporarily unavailable.",
      ),
    );
    expect(screen.getByText("Email & password")).toBeInTheDocument();
  });
  it("shows Google-only access with no password linking action", () => {
    render(
      <SecurityClient
        initialProviders={[{ providerId: "google.com" }]}
        loadError={null}
      />,
    );
    expect(
      screen.getByText(/password sign-in is disabled/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Link Google account" }),
    ).not.toBeInTheDocument();
  });
});
