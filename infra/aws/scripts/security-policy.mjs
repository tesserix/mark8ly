export function sellerIdentityPermissions(poolArn) {
  return {
    actions: ['cognito-idp:AdminCreateUser', 'cognito-idp:AdminGetUser', 'cognito-idp:AdminSetUserPassword', 'cognito-idp:AdminDeleteUser'],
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
    name, scope, description: 'Mark8ly enforcement; no sampled request payloads',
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

export function originProofInjection(secret) {
  return `event.request.headers['x-mark8ly-origin']={value:${JSON.stringify(secret)}};event.request.headers['x-mark8ly-viewer-ip']={value:event.viewer.ip};event.request.headers['x-forwarded-for']={value:event.viewer.ip};`;
}
