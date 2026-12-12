import { handleCLIRead } from "@/lib/auth/cli-session";
export const dynamic = "force-dynamic";
export async function GET(
  request: Request,
  { params }: { params: Promise<{ path: string[] }> },
) {
  return handleCLIRead(request, (await params).path);
}

export const POST = GET;
export const PUT = GET;
export const PATCH = GET;

export const DELETE = GET;
