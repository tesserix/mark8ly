import test from 'node:test';
import assert from 'node:assert/strict';
import { validateLambdaEnvironment } from './lambda-environment.mjs';

test('Lambda environment is measured as AWS does, by its JSON bytes', () => {
  const boundary = { A: 'x'.repeat(4088) }; // {"A":"…"} adds 8 bytes
  assert.equal(validateLambdaEnvironment(boundary), boundary);
  assert.throws(() => validateLambdaEnvironment({ A: 'x'.repeat(4089) }), /4097 bytes/);
  assert.throws(() => validateLambdaEnvironment({ A: 'é'.repeat(2045) }), /4098 bytes/);
});

test('JSON punctuation counts: a set under 4096 key+value bytes but over as JSON is refused', () => {
  // 59 variables like the refused MarketplaceAdmin set: 6 bytes of quotes, colon and comma each.
  const variables = Object.fromEntries(Array.from({ length: 59 }, (_, i) =>
    [`VAR_${String(i).padStart(2, '0')}`, 'v'.repeat(i < 30 ? 60 : 59)]));
  const keyValue = Object.entries(variables).reduce((n, [k, v]) => n + k.length + v.length, 0);
  assert.ok(keyValue < 4096, `fixture key+value bytes ${keyValue}`);
  assert.ok(Buffer.byteLength(JSON.stringify(variables)) > 4096);
  assert.throws(() => validateLambdaEnvironment(variables), /Lambda environment is \d+ bytes/);
});

test('oversize diagnostics expose only byte counts', () => {
  assert.throws(() => validateLambdaEnvironment({ PRIVATE: 'sensitive-fixture'.repeat(300) }), error => {
    assert.match(error.message, /Lambda environment/);
    assert.ok(!error.message.includes('sensitive-fixture'));
    assert.ok(!error.message.includes('PRIVATE'));
    return true;
  });
});
