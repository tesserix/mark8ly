// The admin banner's read of maintenance mode (#1576). marketplace-api serves
// the state the backend task polls from Tesserix; any failure reads as open.
import { NextResponse } from "next/server";

import { fetchMaintenance } from "@repo/ui/maintenance";

export const dynamic = "force-dynamic";

const MARKETPLACE_API_URL = process.env.MARKETPLACE_API_URL ?? "http://localhost:8088";

export async function GET() {
  const state = await fetchMaintenance(`${MARKETPLACE_API_URL}/api/v1/maintenance`);
  return NextResponse.json(state, { headers: { "Cache-Control": "private, max-age=15" } });
}
