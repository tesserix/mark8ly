import {randomUUID} from 'node:crypto';
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {refresh} from './migrator-url.mjs';

test('refreshes only the configured stage migrator with encoded credentials', () => {
  const calls = [];
  const username = randomUUID();
  const password = randomUUID() + '/@';
  const fake = (args, input) => {
    calls.push([args,input]);
    if (args[0] === 'sts') return {Account:'838547582458'};
    if (args[0] === 'secretsmanager') return {SecretString:JSON.stringify({username,password})};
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
  const uri = new URL(input.Value);
  assert.equal(uri.protocol, 'postgres:');
  assert.equal(uri.username, username);
  assert.equal(uri.password, encodeURIComponent(password));
  assert.equal(uri.host, 'fixture.ap-south-1.rds.amazonaws.com:5432');
  assert.equal(uri.pathname, '/mark8ly_marketplace_api');
  assert.equal(uri.searchParams.get('sslmode'), 'require');
  assert.ok(!JSON.stringify(args).includes(encodeURIComponent(password)));
});
