import { describe, expect, it } from "vitest";
import type { CaptureResult } from "posthog-js";

import { scrubEvent, scrubUrl } from "./posthog";

const ORIGIN = "https://mark8ly.com";

describe("scrubUrl", () => {
  it("keeps campaign parameters and drops everything else", () => {
    const out = scrubUrl(
      `${ORIGIN}/onboarding?utm_source=ig&utm_campaign=dec&token=secret&authRequest=abc#frag`,
      ORIGIN,
    );
    expect(out).toBe(`${ORIGIN}/onboarding?utm_source=ig&utm_campaign=dec`);
  });

  it("masks the receipt token in the path", () => {
    expect(scrubUrl(`${ORIGIN}/r/tok123?x=1`, ORIGIN)).toBe(`${ORIGIN}/r/:token`);
  });

  it("scrubs a bare pathname without turning it into a full URL", () => {
    expect(scrubUrl("/r/tok123?customer_email=a@b.c", ORIGIN)).toBe("/r/:token");
  });

  it("leaves other sites' URLs alone", () => {
    expect(scrubUrl("https://www.instagram.com/?igsh=1", ORIGIN)).toBe(
      "https://www.instagram.com/?igsh=1",
    );
  });

  it("returns non-URLs unchanged", () => {
    expect(scrubUrl("$direct", ORIGIN)).toBe("$direct");
  });
});

describe("scrubEvent", () => {
  it("scrubs URL properties, including $set and $set_once", () => {
    const event = {
      event: "$pageview",
      properties: { $current_url: `${ORIGIN}/x?state=s`, $pathname: "/r/t", other: "/r/t" },
      $set: { $current_url: `${ORIGIN}/y?token=t` },
      $set_once: { $initial_current_url: `${ORIGIN}/z?utm_source=ig&code=c` },
    } as unknown as CaptureResult;

    const out = scrubEvent(event, ORIGIN)!;
    expect(out.properties.$current_url).toBe(`${ORIGIN}/x`);
    expect(out.properties.$pathname).toBe("/r/:token");
    expect(out.properties.other).toBe("/r/t");
    expect(out.$set!.$current_url).toBe(`${ORIGIN}/y`);
    expect(out.$set_once!.$initial_current_url).toBe(`${ORIGIN}/z?utm_source=ig`);
  });

  it("passes a dropped event through", () => {
    expect(scrubEvent(null, ORIGIN)).toBeNull();
  });
});
