// Public door for store payment webhooks (Stripe, Razorpay, PayPal) on AWS.
import { forwardWebhook } from "@repo/aws-runtime";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8080";

export async function POST(
  request: Request,
  { params }: { params: Promise<{ storeSlug: string; provider: string }> },
): Promise<Response> {
  const { storeSlug, provider } = await params;
  return forwardWebhook(
    request,
    `${MARKETPLACE_API_URL}/api/v1/webhooks/${encodeURIComponent(storeSlug)}/${encodeURIComponent(provider)}`,
  );
}
