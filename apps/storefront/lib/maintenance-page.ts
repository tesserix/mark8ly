import {
  maintenanceEta,
  maintenanceMessage,
  type MaintenanceState,
} from "@repo/ui/maintenance";

// Not pages, or pages that must keep working while the storefront is closed:
// /api answers for itself (checkout refuses server-side); /orders/ is where a
// shopper who paid during the switch-over lands (Stripe return URL, Razorpay
// success, "Pay now" on a reserved order); the rest are route handlers.
const NOT_BLOCKED = ["/api/", "/orders/", "/auth/", "/sign-out", "/media/", "/llms.txt", "/ai.txt"];

/** Whether a request gets the back-soon page: GET/HEAD page loads only (a POST is a server action). */
export function maintenancePageApplies(method: string, pathname: string): boolean {
  if (method !== "GET" && method !== "HEAD") return false;
  return !NOT_BLOCKED.some((p) => pathname === p.replace(/\/$/, "") || pathname.startsWith(p));
}

function escape(s: string): string {
  return s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

/**
 * The storefront's "back soon" page (#1576): 503 with Retry-After, marked
 * x-mark8ly-maintenance so the edge outage page (infra/aws/functions/
 * outage-page.mjs) lets it through instead of replacing it.
 */
export function maintenancePageResponse(
  state: MaintenanceState,
  now: Date = new Date(),
  head = false,
): Response {
  // Server-rendered, so the time is in UTC with its zone named.
  const eta = maintenanceEta(state.ends_at, now, "UTC");
  const body = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>We'll be back soon</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#F7F4EE;color:#1F1B16;font:16px/1.6 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:30rem;padding:2rem 1.5rem;text-align:center}
h1{font:600 2rem/1.2 Georgia,"Times New Roman",serif;margin:0 0 1rem}
p{margin:0 0 1rem}
</style></head><body><main>
<h1>We'll be back soon</h1>
<p>${escape(maintenanceMessage(state))}</p>
${eta ? `<p>${escape(eta)}</p>` : ""}
</main></body></html>`;
  return new Response(head ? null : body, {
    status: 503,
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "no-store",
      "Retry-After": "120",
      "x-mark8ly-maintenance": "1",
    },
  });
}
