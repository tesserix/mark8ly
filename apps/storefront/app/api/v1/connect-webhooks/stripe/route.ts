// Stripe Connect events from every seller's connected account arrive here
// (https://api.<base>/api/v1/connect-webhooks/stripe, registered once on the
// platform's Stripe account) and are forwarded unchanged, signature header
// included, to marketplace-api, which routes them to the store.
import { forwardWebhook } from "@repo/aws-runtime";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8080";

export async function POST(request: Request): Promise<Response> {
  return forwardWebhook(request, `${MARKETPLACE_API_URL}/api/v1/connect-webhooks/stripe`);
}
