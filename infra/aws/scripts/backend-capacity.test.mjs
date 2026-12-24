import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const config = readFileSync(new URL('../sst.config.ts', import.meta.url), 'utf8');
const backend = config.split('new sst.aws.Service("Backend", {')[1].split('wait: true')[0];

test('the always-on worker uses the smallest ARM Fargate allocation', () => {
  assert.match(backend, /architecture: "arm64"/);
  assert.match(backend, /cpu: "0.25 vCPU"/);
  assert.match(backend, /memory: "0.5 GB"/);
});

test('in-process sweeps keep exactly one desired task even under load', () => {
  assert.match(backend, /scaling: \{ min: 1, max: 1 \}/);
});
