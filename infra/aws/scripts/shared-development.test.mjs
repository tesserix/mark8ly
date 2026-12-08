import assert from 'node:assert/strict';
import test from 'node:test';
import { verifySharedDevelopment } from './shared-development.mjs';
const target = {
  vpcId:'vpc-0bdd0f13b1cb22fdd', resourceId:'db-3JVMXNZ43HN2PRVLUOVJWQSAQU',
  dbInstanceIdentifier:'development-shared-postgres',
  address:'development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com',
  publiclyAccessible:false, storageEncrypted:true,
};
test('accepts only the private encrypted shared dev instance and network', () => {
  assert.equal(verifySharedDevelopment(target), target.address);
  for (const override of [
    {vpcId:'vpc-00fc458c02b82ce74'}, {resourceId:'db-INTIDZYQMZQ65HSYHGPVRMOYII'},
    {dbInstanceIdentifier:'development-dbinstance'}, {address:'another.example.com'},
    {publiclyAccessible:true}, {storageEncrypted:false},
  ]) assert.throws(() => verifySharedDevelopment({...target,...override}));
});
