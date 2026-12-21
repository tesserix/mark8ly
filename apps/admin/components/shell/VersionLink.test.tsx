import { afterEach, describe, expect, it } from "vitest";
import { act, render, screen } from "@testing-library/react";

import { MarkReleaseSeen, VersionLink } from "./VersionLink";
import { currentRelease, RELEASES } from "@/lib/releases";

afterEach(() => localStorage.clear());

describe("VersionLink", () => {
  it("links to What's new and shows New until the release is opened", async () => {
    render(<VersionLink />);
    const link = await screen.findByRole("link", { name: `What's new in ${currentRelease.version} (new)` });
    expect(link).toHaveAttribute("href", "/whats-new");

    await act(async () => { render(<MarkReleaseSeen />); });
    expect(screen.getByRole("link", { name: `What's new in ${currentRelease.version}` })).toBeInTheDocument();
    expect(screen.queryByText("New")).not.toBeInTheDocument();
  });

  it("shows New again when a newer release ships", async () => {
    localStorage.setItem("mark8ly:release-seen", "v2000.01.01");
    render(<VersionLink />);
    expect(await screen.findByText("New")).toBeInTheDocument();
  });
});

describe("RELEASES", () => {
  it("is newest first with well-formed, unique versions", () => {
    const versions = RELEASES.map((r) => r.version);
    expect(new Set(versions).size).toBe(versions.length);
    for (const r of RELEASES) {
      expect(r.version).toMatch(/^v\d{4}\.\d{2}\.\d{2}(\.\d+)?$/);
      expect(r.version.startsWith("v" + r.date.replaceAll("-", "."))).toBe(true);
      expect(r.highlights.length).toBeGreaterThan(0);
    }
    const dates = RELEASES.map((r) => r.date);
    expect([...dates].sort().reverse()).toEqual(dates);
  });
});
