import {test} from 'node:test';
import assert from 'node:assert/strict';
import {wafPolicy,quotaPermissions,sellerIdentityPermissions} from './security-policy.mjs';
test('seller identity permissions allow only implemented account operations on the seller pool',()=>{
 const permissions = sellerIdentityPermissions('arn:seller-pool');
 assert.deepEqual(permissions.actions.toSorted(), [
  'cognito-idp:AdminCreateUser',
  'cognito-idp:AdminDeleteUser',
  'cognito-idp:AdminGetUser',
  'cognito-idp:AdminSetUserPassword',
 ]);
 assert.deepEqual(permissions.resources, ['arn:seller-pool']);
});
test('edge rules enforce blocking and never sample request payloads',()=>{
 const policy=wafPolicy('development','CLOUDFRONT');
 assert.deepEqual(policy.defaultAction,{allow:{}});
 assert.equal(policy.visibilityConfig.sampledRequestsEnabled,false);
 assert.equal(policy.rules.length,5);
 for(const rule of policy.rules){
  assert.equal(rule.visibilityConfig.sampledRequestsEnabled,false);
  if(rule.statement.managedRuleGroupStatement){assert.deepEqual(rule.overrideAction,{none:{}})}
  else {assert.deepEqual(rule.action.block,{customResponse:{responseCode:429}});assert.equal(rule.statement.rateBasedStatement.aggregateKeyType,'IP')}
 }
});
test('Cognito uses regional managed rules and an enforced auth quota',()=>{
 const policy=wafPolicy('production','REGIONAL');
 assert.equal(policy.scope,'REGIONAL');
 assert.equal(policy.rules.at(-1).statement.rateBasedStatement.limit,300);
 assert.equal(policy.rules.at(-1).statement.rateBasedStatement.evaluationWindowSec,300);
});
test('quota runtime permissions are restricted to item access on the owning table',()=>{
 assert.deepEqual(quotaPermissions('arn:own'),{actions:['dynamodb:GetItem','dynamodb:PutItem'],resources:['arn:own']});
});

test('viewer identity overwrites forged headers without embedding a credential',async()=>{
 const {originViewerInjection}=await import('./security-policy.mjs');
 const {runInNewContext}=await import('node:vm');
 const event={viewer:{ip:'203.0.113.10'},request:{headers:{'x-mark8ly-origin':{value:'forged'},'x-forwarded-for':{value:'forged'}}}};
 runInNewContext(originViewerInjection(),{event});
 assert.ok(!originViewerInjection().includes('synthetic-origin-secret'));
 assert.equal(event.request.headers['x-mark8ly-origin'].value,'forged');
 assert.equal(event.request.headers['x-mark8ly-viewer-ip'].value,'203.0.113.10');
 assert.equal(event.request.headers['x-forwarded-for'].value,'203.0.113.10');
});

test('ACL descriptions meet the AWS WAF CreateWebACL character contract',()=>{
 const accepted=/^[\w+=:#@\/\-,.][\w+=:#@\/\-,.\s]+[\w+=:#@\/\-,.]$/;
 for(const stage of ['development','production']) for(const scope of ['CLOUDFRONT','REGIONAL']) {
  assert.match(wafPolicy(stage,scope).description,accepted);
 }
});

test('both ACLs count every action without storing request samples', () => {
 for (const scope of ['REGIONAL','CLOUDFRONT']) {
  const acl = wafPolicy('development',scope);
  for (const {visibilityConfig} of [acl,...acl.rules]) {
   assert.equal(visibilityConfig.cloudwatchMetricsEnabled,true);
   assert.equal(visibilityConfig.sampledRequestsEnabled,false);
  }
 }
});

test('log masking covers contact, network and payment information without exporting findings', async () => {
 const {logProtection} = await import('./security-policy.mjs');
 const [audit,mask] = logProtection().Statement;
 assert.deepEqual(audit.Operation,{Audit:{FindingsDestination:{}}});
 assert.deepEqual(mask.Operation,{Deidentify:{MaskConfig:{}}});
 assert.deepEqual(mask.DataIdentifier,audit.DataIdentifier);
 for(const id of ['EmailAddress','IpAddress','CreditCardNumber','PhoneNumber-US','Name'])
   assert.ok(mask.DataIdentifier.includes('arn:aws:dataprotection::aws:data-identifier/'+id));
});

test('call dashboard uses only service and bucket aggregates',async()=>{
 const {callDashboard}=await import('./security-policy.mjs');
 const {widgets}=callDashboard('development','ap-south-1',['admin','storefront'],['media','private']);
 const metrics=widgets.flatMap(w=>w.properties.metrics);
 assert.deepEqual([...new Set(metrics.map(m=>m[0]))].sort(),['AWS/Lambda','AWS/S3','AWS/WAFV2']);
 for(const m of metrics) {
  for(let i=2;i<m.length;i+=2) assert.ok(['FunctionName','BucketName','FilterId','WebACL','Rule','Region'].includes(m[i]));
 }
 assert.ok(metrics.some(m=>m.includes('private')&&m.includes('GetRequests')));
 assert.ok(metrics.some(m=>m.includes('admin')&&m.includes('Invocations')));
});
