import assert from 'node:assert/strict';

export function sharedRuntimeImage(definitions) {
  const containers = JSON.parse(definitions).filter(c => c.name === 'marketplace-workers');
  assert.equal(containers.length,1,'Expected one backend image');
  const image = containers[0].image;
  assert.match(image,/^737498657979\.dkr\.ecr\.ap-south-1\.amazonaws\.com\/sst-asset@sha256:[a-f0-9]{64}$/);
  return image;
}

export function retainRuntimeImage(_args, options) {
  options.retainOnDelete = true;
}

export function developmentImageTag(sha) {
  assert.match(sha,/^[a-f0-9]{40}$/,'Expected an exact development source revision');
  return `dev-${sha}`;
}
