// Public door for mark8ly's own Stripe billing webhooks (merchant subscriptions) on AWS.
// The handler lives on the admin API, which this app already calls.
import { forwardWebhook } from "@repo/aws-runtime";

import { config } from "@/lib/config";

export const dynamic = "force-dynamic";

export function POST(request: Request): Promise<Response> {
  return forwardWebhook(request, `${config.marketplaceApiUrl}/webhooks/stripe-billing`);
}
