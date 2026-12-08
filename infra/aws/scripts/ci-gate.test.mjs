import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ciPassed } from './ci-gate.mjs';

const sha = 'a'.repeat(40);
const gate = { id: 1, name: 'CI gate', head_sha: sha, status: 'completed', conclusion: 'success', app: { slug: 'github-actions' } };
const check = rows => ciPassed(JSON.stringify([{ check_runs: rows }]), sha, sha);

test('requires the successful GitHub Actions CI gate for the exact deployment source', () => {
  assert.equal(check([gate]), true);
  assert.equal(check([]), false);
  assert.equal(check([{ ...gate, head_sha: 'b'.repeat(40) }]), false);
  assert.equal(check([{ ...gate, app: { slug: 'another-app' } }]), false);
});

test('pending, cancelled and failed checks cannot authorize deployment', () => {
  for (const conclusion of [null, 'failure', 'cancelled', 'skipped']) {
    assert.equal(check([{ ...gate, conclusion }]), false);
  }
  assert.equal(check([{ ...gate, status: 'in_progress' }]), false);
});

test('a newer unsuccessful attempt overrides an older successful gate', () => {
  assert.equal(check([gate, { ...gate, id: 2, conclusion: 'failure' }]), false);
  assert.equal(check([{ ...gate, id: 2 }, { ...gate, conclusion: 'failure' }]), true);
});

test('invalid check metadata is rejected', () => {
  for (const value of ['secret-sentinel', '{}', '[{}]', '[{"check_runs":null}]']) {
    assert.throws(() => ciPassed(value, sha, sha));
  }
  assert.throws(() => ciPassed('[]', 'main'));
});


test('rejects a passing but stale deployment source', () => {
  assert.equal(ciPassed(JSON.stringify([{check_runs:[gate]}]), sha, 'b'.repeat(40)), false);
  assert.equal(ciPassed(JSON.stringify([{check_runs:[gate]}]), sha, undefined), false);
});
