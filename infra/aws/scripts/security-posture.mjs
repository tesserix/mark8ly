import {execFile} from 'node:child_process';
import {promisify} from 'node:util';
import {pathToFileURL} from 'node:url';

const accounts = {development: '737498657979', production: '838547582458'};
const publicBlockFlags = ['BlockPublicAcls', 'IgnorePublicAcls', 'BlockPublicPolicy', 'RestrictPublicBuckets'];
const execute = promisify(execFile);

export async function auditSecurityPosture(stage, read) {
  if (!Object.hasOwn(accounts, stage)) throw new Error('Use development or production');
  const identity = await read('sts', 'get-caller-identity');
  if (identity.Account !== accounts[stage]) throw new Error('AWS account mismatch; refusing inspection');
  const checks = [];
  const record = (control, resource, passed) => checks.push({control, resource, status: passed ? 'PASS' : 'FAIL'});
  const inspect = async (control, resource, args, evaluate) => {
    try {
      const result = await read(...args);
      await evaluate(result);
    } catch (error) {
      if (control === 'bucket-policy-private' && error.code === 'NoSuchBucketPolicy') {
        record(control, resource, true);
        return;
      }
      const absent = ['NoSuchPublicAccessBlockConfiguration', 'NoSuchBucketPolicy', 'ParameterNotFound'].includes(error.code);
      checks.push({control, resource, status: absent ? 'FAIL' : 'UNKNOWN'});
    }
  };
  const publicBlock = result => publicBlockFlags.every(flag => result.PublicAccessBlockConfiguration?.[flag] === true);

  await inspect('account-s3-public-block', identity.Account,
    ['s3control', 'get-public-access-block', '--account-id', identity.Account],
    result => record('account-s3-public-block', identity.Account, publicBlock(result)));
  await inspect('bucket-inventory', stage, ['s3api', 'list-buckets'], async result => {
    const buckets = result.Buckets.filter(bucket => bucket.Name.startsWith(`mark8ly-${stage}-`));
    record('bucket-inventory', stage, buckets.length > 0);
    for (const {Name: name} of buckets) {
      await inspect('bucket-s3-public-block', name, ['s3api', 'get-public-access-block', '--bucket', name],
        block => record('bucket-s3-public-block', name, publicBlock(block)));
      await inspect('bucket-policy-private', name, ['s3api', 'get-bucket-policy-status', '--bucket', name],
        policy => record('bucket-policy-private', name, policy.PolicyStatus?.IsPublic === false));
    }
  });
  await inspect('guardduty-no-paid-analysis', 'ap-south-1', ['guardduty', 'list-detectors'], async result => {
    if (result.DetectorIds.length === 0) record('guardduty-no-paid-analysis', 'ap-south-1', true);
    for (const id of result.DetectorIds) {
      await inspect('guardduty-no-paid-analysis', id, ['guardduty', 'get-detector', '--detector-id', id],
        detector => record('guardduty-no-paid-analysis', id, detector.Status === 'DISABLED'));
    }
  });
  await inspect('external-access-analysis', 'ap-south-1', ['accessanalyzer', 'list-analyzers'], result => {
    record('external-access-analysis', 'ap-south-1', result.analyzers.some(analyzer => analyzer.type === 'ACCOUNT' && analyzer.status === 'ACTIVE'));
  });
  await inspect('edge-inventory', stage, ['cloudfront', 'list-distributions'], result => {
    const base = stage === 'production' ? 'mark8ly.com' : 'dev.mark8ly.com';
    const aliases = [base, `*.${base}`, `cdn.${base}`];
    const wafPrefix = `arn:aws:wafv2:us-east-1:${identity.Account}:global/webacl/mark8ly-${stage}-edge/`;
    const distributions = result.DistributionList?.Items ?? [];
    for (const alias of aliases) {
      record('edge-domain-present', alias, distributions.some(distribution => distribution.Aliases?.Items?.includes(alias)));
    }
    for (const distribution of distributions.filter(distribution =>
      distribution.Aliases?.Items?.some(alias => aliases.includes(alias)) || distribution.WebACLId?.startsWith(wafPrefix))) {
      const behaviors = [distribution.DefaultCacheBehavior, ...(distribution.CacheBehaviors?.Items ?? [])];
      const certificate = distribution.ViewerCertificate;
      const modernTls = certificate?.CloudFrontDefaultCertificate === true || /^TLSv1\.[23](?:_|$)/.test(certificate?.MinimumProtocolVersion ?? '');
      record('edge-waf-and-https', distribution.Id, distribution.WebACLId?.startsWith(wafPrefix) === true && modernTls &&
        behaviors.every(behavior => ['https-only', 'redirect-to-https'].includes(behavior?.ViewerProtocolPolicy)));
    }
  });
  await inspect('cloudtrail', identity.Account, ['cloudtrail', 'describe-trails'], async result => {
    const trails = result.trailList.filter(trail => trail.IsMultiRegionTrail === true && trail.LogFileValidationEnabled === true);
    record('validated-multiregion-trail-present', identity.Account, trails.length > 0);
    for (const trail of trails) {
      await inspect('cloudtrail-logging', trail.TrailARN, ['cloudtrail', 'get-trail-status', '--name', trail.TrailARN],
        status => record('cloudtrail-logging', trail.TrailARN, status.IsLogging === true && !status.LatestDeliveryError));
    }
  });
  await inspect('database', stage, ['rds', 'describe-db-instances'], result => {
    const database = stage === 'production' ? 'prod-postgres' : 'development-shared-postgres';
    const databases = result.DBInstances.filter(db => db.DBInstanceIdentifier === database);
    record('database-present', database, databases.length === 1);
    for (const db of databases) {
      record('database-private-encrypted-recoverable', database,
        db.PubliclyAccessible === false && db.StorageEncrypted === true && db.DeletionProtection === true && db.BackupRetentionPeriod >= (stage === 'production' ? 14 : 7));
    }
  });
  const marker = `/mark8ly/${stage}/security/origin-guard-enforced`;
  await inspect('origin-enforcement-marker', marker, ['ssm', 'get-parameter', '--name', marker],
    result => record('origin-enforcement-marker', marker, result.Parameter?.Value === 'true'));
  return {stage, account: identity.Account, region: 'ap-south-1', checks};
}

export async function runSecurityPosture(stage, profile, run = execute) {
  return auditSecurityPosture(stage, async (...args) => {
    try {
      const {stdout} = await run('aws', [...args, '--profile', profile, '--region', 'ap-south-1', '--output', 'json',
        '--no-cli-pager', '--cli-connect-timeout', '5', '--cli-read-timeout', '15'],
      {timeout: 25000, maxBuffer: 8 * 1024 * 1024, env: {...process.env, AWS_MAX_ATTEMPTS: '1'}});
      return JSON.parse(stdout);
    } catch (error) {
      const code = /\((NoSuchPublicAccessBlockConfiguration|NoSuchBucketPolicy|ParameterNotFound)\)/.exec(error.stderr ?? '')?.[1];
      throw Object.assign(new Error('AWS metadata inspection failed'), {code});
    }
  });
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [stage, profile, ...extra] = process.argv.slice(2);
  if (!stage || !profile || extra.length) {
    console.error('Usage: node security-posture.mjs development|production AWS_PROFILE');
    process.exitCode = 2;
  } else {
    try {
      const report = await runSecurityPosture(stage, profile);
      console.log(JSON.stringify(report, null, 2));
      process.exitCode = report.checks.every(check => check.status === 'PASS') ? 0 : 1;
    } catch {
      console.error('Security inspection refused or could not verify AWS identity; no resource changes made.');
      process.exitCode = 2;
    }
  }
}
