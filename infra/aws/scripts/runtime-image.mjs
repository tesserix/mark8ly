import assert from 'node:assert/strict';

export function retainRuntimeImage(_args, options) {
  options.retainOnDelete = true;
}

export function developmentImageTag(sha) {
  assert.match(sha,/^[a-f0-9]{40}$/,'Expected an exact development source revision');
  return `dev-${sha}`;
}
