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
export function revision(source, cluster, task, image, stage = 'development') {
  assert.ok(stage === 'production' || stage === 'development');
  const account = stage === 'production' ? '838547582458' : '737498657979';
  assert.ok(cluster.startsWith('mark8ly-' + stage + '-ClusterCluster-'));
  assert.match(cluster, /^mark8ly-(development|production)-ClusterCluster-[a-z0-9]+$/);
  const prefix = account + '.dkr.ecr.ap-south-1.amazonaws.com/sst-asset@sha256:';
  assert.ok(image.startsWith(prefix));
  assert.match(image.slice(prefix.length), /^[a-f0-9]{64}$/);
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
    valueFrom: 'arn:aws:ssm:ap-south-1:' + account + ':parameter/mark8ly/' + stage + '/db/marketplace-migrator-url',
  }]);
  const pinned = {...container, image};
  if (task === 'MarketplaceMigrate') {
    pinned.environment = [...(container.environment ?? []).filter(e => e.name !== 'MIGRATION_MIN_VERSION'),
      {name: 'MIGRATION_MIN_VERSION', value: stage === 'production' ? '207' : '209'}];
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
    console.error('Unexpected migration task configuration');
    process.exitCode = 1;
  }
}
