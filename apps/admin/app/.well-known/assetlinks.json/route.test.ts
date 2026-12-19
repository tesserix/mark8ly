import { afterEach, describe, expect, it } from 'vitest'

import { GET } from './route'

const prev = process.env.ANDROID_ADMIN_CERT_SHA256
afterEach(() => {
  if (prev === undefined) delete process.env.ANDROID_ADMIN_CERT_SHA256
  else process.env.ANDROID_ADMIN_CERT_SHA256 = prev
})

describe('assetlinks.json', () => {
  it('grants link handling to com.mark8ly.admin for every configured key', async () => {
    process.env.ANDROID_ADMIN_CERT_SHA256 = 'AA:BB, CC:DD,,'
    const res = GET()
    expect(res.status).toBe(200)
    expect(res.headers.get('content-type')).toContain('application/json')
    expect(await res.json()).toEqual([
      {
        relation: ['delegate_permission/common.handle_all_urls'],
        target: {
          namespace: 'android_app',
          package_name: 'com.mark8ly.admin',
          sha256_cert_fingerprints: ['AA:BB', 'CC:DD'],
        },
      },
    ])
  })

  it('is empty without fingerprints', async () => {
    process.env.ANDROID_ADMIN_CERT_SHA256 = ''
    expect(await GET().json()).toEqual([])
  })
})
