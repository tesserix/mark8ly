import {test} from 'node:test';
import assert from 'node:assert/strict';
import {auditSecurityPosture, runSecurityPosture} from './security-posture.mjs';

test('refuses a wrong AWS account before inspecting resources', async () => {
  const calls = [];
  await assert.rejects(auditSecurityPosture('production', async (...args) => {
    calls.push(args);
    return {Account: '737498657979'};
  }), /account mismatch/);
  assert.deepEqual(calls, [['sts', 'get-caller-identity']]);
});

test('missing S3 safeguards fail while denied inspection remains unknown without leaking diagnostics', async () => {
  const missing = Object.assign(new Error('sensitive diagnostic'), {code: 'NoSuchPublicAccessBlockConfiguration'});
  const denied = Object.assign(new Error('sensitive diagnostic'), {code: 'AccessDenied'});
  const result = await auditSecurityPosture('development', healthyRead({
    's3control get-public-access-block': missing,
    's3api get-public-access-block': denied,
  }));
  assert.equal(result.checks.find(check => check.control === 'account-s3-public-block').status, 'FAIL');
  assert.equal(result.checks.find(check => check.control === 'bucket-s3-public-block').status, 'UNKNOWN');
  assert.ok(!JSON.stringify(result).includes('sensitive diagnostic'));
});

test('a bucket without a policy has no public bucket-policy grant', async () => {
  const result = await auditSecurityPosture('development', healthyRead({
    's3api get-bucket-policy-status': Object.assign(new Error('no policy'), {code: 'NoSuchBucketPolicy'}),
  }));
  assert.equal(result.checks.find(check => check.control === 'bucket-policy-private').status, 'PASS');
});

test('detects a missing WAF, insecure edge transport, and missing external access analysis', async () => {
  const result = await auditSecurityPosture('development', healthyRead({
    'cloudfront list-distributions': {DistributionList: {Items: [{Id: 'edge', Aliases: {Items: ['dev.mark8ly.com']}, WebACLId: '', ViewerCertificate: {MinimumProtocolVersion: 'TLSv1'}, DefaultCacheBehavior: {ViewerProtocolPolicy: 'allow-all'}}]}},
    'accessanalyzer list-analyzers': {analyzers: []},
  }));
  for (const control of ['edge-waf-and-https', 'external-access-analysis']) {
    assert.equal(result.checks.find(check => check.control === control)?.status, 'FAIL', control);
  }
});

test('detects missing inventories, unexpected paid detection, public databases and disabled origin enforcement', async () => {
  const result = await auditSecurityPosture('development', healthyRead({
    's3api list-buckets': {Buckets: []},
    'guardduty get-detector': {Status: 'ENABLED'},
    'rds describe-db-instances': {DBInstances: [{DBInstanceIdentifier: 'development-shared-postgres', PubliclyAccessible: true, StorageEncrypted: true, BackupRetentionPeriod: 7, DeletionProtection: true}]},
    'ssm get-parameter': {Parameter: {Value: 'false'}},
    'cloudtrail get-trail-status': {IsLogging: false},
  }));
  for (const control of ['bucket-inventory', 'guardduty-no-paid-analysis', 'database-private-encrypted-recoverable', 'origin-enforcement-marker', 'cloudtrail-logging']) {
    assert.equal(result.checks.find(check => check.control === control).status, 'FAIL', control);
  }
});

test('rejects unknown stages without AWS calls', async () => {
  await assert.rejects(auditSecurityPosture('staging', () => assert.fail('unexpected AWS call')), /development or production/);
});

test('AWS adapter uses argv, fixed region, bounded calls and reads only the non-secret origin marker', async () => {
  const read = healthyRead();
  const operations = [];
  const result = await runSecurityPosture('development', 'chosen-profile', async (command, args, options) => {
    assert.equal(command, 'aws');
    assert.equal(args[args.indexOf('--profile') + 1], 'chosen-profile');
    assert.equal(args[args.indexOf('--region') + 1], 'ap-south-1');
    assert.equal(options.timeout, 25000);
    assert.equal(options.env.AWS_MAX_ATTEMPTS, '1');
    assert.ok(!args.includes('--with-decryption'));
    operations.push(args.slice(0, 2).join(' '));
    return {stdout: JSON.stringify(await read(...args.slice(0, args.indexOf('--profile'))))};
  });
  assert.ok(result.checks.every(check => check.status === 'PASS'));
  assert.deepEqual([...new Set(operations)].sort(), ['accessanalyzer list-analyzers', 'cloudfront list-distributions', 'cloudtrail describe-trails', 'cloudtrail get-trail-status', 'guardduty get-detector', 'guardduty list-detectors', 'rds describe-db-instances', 's3api get-bucket-policy-status', 's3api get-public-access-block', 's3api list-buckets', 's3control get-public-access-block', 'ssm get-parameter', 'sts get-caller-identity']);
});

function healthyRead(overrides = {}) {
  return async (service, operation, ...args) => {
    const key = `${service} ${operation}`;
    if (Object.hasOwn(overrides, key)) {
      const result = overrides[key];
      if (result instanceof Error) throw result;
      return result;
    }
    const fixtures = {
      'sts get-caller-identity': {Account: '737498657979'},
      's3control get-public-access-block': {PublicAccessBlockConfiguration: {BlockPublicAcls: true, IgnorePublicAcls: true, BlockPublicPolicy: true, RestrictPublicBuckets: true}},
      's3api list-buckets': {Buckets: [{Name: 'mark8ly-development-media'}, {Name: 'other-product'}]},
      's3api get-public-access-block': {PublicAccessBlockConfiguration: {BlockPublicAcls: true, IgnorePublicAcls: true, BlockPublicPolicy: true, RestrictPublicBuckets: true}},
      's3api get-bucket-policy-status': {PolicyStatus: {IsPublic: false}},
      'guardduty list-detectors': {DetectorIds: ['detector']},
      'guardduty get-detector': {Status: 'DISABLED'},
      'accessanalyzer list-analyzers': {analyzers: [{type: 'ACCOUNT', status: 'ACTIVE'}]},
      'cloudfront list-distributions': {DistributionList: {Items: [{Id: 'edge', Aliases: {Items: ['dev.mark8ly.com', '*.dev.mark8ly.com', 'cdn.dev.mark8ly.com']}, WebACLId: 'arn:aws:wafv2:us-east-1:737498657979:global/webacl/mark8ly-development-edge/test', ViewerCertificate: {MinimumProtocolVersion: 'TLSv1.2_2021'}, DefaultCacheBehavior: {ViewerProtocolPolicy: 'redirect-to-https'}}]}},
      'cloudtrail describe-trails': {trailList: [{TrailARN: 'arn:trail', IsMultiRegionTrail: true, LogFileValidationEnabled: true}]},
      'cloudtrail get-trail-status': {IsLogging: true},
      'rds describe-db-instances': {DBInstances: [{DBInstanceIdentifier: 'development-shared-postgres', PubliclyAccessible: false, StorageEncrypted: true, BackupRetentionPeriod: 7, DeletionProtection: true}]},
      'ssm get-parameter': {Parameter: {Value: 'true'}},
    };
    assert.ok(Object.hasOwn(fixtures, key), `unexpected operation ${key}`);
    assert.ok(!args.includes('other-product'), 'must not inspect other products');
    return fixtures[key];
  };
}

test('reports verified storage, database, origin marker, detection and audit controls', async () => {
  const result = await auditSecurityPosture('development', healthyRead());
  assert.ok(result.checks.length >= 8);
  assert.ok(result.checks.every(check => check.status === 'PASS'), JSON.stringify(result));
});

test('the shared free policy rejects paid GuardDuty analysis and permits an absent detector', async () => {
  const enabled = await auditSecurityPosture('development', healthyRead({'guardduty get-detector': {Status: 'ENABLED'}}));
  assert.equal(enabled.checks.find(check => check.control === 'guardduty-no-paid-analysis')?.status, 'FAIL');
  const absent = await auditSecurityPosture('development', healthyRead({'guardduty list-detectors': {DetectorIds: []}}));
  assert.equal(absent.checks.find(check => check.control === 'guardduty-no-paid-analysis')?.status, 'PASS');
});
