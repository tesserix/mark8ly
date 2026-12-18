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

test('Go Lambda can compact long SSM mappings without changing their contents', async () => {
  const { inflateSync } = await import('node:zlib');
  const { lambdaSsm } = await import('./lambda-environment.mjs');
  const paths = Object.fromEntries(Array.from({ length: 32 }, (_, i) =>
    ['CONFIG_' + i, 'marketplace-api/configuration-' + i]));
  const plain = lambdaSsm('/stage', paths);
  const packed = lambdaSsm('/stage', paths, true);
  assert.ok(packed.SSM_ENV.startsWith('zlib:'));
  assert.equal(inflateSync(Buffer.from(packed.SSM_ENV.slice(5), 'base64')).toString(), plain.SSM_ENV);
  assert.equal(packed.SSM_PREFIX, plain.SSM_PREFIX);
  assert.throws(() => validateLambdaEnvironment({ ...plain, OTHER: 'x'.repeat(3250) }));
  validateLambdaEnvironment({ ...packed, OTHER: 'x'.repeat(3250) });
});
