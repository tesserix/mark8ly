import assert from 'node:assert/strict';
import test from 'node:test';
import { buildCanary } from './shared-canary.mjs';

const input = () => ({
  vpcId: 'vpc-0bdd0f13b1cb22fdd', resourceId: 'db-3JVMXNZ43HN2PRVLUOVJWQSAQU',
  kmsKeyArn: 'arn:aws:kms:ap-south-1:737498657979:key/3860531c-6fda-4125-bebf-3b0f99582217',
  taskRoleArn: 'arn:aws:iam::737498657979:role/mark8ly-development-BackendTaskRole-test',
  image: `737498657979.dkr.ecr.ap-south-1.amazonaws.com/mark8ly-development-assets@sha256:${'a'.repeat(64)}`,
  worker: { environment: [{name:'ENV',value:'prod'},{name:'RUN_WORKERS',value:'true'},{name:'IN_PROCESS_SWEEPS',value:'true'},
    {name:'APP_SECRETS_SSM_PREFIX',value:'/mark8ly/development/app-secrets'},{name:'SHIPPING_SECRET_STORE',value:'inline'}],
    secrets: [{name:'DATABASE_URL',valueFrom:'arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/marketplace-api/database-url'},
      {name:'SESSION_ENCRYPT_KEY',valueFrom:'arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/auth/session-encrypt-key'}] },
});

test('private canary disables every worker and uses only the new database parameter', () => {
  const plan = buildCanary(input());
  const task = plan.Resources.Task.Properties;
  const api = task.ContainerDefinitions.find(c => c.Name === 'api');
  const env = Object.fromEntries(api.Environment.map(e => [e.Name,e.Value]));
  assert.equal(env.ENV, 'prod');
  assert.equal(env.RUN_WORKERS, 'false');
  assert.equal(env.IN_PROCESS_SWEEPS, 'false');
  assert.equal(env.DB_MAX_OPEN_CONNS, '2');
  assert.equal(api.Secrets.find(s=>s.Name==='DATABASE_URL').ValueFrom, 'arn:aws:ssm:ap-south-1:737498657979:parameter/mark8ly/development/migration-canary/database-url');
  assert(!JSON.stringify(plan).includes('parameter/mark8ly/development/marketplace-api/database-url'));
  assert.equal(task.Cpu, '256');
  assert.equal(task.Memory, '512');
  assert.equal(task.NetworkMode, 'awsvpc');
});

test('canary rejects the retained network, another RDS, foreign roles and mutable images', () => {
  for (const change of [{vpcId:'vpc-00fc458c02b82ce74'},{resourceId:'db-INTIDZYQMZQ65HSYHGPVRMOYII'},
    {taskRoleArn:'arn:aws:iam::838547582458:role/mark8ly-production-backend'},{image:'evil/image:latest'}]) {
    assert.throws(()=>buildCanary({...input(),...change}));
  }
});

test('canary refuses plaintext credentials or cross-product parameter access', () => {
  const plaintext = input();plaintext.worker.environment.push({name:'INTERNAL_AUTH_SECRET',value:'synthetic-secret'});
  assert.throws(()=>buildCanary(plaintext));
  const foreign = input();foreign.worker.secrets.push({name:'OTHER',valueFrom:'arn:aws:ssm:ap-south-1:737498657979:parameter/roamie/development/db/runtime-password'});
  assert.throws(()=>buildCanary(foreign));
});
