import { NextResponse } from 'next/server'

// Apple fetches this to let the mobile admin use passkeys for mark8ly.com.
// Must be 200 JSON with no redirect.
export const dynamic = 'force-static'
export const revalidate = false

export function GET(): NextResponse {
  return NextResponse.json(
    { webcredentials: { apps: ['2CRHRRYBPL.com.mark8ly.admin'] } },
    { status: 200, headers: { 'cache-control': 'public, max-age=3600' } },
  )
}
