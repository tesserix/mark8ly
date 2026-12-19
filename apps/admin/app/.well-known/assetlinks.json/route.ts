import { NextResponse } from 'next/server'

// Android verifies the app's `autoVerify` link filter for admin.mark8ly.com
// against this file; without it, links open in the browser. Which paths the
// app claims lives in apps/mobile-admin/app.config.js, not here.
// Static, so the fingerprints are read at build time; SST builds per stage.
export const dynamic = 'force-static'
export const revalidate = false

export function GET(): NextResponse {
  const fingerprints = (process.env.ANDROID_ADMIN_CERT_SHA256 ?? '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  // No fingerprints configured: serve an empty list rather than a grant to nobody.
  const body = fingerprints.length
    ? [
        {
          relation: ['delegate_permission/common.handle_all_urls'],
          target: {
            namespace: 'android_app',
            package_name: 'com.mark8ly.admin',
            sha256_cert_fingerprints: fingerprints,
          },
        },
      ]
    : []
  return NextResponse.json(body, {
    status: 200,
    headers: { 'cache-control': 'public, max-age=3600' },
  })
}
