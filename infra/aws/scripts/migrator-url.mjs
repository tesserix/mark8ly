// Mirror MarketplaceMigratorUrl from sst.config.ts before migrations, including
// RDS password rotations, without a targeted Pulumi update.
import {execFileSync} from 'node:child_process';
import {mkdtempSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {pathToFileURL} from 'node:url';

function aws(args, input) {
  const dir = input && mkdtempSync(join(tmpdir(), 'migrator-'));
  try {
    if (input) {
      const path = join(dir, 'request.json');
      writeFileSync(path, JSON.stringify(input), {mode:0o600});
      args.push('--cli-input-json', 'file://' + path);
    }
    return JSON.parse(execFileSync('aws', [...args, '--region', 'ap-south-1', '--output', 'json'],
      {encoding:'utf8', stdio:['ignore','pipe','pipe']}));
  } finally {
    if (dir) rmSync(dir, {recursive:true, force:true});
  }
}

export function refresh(stage, call) {
  const prod = stage === 'production';
  const account = prod ? '838547582458' : '737498657979';
  if ((!prod && stage !== 'development') || call(['sts','get-caller-identity']).Account !== account)
    throw new Error('Unexpected migration account');
  const base = prod ? '/platform/postgres/' : '/platform/development-next/postgres/';
  const read = key => call(['ssm','get-parameter','--name',base + key]).Parameter.Value;
  const arn = read('admin-secret-arn');
  if (!arn.startsWith('arn:aws:secretsmanager:ap-south-1:' + account + ':secret:'))
    throw new Error('Unexpected database secret owner');
  const endpoint = prod ? {Address:read('endpoint'), Port:read('port')} :
    call(['rds','describe-db-instances','--db-instance-identifier',read('instance-id')]).DBInstances[0].Endpoint;
  if (!/^[a-z0-9.-]+\.ap-south-1\.rds\.amazonaws\.com$/.test(endpoint.Address) || Number(endpoint.Port) !== 5432)
    throw new Error('Unexpected database endpoint');
  const {username,password} = JSON.parse(call(['secretsmanager','get-secret-value','--secret-id',arn]).SecretString);
  if (!username || !password) throw new Error('Missing database credentials');
  const value = 'postgres://' + encodeURIComponent(username) + ':' + encodeURIComponent(password) +
    '@' + endpoint.Address + ':' + endpoint.Port + '/mark8ly_marketplace_api?sslmode=require';
  const name = '/mark8ly/' + stage + '/db/marketplace-migrator-url';
  const current = call(['ssm','get-parameter','--with-decryption','--name',name]).Parameter;
  if (current.Type !== 'SecureString') throw new Error('Expected an existing SecureString');
  if (current.Value !== value)
    call(['ssm','put-parameter'], {Name:name, Type:'SecureString', Value:value, Overwrite:true});
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { refresh(process.env.STAGE, aws); }
  catch { console.error('Could not verify or refresh the stage migrator URL'); process.exitCode = 1; }
}
