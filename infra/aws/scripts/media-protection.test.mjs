import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as security from './security-policy.mjs';

test('only scanner can read quarantine or set verdicts, including historical versions', () => {
  const [read, tags] = security.mediaPolicy('scanner');
  for (const rule of [read, tags]) {
    assert.equal(rule.effect, 'deny');
    assert.equal(rule.principals, '*');
    assert.deepEqual(rule.paths, ['*']);
    assert.deepEqual(rule.conditions[0], {test:'ArnNotEquals',variable:'aws:PrincipalArn',values:['scanner']});
  }
  assert.deepEqual(read.actions, ['s3:GetObject','s3:GetObjectVersion']);
  assert.deepEqual(read.conditions[1], {test:'StringNotEquals',variable:'s3:ExistingObjectTag/GuardDutyMalwareScanStatus',values:['NO_THREATS_FOUND']});
  assert.equal(tags.conditions.length, 1);
  for (const version of ['', 'Version']) for (const op of ['Put','Delete'])
    assert.ok(tags.actions.includes(`s3:${op}Object${version}Tagging`));
});

test('media scanner can only write validation object and manage GuardDuty rules', () => {
  const {Statement} = security.scanPermissions('region','account','arn:aws:s3:::media');
  const grants = action => Statement.filter(s => s.Action.includes(action)).map(s => s.Resource);
  assert.deepEqual(grants('s3:PutObject'), ['arn:aws:s3:::media/malware-protection-resource-validation-object']);
  assert.deepEqual(grants('s3:GetObjectVersion'), ['arn:aws:s3:::media/*']);
  assert.deepEqual(grants('events:PutRule'), ['arn:aws:events:region:account:rule/DO-NOT-DELETE-AmazonGuardDutyMalwareProtectionS3*']);
  assert.equal(Statement[0].Condition.StringEquals['events:ManagedBy'],'malware-protection-plan.guardduty.amazonaws.com');
});

test('development enforces verdicts while production awaits its own inventory pass', () => {
  const hasGate = stage => security.mediaPolicy('scanner', stage).some(rule =>
    rule.actions.includes('s3:GetObject') && rule.actions.includes('s3:GetObjectVersion'));
  assert.equal(hasGate('development'), true);
  assert.equal(hasGate('production'), false);
});
