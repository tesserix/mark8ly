import test from 'node:test';
import assert from 'node:assert/strict';
import { validateLambdaEnvironment } from './lambda-environment.mjs';

test('Lambda environment counts key and UTF-8 value bytes at the AWS limit', () => {
  const boundary = { A: 'x'.repeat(4095) };
  assert.equal(validateLambdaEnvironment(boundary), boundary);
  assert.throws(() => validateLambdaEnvironment({ A: 'x'.repeat(4096) }), /4097 bytes/);
  assert.throws(() => validateLambdaEnvironment({ A: 'é'.repeat(2048) }), /4097 bytes/);
});

test('oversize diagnostics expose only byte counts', () => {
  assert.throws(() => validateLambdaEnvironment({ PRIVATE: 'sensitive-fixture'.repeat(300) }), error => {
    assert.match(error.message, /Lambda environment/);
    assert.ok(!error.message.includes('sensitive-fixture'));
    assert.ok(!error.message.includes('PRIVATE'));
    return true;
  });
});
