import { spawnSync } from 'node:child_process';
import assert from 'node:assert/strict';
import { mkdirSync, writeFileSync, mkdtempSync, rmSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';
import { account, region, targetVpc, targetResource, databaseParameter, buildCanary } from './shared-canary.mjs';

function aws(args, input, raw = false) {
  // CLI 2.43 reads --cli-input-json files twice; only nonsecret request metadata uses a file.
  const directory = input !== undefined && !raw ? mkdtempSync(join(tmpdir(), 'mark8ly-canary-')) : undefined;
  try {
    if (directory) {
      const file = join(directory, 'request.json');
      writeFileSync(file, JSON.stringify(input), {mode:0o600});
      args = args.map(arg => arg === 'file:///dev/stdin' ? `file://${file}` : arg);
    }
    const result = spawnSync('aws', [...args, '--region', region, ...(process.env.AWS_ACCESS_KEY_ID ? [] : ['--profile','tesserix-development']), '--output','json'],
      { encoding:'utf8', input:raw ? input : undefined, maxBuffer:16*1024*1024 });
    if (result.status !== 0) throw new Error(`AWS ${args[0]} ${args[1]} failed; diagnostics suppressed`);
    return result.stdout.trim() ? JSON.parse(result.stdout) : {};
  } finally {
    if (directory) rmSync(directory, {recursive:true,force:true});
  }
}

const parameter = name => aws(['ssm','get-parameter','--name',name]).Parameter.Value;
const identity = aws(['sts','get-caller-identity']);
assert.equal(identity.Account, account);
console.log(JSON.stringify({account, principal:identity.Arn, region, target:'Mark8ly private shared-development canary'}));

const source = aws(['rds','describe-db-instances','--db-instance-identifier','development-dbinstance']).DBInstances[0];
const target = aws(['rds','describe-db-instances','--db-instance-identifier','development-shared-postgres']).DBInstances[0];
assert.equal(source.DbiResourceId, 'db-INTIDZYQMZQ65HSYHGPVRMOYII');
assert.equal(source.DBSubnetGroup.VpcId, 'vpc-00fc458c02b82ce74');
assert.equal(target.DbiResourceId, targetResource);
assert.equal(target.DBSubnetGroup.VpcId, targetVpc);
assert.equal(target.PubliclyAccessible, false);
assert.equal(target.StorageEncrypted, true);
assert.equal(target.DBInstanceStatus, 'available');
assert.equal(parameter('/platform/development-next/network/vpc-id'), targetVpc);
const subnets = parameter('/platform/development-next/network/private-subnet-ids').split(',');
const group = parameter('/platform/development-next/postgres/clients/mark8ly/security-group-id');
const subnetRows = aws(['ec2','describe-subnets','--subnet-ids',...subnets]).Subnets;
assert.equal(subnetRows.length, subnets.length);
assert(subnetRows.every(s=>s.VpcId===targetVpc && !s.MapPublicIpOnLaunch));
assert.equal(aws(['ec2','describe-security-groups','--group-ids',group]).SecurityGroups[0].VpcId,targetVpc);

const clusters = aws(['ecs','list-clusters']).clusterArns.filter(a=>a.split('/')[1]?.startsWith('mark8ly-development-'));
assert.equal(clusters.length,1,'Select one exact Mark8ly development cluster');
const cluster = clusters[0];
const services = aws(['ecs','list-services','--cluster',cluster]).serviceArns.filter(a=>a.endsWith('/Backend'));
assert.equal(services.length,1);
const service = aws(['ecs','describe-services','--cluster',cluster,'--services',services[0]]).services[0];
const definition = aws(['ecs','describe-task-definition','--task-definition',service.taskDefinition]).taskDefinition;
assert.equal(definition.runtimePlatform.cpuArchitecture,'ARM64');
const worker = definition.containerDefinitions.find(c=>c.name==='marketplace-workers');
assert(worker,'Expected the existing worker container');
let image = worker.image;
if (!image.includes('@sha256:')) {
  const parsed = image.match(/^737498657979\.dkr\.ecr\.ap-south-1\.amazonaws\.com\/(.+):([^:]+)$/);
  assert(parsed,'Use only the existing development registry');
  const digest = aws(['ecr','describe-images','--repository-name',parsed[1],'--image-ids',`imageTag=${parsed[2]}`]).imageDetails[0].imageDigest;
  image = `${image.slice(0,image.lastIndexOf(':'))}@${digest}`;
}
const kmsKeyArn = aws(['kms','describe-key','--key-id','alias/aws/ssm']).KeyMetadata.Arn;
const template = buildCanary({vpcId:targetVpc,resourceId:targetResource,kmsKeyArn,taskRoleArn:definition.taskRoleArn,image,worker});

const original = aws(['ssm','get-parameter','--name','/mark8ly/development/marketplace-api/database-url','--with-decryption']).Parameter.Value;
const database = new URL(original);
assert(['postgres:','postgresql:'].includes(database.protocol));
assert.equal(database.hostname,source.Endpoint.Address);
assert.equal(database.pathname,'/mark8ly_marketplace_api');
assert.equal(database.username,'marketplace_app');
assert.equal(database.searchParams.get('sslmode'),'require');
database.hostname = target.Endpoint.Address;
aws(['ssm','put-parameter','--name',databaseParameter,'--type','SecureString','--overwrite','--value','file:///dev/stdin'],database.toString(),true);

const stackName = 'mark8ly-development-shared-canary';
const existing = aws(['cloudformation','list-stacks']).StackSummaries.find(s=>s.StackName===stackName && s.StackStatus!=='DELETE_COMPLETE');
if (!existing) {
  aws(['cloudformation','create-stack','--cli-input-json','file:///dev/stdin'],{
    StackName:stackName,TemplateBody:JSON.stringify(template),Capabilities:['CAPABILITY_IAM'],
    Tags:[{Key:'product',Value:'mark8ly'},{Key:'environment',Value:'development'},{Key:'purpose',Value:'shared-network-canary'}],
  });
  console.log('Creating the isolated canary task definition and execution role');
  aws(['cloudformation','wait','stack-create-complete','--stack-name',stackName]);
} else {
  assert.equal(existing.StackStatus,'CREATE_COMPLETE','Existing canary stack needs a reviewed update');
  const deployed = aws(['cloudformation','get-template','--stack-name',stackName]).TemplateBody;
  assert.deepEqual(typeof deployed==='string'?JSON.parse(deployed):deployed,template,'Canary inputs changed; review before updating its stack');
}
const stack = aws(['cloudformation','describe-stacks','--stack-name',stackName]).Stacks[0];
const taskDefinition = stack.Outputs.find(o=>o.OutputKey==='TaskDefinition').OutputValue;
const task = aws(['ecs','run-task','--cli-input-json','file:///dev/stdin'],{
  cluster,taskDefinition,launchType:'FARGATE',count:1,startedBy:'mark8ly-shared-development-check',
  networkConfiguration:{awsvpcConfiguration:{subnets,securityGroups:[group],assignPublicIp:'DISABLED'}},
});
assert.equal(task.failures?.length??0,0,'Canary could not be scheduled');
assert.equal(task.tasks.length,1);
const taskArn = task.tasks[0].taskArn;
console.log('Private canary started with workers disabled and no public IP');
aws(['ecs','wait','tasks-stopped','--cluster',cluster,'--tasks',taskArn]);
const stopped = aws(['ecs','describe-tasks','--cluster',cluster,'--tasks',taskArn]).tasks[0];
const probe = stopped.containers.find(c=>c.name==='probe');
const success = probe?.exitCode===0;
const proof = {capturedAt:new Date().toISOString(),account,region,sourceResource:source.DbiResourceId,targetResource,targetVpc,image,cluster,taskDefinition,taskArn,
  sourceTaskDefinition:service.taskDefinition,probeExitCode:probe?.exitCode??null,success};
const directory = join(homedir(),'.local/state/tesserix-parallel-dev/2026-12-08/mark8ly-cutover');
mkdirSync(directory,{recursive:true,mode:0o700});writeFileSync(join(directory,'canary-proof.json'),JSON.stringify(proof,null,2),{mode:0o600});
assert(success,'Private canary failed; inspect protected canary logs before any cutover');
console.log(JSON.stringify({success,targetVpc,targetResource,taskArn,proof:join(directory,'canary-proof.json')}));
