// Public door for the merchant app (apps/mobile-admin) on AWS: api.<base>/api/v1/mobile/* goes to
// marketplace-api's admin function, signed with this server's role.
import { forwardMobileApi } from "@repo/aws-runtime";

// The admin-mode API serves the mobile routes; MARKETPLACE_API_URL here is the storefront one.
const ADMIN_API_URL = process.env.MARKETPLACE_ADMIN_API_URL || "http://localhost:8080";

type Ctx = { params: Promise<{ path: string[] }> };

async function handle(request: Request, { params }: Ctx): Promise<Response> {
  const { path } = await params;
  return forwardMobileApi(request, ADMIN_API_URL, path);
}

export const GET = handle;
export const POST = handle;
export const PUT = handle;
export const PATCH = handle;
export const DELETE = handle;
export const dynamic = "force-dynamic";
