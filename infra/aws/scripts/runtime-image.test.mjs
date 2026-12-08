import assert from 'node:assert/strict';
import test from 'node:test';
import { sharedRuntimeImage, retainRuntimeImage, developmentImageTag } from './runtime-image.mjs';
const image = `737498657979.dkr.ecr.ap-south-1.amazonaws.com/sst-asset@sha256:${'a'.repeat(64)}`;
test('maintenance tasks reuse the exact immutable image built for the backend', () => {
  assert.equal(sharedRuntimeImage(JSON.stringify([{name:'marketplace-workers',image}])), image);
  for (const rows of [[],[{name:'other',image}],[{name:'marketplace-workers',image:'example:latest'}],
    [{name:'marketplace-workers',image:image.replace('737498657979','838547582458')}],
    [{name:'marketplace-workers',image},{name:'marketplace-workers',image}]]) {
    assert.throws(() => sharedRuntimeImage(JSON.stringify(rows)));
  }
});
test('replacing a build resource retains digests used by running tasks', () => {
  const options = {};retainRuntimeImage({},options);assert.equal(options.retainOnDelete,true);
});

test('development publications are tied to a verified source revision', () => {
  assert.equal(developmentImageTag('a'.repeat(40)), 'dev-'+ 'a'.repeat(40));
  for (const sha of ['main','', 'a'.repeat(39), 'release:latest']) assert.throws(()=>developmentImageTag(sha));
});
