import assert from 'node:assert/strict';

export function verifySharedDevelopment(instance) {
  assert.equal(instance.vpcId, 'vpc-0bdd0f13b1cb22fdd', 'Wrong shared development VPC');
  assert.equal(instance.resourceId, 'db-3JVMXNZ43HN2PRVLUOVJWQSAQU', 'Wrong shared development database');
  assert.equal(instance.dbInstanceIdentifier, 'development-shared-postgres');
  assert.equal(instance.address, 'development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com');
  assert.equal(instance.publiclyAccessible, false);
  assert.equal(instance.storageEncrypted, true);
  return instance.address;
}
