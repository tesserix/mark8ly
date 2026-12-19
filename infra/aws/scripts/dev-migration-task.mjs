import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';

const commands = {
  MarketplaceMigrate: ['/usr/local/bin/migrate', 'up'],
  PlatformMigrate: ['/usr/local/bin/platform-migrate', 'up'],
  PlatformSeed: ['/usr/local/bin/platform-seed'],
};

// Keep the SST-managed family untouched. ECS returns read-only fields that
// RegisterTaskDefinition cannot accept, so copy only the Fargate settings.
export function revision(source, cluster, task, image) {
  assert.match(cluster, /^mark8ly-development-ClusterCluster-[a-z0-9]+$/);
  assert.match(image, /^737498657979\.dkr\.ecr\.ap-south-1\.amazonaws\.com\/sst-asset@sha256:[a-f0-9]{64}$/);
  assert.ok(Object.hasOwn(commands, task));
  assert.equal(source.family, cluster + '-' + task);
  assert.equal(source.runtimePlatform.cpuArchitecture, 'ARM64');
  assert.equal(source.containerDefinitions.length, 1);
  const [container] = source.containerDefinitions;
  assert.equal(container.name, task);
  assert.ok(!container.entryPoint?.length);
  assert.deepEqual(container.command, commands[task]);
  assert.deepEqual(container.secrets, [{
    name: 'DATABASE_URL',
    valueFrom: 'arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/db/marketplace-migrator-url',
  }]);
  const pinned = {...container, image};
  if (task === 'MarketplaceMigrate') {
    pinned.environment = [...(container.environment ?? []).filter(e => e.name !== 'MIGRATION_MIN_VERSION'),
      {name: 'MIGRATION_MIN_VERSION', value: '209'}];
  }
  const {taskRoleArn, executionRoleArn, networkMode, volumes, placementConstraints,
    runtimePlatform, requiresCompatibilities, cpu, memory} = source;
  return {
    family: source.family + '-predeploy',
    taskRoleArn, executionRoleArn, networkMode, volumes, placementConstraints,
    runtimePlatform, requiresCompatibilities, cpu, memory,
    containerDefinitions: [pinned],
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    process.stdout.write(JSON.stringify(revision(JSON.parse(readFileSync(0, 'utf8')), ...process.argv.slice(2))));
  } catch {
    console.error('Unexpected development migration task configuration');
    process.exitCode = 1;
  }
}
