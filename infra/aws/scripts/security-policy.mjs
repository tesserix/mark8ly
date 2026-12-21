export function sellerIdentityPermissions(poolArn) {
  return {
    actions: [
      'cognito-idp:AdminCreateUser',
      'cognito-idp:AdminDeleteUser',
      'cognito-idp:AdminGetUser',
      'cognito-idp:AdminSetUserPassword',
    ],
    resources: [poolArn],
  };
}

export function quotaPermissions(arn) {
  return { actions: ['dynamodb:GetItem', 'dynamodb:PutItem'], resources: [arn] };
}

export function wafPolicy(stage, scope) {
  const edge = scope === 'CLOUDFRONT';
  const name = `mark8ly-${stage}-${edge ? 'edge' : 'auth'}`;
  const visibility = (metricName) => ({ cloudwatchMetricsEnabled: true, metricName, sampledRequestsEnabled: false });
  const groups = edge
    ? ['AWSManagedRulesAmazonIpReputationList', 'AWSManagedRulesKnownBadInputsRuleSet', 'AWSManagedRulesCommonRuleSet', 'AWSManagedRulesSQLiRuleSet']
    : ['AWSManagedRulesAmazonIpReputationList'];
  return {
    name, scope, description: 'Mark8ly enforcement without request payload sampling',
    defaultAction: { allow: {} }, visibilityConfig: visibility(name),
    rules: [
      ...groups.map((group, index) => ({
        name: group, priority: 10 + index * 10,
        overrideAction: { none: {} },
        statement: { managedRuleGroupStatement: {
          vendorName: 'AWS', name: group,
          ...(group === 'AWSManagedRulesCommonRuleSet' ? {
            // Product edits and imports legitimately exceed the managed 8 KiB size rule.
            ruleActionOverrides: [{ name: 'SizeRestrictions_BODY', actionToUse: { count: {} } }],
          } : {}),
        } }, visibilityConfig: visibility(group),
      })),
      { name: 'RatePerIp', priority: 100,
        action: { block: edge ? { customResponse: { responseCode: 429 } } : {} },
        statement: { rateBasedStatement: { limit: edge ? 2000 : 300, aggregateKeyType: 'IP', evaluationWindowSec: 300 } },
        visibilityConfig: visibility('RatePerIp'),
      },
    ],
  };
}

export function originViewerInjection() {
  return "event.request.headers['x-mark8ly-viewer-ip']={value:event.viewer.ip};event.request.headers['x-forwarded-for']={value:event.viewer.ip};";
}

export function mediaPolicy(scannerArn, stage) {
  const exceptScanner = { test: 'ArnNotEquals', variable: 'aws:PrincipalArn', values: [scannerArn] };
  const deny = (actions, ...conditions) => ({
    effect: /** @type {const} */ ('deny'), principals: /** @type {const} */ ('*'), paths: ['*'], actions, conditions: [exceptScanner, ...conditions],
  });
  const protectTags = deny(['s3:PutObjectTagging', 's3:PutObjectVersionTagging',
    's3:DeleteObjectTagging', 's3:DeleteObjectVersionTagging']);
  // Production needs a separately approved inventory scan before enforcing reads.
  if (stage === 'production') return [protectTags];
  // A missing tag also satisfies StringNotEquals, including while a scan is pending.
  return [deny(['s3:GetObject', 's3:GetObjectVersion'], {
    test: 'StringNotEquals', variable: 's3:ExistingObjectTag/GuardDutyMalwareScanStatus',
    values: ['NO_THREATS_FOUND'],
  }), protectTags];
}

export const scanPrincipal = 'malware-protection-plan.guardduty.amazonaws.com';

export function scanPermissions(region, account, bucketArn) {
  const rule = `arn:aws:events:${region}:${account}:rule/DO-NOT-DELETE-AmazonGuardDutyMalwareProtectionS3*`;
  const allow = (Resource, ...Action) => ({ Effect: 'Allow', Action, Resource });
  return { Version: '2012-10-17', Statement: [
    { ...allow(rule, 'events:PutRule', 'events:DeleteRule', 'events:PutTargets', 'events:RemoveTargets'),
      Condition: { StringEquals: { 'events:ManagedBy': scanPrincipal } } },
    allow(rule, 'events:DescribeRule', 'events:ListTargetsByRule'),
    allow(bucketArn, 's3:GetBucketNotification', 's3:PutBucketNotification', 's3:ListBucket'),
    allow(`${bucketArn}/malware-protection-resource-validation-object`, 's3:PutObject'),
    allow(`${bucketArn}/*`, 's3:GetObject', 's3:GetObjectVersion', 's3:GetObjectTagging',
      's3:GetObjectVersionTagging', 's3:PutObjectTagging', 's3:PutObjectVersionTagging'),
  ] };
}

export function logProtection() {
  const identifiers = ['Address', 'EmailAddress', 'Name', 'IpAddress', 'LatLong', 'CreditCardNumber',
    'CreditCardExpiration', 'CreditCardSecurityCode', 'AwsSecretKey',
    ...['BR', 'DE', 'ES', 'FR', 'GB', 'IT', 'US'].map(country => 'PhoneNumber-' + country)]
    .map(id => 'arn:aws:dataprotection::aws:data-identifier/' + id);
  // The leading + is required: without it the rule masked epoch-millisecond timestamps, so
  // CloudWatch dropped embedded metrics (uptime alarms) and log dates. Local formats stay
  // covered by the PhoneNumber-<country> identifiers above.
  const phone = { Name: 'MobileNumber', Regex: '[+][0-9][0-9 .-]{8,13}[0-9]' };
  identifiers.push(phone.Name);
  return {
    Name: 'Mark8lyLogProtection', Version: '2021-06-01',
    Configuration: { CustomDataIdentifier: [phone] },
    Statement: [
      { Sid: 'Audit', DataIdentifier: identifiers, Operation: { Audit: { FindingsDestination: {} } } },
      { Sid: 'Mask', DataIdentifier: identifiers, Operation: { Deidentify: { MaskConfig: {} } } },
    ],
  };
}

export function callDashboard(stage, region, functions, buckets) {
  const widget = (title, x, y, metrics, location = region) => ({
    type: 'metric', x, y, width: 12, height: 6,
    properties: { title, region: location, metrics, stat: 'Sum', period: 300, view: 'timeSeries' },
  });
  const requests = scope => ['AllowedRequests', 'BlockedRequests'].map(metric => [
    'AWS/WAFV2', metric, 'WebACL', wafPolicy(stage, scope).name, 'Rule', 'ALL',
    ...(scope === 'REGIONAL' ? ['Region', region] : []),
  ]);
  return { widgets: [
    widget('Edge requests', 0, 0, requests('CLOUDFRONT'), 'us-east-1'),
    widget('Sign-in requests', 12, 0, requests('REGIONAL')),
    widget('Function calls and errors', 0, 6, functions.filter(Boolean).flatMap(name =>
      ['Invocations', 'Errors'].map(metric => ['AWS/Lambda', metric, 'FunctionName', name]))),
    widget('Media requests', 12, 6, buckets.flatMap(bucket =>
      ['GetRequests', 'PutRequests', '4xxErrors', '5xxErrors'].map(metric =>
        ['AWS/S3', metric, 'BucketName', bucket, 'FilterId', 'AllRequests']))),
  ] };
}
