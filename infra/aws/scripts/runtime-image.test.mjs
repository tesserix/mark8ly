import assert from 'node:assert/strict';
import test from 'node:test';
import { retainRuntimeImage, developmentImageTag } from './runtime-image.mjs';
test('replacing a build resource retains digests used by running tasks', () => {
  const options = {};retainRuntimeImage({},options);assert.equal(options.retainOnDelete,true);
});

test('development publications are tied to a verified source revision', () => {
  assert.equal(developmentImageTag('a'.repeat(40)), 'dev-'+ 'a'.repeat(40));
  for (const sha of ['main','', 'a'.repeat(39), 'release:latest']) assert.throws(()=>developmentImageTag(sha));
});
