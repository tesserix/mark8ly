import test from 'node:test';
import assert from 'node:assert/strict';
import { revision } from './migration-task.mjs';

const account = '737498657979';
const cluster = 'mark8ly-development-ClusterCluster-fixture';
const image = account + '.dkr.ecr.ap-south-1.amazonaws.com/sst-asset@sha256:' + 'a'.repeat(64);
const task = 'MarketplaceMigrate';
const definition = {
  family: cluster + '-' + task, revision: 12, status: 'ACTIVE',
  runtimePlatform: { cpuArchitecture: 'ARM64' },
  containerDefinitions: [{
    name: task, command: ['/usr/local/bin/migrate', 'up'], image: 'old',
    secrets: [{ name: 'DATABASE_URL', valueFrom: 'arn:aws:ssm:ap-south-1:' + account + ':parameter/mark8ly/development/db/marketplace-migrator-url' }],
  }],
};
test('registers a separate family with the pinned digest and existing secret reference', () => {
  const next = revision(definition, cluster, task, image);
  assert.equal(next.family, definition.family + '-predeploy');
  assert.equal(next.revision, undefined);
  assert.equal(next.status, undefined);
  assert.deepEqual(next.containerDefinitions, [{...definition.containerDefinitions[0], image,
    environment: [{name: 'MIGRATION_MIN_VERSION', value: '209'}]}]);
});
test('rejects foreign task, image, mutable tag, and changed command or secret', () => {
  for (const other of [image.replace(account, '111111111111'), image.split('@')[0] + ':latest'])
    assert.throws(() => revision(definition, cluster, task, other));
  assert.throws(() => revision(definition, 'mark8ly-production-ClusterCluster-fixture', task, image));
  for (const change of [{command:['other']}, {secrets:[]}, {entryPoint:['other']}])
    assert.throws(() => revision({...definition, containerDefinitions:[{...definition.containerDefinitions[0], ...change}]}, cluster, task, image));
});

test('production uses its own migration floor and refuses cross-stage inputs', () => {
  const prodCluster = 'mark8ly-production-ClusterCluster-fixture';
  const prodImage = image.replace(account, '838547582458');
  const prod = JSON.parse(JSON.stringify(definition).replaceAll(account, '838547582458').replaceAll('development','production'));
  const next = revision(prod, prodCluster, task, prodImage, 'production');
  assert.deepEqual(next.containerDefinitions[0].environment, [{name:'MIGRATION_MIN_VERSION',value:'207'}]);
  assert.throws(() => revision(prod, prodCluster, task, image, 'production'));
  assert.throws(() => revision(prod, prodCluster, task, prodImage, 'development'));
  prod.containerDefinitions[0].secrets = definition.containerDefinitions[0].secrets;
  assert.throws(() => revision(prod, prodCluster, task, prodImage, 'production'));
});
