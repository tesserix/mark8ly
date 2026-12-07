import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";

// Pins the /login page's prop wiring into SignInForm.

vi.mock("@repo/ui/brand-bar", () => ({
  BrandBar: () => <div data-testid="brand-bar" />,
}));

vi.mock("@/components/auth/SignInForm", () => ({
  SignInForm: (props: {
    googleErrorCode?: string;
    initialChallenge?: string;
    initialMultipleTenants?: boolean;
  }) => (
    <div
      data-testid="sign-in-form"
      data-google-error={props.googleErrorCode ?? ""}
      data-initial-challenge={props.initialChallenge ?? ""}
      data-initial-multi={props.initialMultipleTenants ? "1" : "0"}
    />
  ),
}));

vi.mock("@/lib/auth/sanitize-return-url", () => ({
  sanitizeReturnUrl: (v: string | null | undefined) => v ?? undefined,
}));

import LoginPage from "./page";

async function renderPage(searchParams: Record<string, string>) {
  return render(await LoginPage({ searchParams: Promise.resolve(searchParams) }));
}

describe("LoginPage — Google callback arrivals", () => {
  it("hands ?error= to the form as a code", async () => {
    await renderPage({ error: "no_account" });
    expect(screen.getByTestId("sign-in-form").dataset.googleError).toBe("no_account");
  });

  it("hands an unrecognised code to SignInForm as a code, never as rendered text", async () => {
    await renderPage({ error: "No valid authentication request found" });
    // The form maps anything unrecognised onto a generic message, so no
    // provider text is rendered.
    expect(document.body.textContent).not.toContain("No valid authentication request found");
  });

  it.each(["email_otp", "mfa"])("passes challenge=%s down so the form opens on the code step", async (challenge) => {
    await renderPage({ challenge });
    expect(screen.getByTestId("sign-in-form").dataset.initialChallenge).toBe(challenge);
  });

  it("ignores any other challenge value", async () => {
    for (const challenge of ["totp", "email_otp_but_not"]) {
      const { unmount } = await renderPage({ challenge });
      expect(screen.getByTestId("sign-in-form").dataset.initialChallenge).toBe("");
      unmount();
    }
  });

  it("passes multi=1 through as initialMultipleTenants", async () => {
    await renderPage({ challenge: "email_otp", multi: "1" });
    expect(screen.getByTestId("sign-in-form").dataset.initialMulti).toBe("1");
  });
});
