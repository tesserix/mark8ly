import { handleCLIRead } from "@/lib/auth/cli-session";
export const dynamic = "force-dynamic";
export async function GET(
  request: Request,
  { params }: { params: Promise<{ path: string[] }> },
) {
  return handleCLIRead(request, (await params).path);
}
