import test from 'node:test';
import assert from 'node:assert/strict';
import {execFile, spawnSync} from 'node:child_process';
import {createServer} from 'node:http';
import {mkdtempSync, readdirSync, rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';

const aws = spawnSync('aws', ['--version']);
test('AWS CLI sends registration input to a fake ECS endpoint and removes it', {skip: aws.status !== 0}, async () => {
  const dir = mkdtempSync(join(tmpdir(), 'task-test-'));
  let body = '';
  const server = createServer((req, res) => {
    req.on('data', data => { body += data; });
    req.on('end', () => res.end('{"taskDefinition":{"taskDefinitionArn":"fixture-arn"}}'));
  });
  try {
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    const script = fileURLToPath(new URL('./register-migration-task.sh', import.meta.url));
    const options = {
      env: {PATH: process.env.PATH, TMPDIR: dir, AWS_EC2_METADATA_DISABLED: 'true', AWS_REGION: 'ap-south-1',
        AWS_CONFIG_FILE: '/dev/null', AWS_SHARED_CREDENTIALS_FILE: '/dev/null'},
    };
    const run = input => new Promise((resolve, reject) => {
      const child = execFile('bash', [script, '--endpoint-url', 'http://127.0.0.1:' + server.address().port, '--no-sign-request'],
        options, (error, stdout) => error ? reject(error) : resolve(stdout.trim()));
      child.stdin.end(input);
    });
    const fixture = {family:'fixture', containerDefinitions:[]};
    assert.equal(await run(JSON.stringify(fixture)), 'fixture-arn');
    assert.deepEqual(JSON.parse(body), fixture);
    await assert.rejects(run('bad input'));
    assert.deepEqual(readdirSync(dir), []);
  } finally {
    server.close();
    rmSync(dir, {recursive:true, force:true});
  }
});
