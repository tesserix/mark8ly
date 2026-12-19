const { test } = require('node:test');
const assert = require('node:assert/strict');
const decode = require('./index.cjs');

test('keeps the callable CommonJS URI decoding API', () => {
  assert.equal(decode('hello%20world'), 'hello world');
  assert.equal(decode('%E2%9C%93'), '✓');
  assert.equal(decode('plain'), 'plain');
  assert.throws(() => decode(null), TypeError);
});

// query-string came in through expo-router 56; SDK 58 no longer installs it.
let queryString = null;
try {
  queryString = require('query-string');
} catch {}

test('legacy query-string consumers can decode navigation parameters', { skip: !queryString && 'query-string is not installed' }, () => {
  const query = queryString;
  assert.deepEqual({ ...query.parse('name=hello%20world&item=%E2%9C%93') }, {
    item: '✓',
    name: 'hello world',
  });
});
