import {test} from 'node:test';
import assert from 'node:assert/strict';
import {refresh} from './migrator-url.mjs';

test('refreshes only the configured stage migrator with encoded credentials', () => {
  const calls = [];
  const fake = (args, input) => {
    calls.push([args,input]);
    if (args[0] === 'sts') return {Account:'838547582458'};
    if (args[0] === 'secretsmanager') return {SecretString:JSON.stringify({username:'fixture',password:'a/b@c'})};
    if (args[1] === 'put-parameter') return {};
    const fields = {'admin-secret-arn':'arn:aws:secretsmanager:ap-south-1:838547582458:secret:fixture',endpoint:'fixture.ap-south-1.rds.amazonaws.com',port:'5432'};
    return {Parameter:{Type:'SecureString',Value:fields[args.at(-1).split('/').at(-1)]}};
  };
  assert.throws(() => refresh('development', fake));
  assert.equal(calls.length,1);
  refresh('production',fake);
  const [args,input] = calls.at(-1);
  assert.equal(args[1], 'put-parameter');
  assert.equal(input.Name,'/mark8ly/production/db/marketplace-migrator-url');
  assert.equal(input.Type,'SecureString');
  assert.equal(input.Value,'postgres://fixture:a%2Fb%40c@fixture.ap-south-1.rds.amazonaws.com:5432/mark8ly_marketplace_api?sslmode=require');
  assert.ok(!JSON.stringify(args).includes('a%2Fb'));
});
