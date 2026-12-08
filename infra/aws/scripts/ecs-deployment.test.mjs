import test from 'node:test';
import assert from 'node:assert/strict';
import { waitForBackendDeployment } from './ecs-deployment.mjs';

const service = state => ({desiredCount:1,runningCount:1,pendingCount:0,deployments:[{rolloutState:state}]});
test('waits for rollout completion after ECS reports its task counts stable', async () => {
  const states = [service('IN_PROGRESS'),service('COMPLETED')];
  let waits = 0;
  const result = await waitForBackendDeployment(() => states.shift(), {attempts:2,pause:async () => {waits++;}});
  assert.equal(result.deployments[0].rolloutState,'COMPLETED');
  assert.equal(waits,1);
});
test('rejects a failed rollout immediately', async () => {
  await assert.rejects(waitForBackendDeployment(() => service('FAILED'), {pause:async () => {throw new Error('must not retry');}}), /rollout failed/);
});
test('bounds waiting for a rollout that never completes', async () => {
  let reads = 0;
  await assert.rejects(waitForBackendDeployment(() => {reads++;return service('IN_PROGRESS');}, {attempts:3,pause:async () => {}}), /did not complete/);
  assert.equal(reads,3);
});
test('waits for the old deployment and pending tasks to drain', async () => {
  const ready = service('COMPLETED');
  const states = [{...ready,pendingCount:1},{...ready,deployments:[...ready.deployments,{rolloutState:'COMPLETED'}]},ready];
  const result = await waitForBackendDeployment(() => states.shift(), {attempts:3,pause:async () => {}});
  assert.equal(result,ready);
});
