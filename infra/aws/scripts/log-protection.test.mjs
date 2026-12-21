import { test } from 'node:test';
import assert from 'node:assert/strict';
import { logProtection } from './security-policy.mjs';

const phone = new RegExp(logProtection().Configuration.CustomDataIdentifier[0].Regex);

test('mobile number mask leaves timestamps and dates readable', () => {
  // Embedded-metric timestamps and log dates must survive, or CloudWatch drops the metrics.
  for (const s of ['"Timestamp":1797301725023', '"time":"2026-12-21T02:29:26.918Z"', 'LatencyMs":533', 'TKT-00003'])
    assert.equal(phone.test(s), false, s);
});

test('mobile number mask still hides international numbers', () => {
  for (const s of ['+61 412 345 678', '+919876543210', '+1-415-555-0100'])
    assert.equal(phone.test(s), true, s);
});
