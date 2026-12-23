import { afterEach, describe, expect, it, vi } from "vitest";
import { NO_CONTACT_EMAIL_MESSAGE, NO_RECIPIENTS_MESSAGE, sendCampaign } from "./campaigns-api";

const session = { accessToken: "t", tenantId: "x", userId: "u" } as never;

function refuse(code: string) {
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: code }), { status: 422 })));
}

afterEach(() => vi.unstubAllGlobals());

describe("sendCampaign refusals", () => {
  it("says to add a support email when the store has none", async () => {
    refuse("campaign_no_contact_email");
    await expect(sendCampaign("s", "c", session)).rejects.toThrow(NO_CONTACT_EMAIL_MESSAGE);
  });
  it("still explains an empty audience", async () => {
    refuse("campaign_no_recipients");
    await expect(sendCampaign("s", "c", session)).rejects.toThrow(NO_RECIPIENTS_MESSAGE);
  });
  it("returns null for other failures", async () => {
    refuse("something_else");
    await expect(sendCampaign("s", "c", session)).resolves.toBeNull();
  });
});
