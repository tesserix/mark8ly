import { setTimeout } from 'node:timers/promises';

export async function waitForBackendDeployment(read, {attempts = 40, pause = () => setTimeout(5000)} = {}) {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const service = await read();
    if (service.deployments?.some(deployment => deployment.rolloutState === 'FAILED')) {
      throw new Error('Backend rollout failed');
    }
    if (service.desiredCount === 1 && service.runningCount === 1 && service.pendingCount === 0 &&
        service.deployments?.length === 1 && service.deployments[0].rolloutState === 'COMPLETED') return service;
    if (attempt + 1 < attempts) await pause();
  }
  throw new Error('Backend rollout did not complete within the verification window');
}
