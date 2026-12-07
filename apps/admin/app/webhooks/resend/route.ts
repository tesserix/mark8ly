// Public door for Resend delivery events on AWS (admin.<base>/webhooks/resend; marketplace-api mounts it on the admin engine).
// marketplace-api verifies the svix signature over the raw body.
import { forwardWebhook } from "@repo/aws-runtime";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL || "http://localhost:8088";

export async function POST(request: Request): Promise<Response> {
  return forwardWebhook(request, `${MARKETPLACE_API_URL}/webhooks/resend`);
}
