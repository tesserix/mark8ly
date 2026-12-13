import {test} from 'node:test';
import assert from 'node:assert/strict';
import {wafPolicy,quotaPermissions,sellerIdentityPermissions} from './security-policy.mjs';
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
 const accepted=/^[\w+=:#@/\-,.][\w+=:#@/\-,.\s]+[\w+=:#@/\-,.]$/;
 for(const stage of ['development','production']) for(const scope of ['CLOUDFRONT','REGIONAL']) {
  assert.match(wafPolicy(stage,scope).description,accepted);
 }
});

test('seller account IAM permissions are limited to implemented operations on the seller pool',()=>{
 const permissions=sellerIdentityPermissions('arn:seller-pool');
 const expected=new Set([
  'cognito-idp:AdminCreateUser',
  'cognito-idp:AdminGetUser',
  'cognito-idp:AdminDeleteUser',
  'cognito-idp:AdminSetUserPassword',
 ]);
 assert.deepEqual(new Set(permissions.actions),expected);
 assert.equal(permissions.actions.length,expected.size);
 assert.deepEqual(permissions.resources,['arn:seller-pool']);
});
