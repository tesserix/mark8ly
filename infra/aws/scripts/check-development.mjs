import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { AwsClient } from 'aws4fetch';
import { waitForBackendDeployment } from './ecs-deployment.mjs';

const region = 'ap-south-1';
const account = '737498657979';
const targetVpc = 'vpc-0bdd0f13b1cb22fdd';
function aws(...args) {
  try {
    return JSON.parse(execFileSync('aws', [...args, '--region', region, '--output', 'json',
      ...(process.env.AWS_ACCESS_KEY_ID ? [] : ['--profile', 'tesserix-development'])], {encoding:'utf8', stdio:['ignore','pipe','pipe']}));
  } catch { throw new Error(`AWS ${args[0]} ${args[1]} failed; diagnostics suppressed`); }
}
const parameter = name => aws('ssm','get-parameter','--name',name).Parameter.Value;
const environment = definition => Object.fromEntries((definition.environment ?? []).map(e => [e.name,e.value]));
async function response(url, status, client, init = {}) {
  const request = {redirect:'manual',signal:AbortSignal.timeout(35000),...init};
  const res = client ? await client.fetch(url,request) : await fetch(url,request);
  assert.equal(res.status,status,`Unexpected HTTP status for ${new URL(url).hostname}${new URL(url).pathname}`);
  return res;
}

try {
  const identity = aws('sts','get-caller-identity');
  assert.equal(identity.Account,account);
  assert.equal(parameter('/platform/development-next/network/vpc-id'),targetVpc);
  const group = parameter('/platform/development-next/postgres/clients/mark8ly/security-group-id');
  const credentials = process.env.AWS_ACCESS_KEY_ID ? {
    accessKeyId:process.env.AWS_ACCESS_KEY_ID,secretAccessKey:process.env.AWS_SECRET_ACCESS_KEY,sessionToken:process.env.AWS_SESSION_TOKEN,
  } : (() => {
    const c = JSON.parse(execFileSync('aws',['configure','export-credentials','--profile','tesserix-development','--format','process'],{encoding:'utf8',stdio:['ignore','pipe','pipe']}));
    return {accessKeyId:c.AccessKeyId,secretAccessKey:c.SecretAccessKey,sessionToken:c.SessionToken};
  })();
  const signed = new AwsClient({...credentials,region,service:'lambda',retries:0});
  const functions = aws('lambda','list-functions').Functions.filter(f => f.FunctionName.startsWith('mark8ly-development-Marketplace'));
  assert.equal(functions.length,2);
  let bucket;
  for (const fn of functions) {
    const config = aws('lambda','get-function-configuration','--function-name',fn.FunctionName);
    assert.equal(config.MemorySize,256);
    assert.equal(config.State,'Active');assert.equal(config.LastUpdateStatus,'Successful');
    assert.equal(config.VpcConfig.VpcId,targetVpc);assert(config.VpcConfig.SecurityGroupIds.includes(group));
    assert.equal(config.Environment.Variables.DB_MAX_OPEN_CONNS,'2');
    assert.equal(config.Environment.Variables.COGNITO_SELLER_POOL_ID,'ap-south-1_t26iTqNo4');
    assert.equal(config.Environment.Variables.COGNITO_SHOPPER_POOL_ID,'ap-south-1_XWiaZisKo');
    assert.equal(aws('lambda','get-function-concurrency','--function-name',fn.FunctionName).ReservedConcurrentExecutions,10);
    const url = aws('lambda','get-function-url-config','--function-name',fn.FunctionName);
    assert.equal(url.AuthType,'AWS_IAM');
    for (const path of ['health','ready']) {
      const result = await response(url.FunctionUrl+path,200,signed);
      assert.equal((await result.json()).status,'ok');
    }
    if (config.Environment.Variables.MODE === 'admin') await response(url.FunctionUrl+'auth/session',401,signed);
    else await response(url.FunctionUrl+'auth/customer/login',401,signed,{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'});
    bucket = config.Environment.Variables.MARKETPLACE_S3_BUCKET;
    console.log(`PASS ${config.Environment.Variables.MODE}: shared VPC, bounded connections, readiness, authorization`);
  }
  const dsn = new URL(aws('ssm','get-parameter','--name','/mark8ly/development/marketplace-api/database-url','--with-decryption').Parameter.Value);
  assert.equal(dsn.hostname,'development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com');
  assert.equal(dsn.username,'marketplace_app');assert.equal(dsn.pathname,'/mark8ly_marketplace_api');
  const clusters = aws('ecs','list-clusters').clusterArns.filter(a => a.split('/')[1]?.startsWith('mark8ly-development-'));
  assert.equal(clusters.length,1);
  const service = await waitForBackendDeployment(() => aws('ecs','describe-services','--cluster',clusters[0],'--services','Backend').services[0]);
  assert.equal(service.desiredCount,1);assert.equal(service.runningCount,1);
  assert.equal(service.deployments.length,1);assert.equal(service.deployments[0].rolloutState,'COMPLETED');
  assert(service.networkConfiguration.awsvpcConfiguration.securityGroups.includes(group));
  assert.equal(service.networkConfiguration.awsvpcConfiguration.assignPublicIp,'DISABLED');
  const task = aws('ecs','describe-task-definition','--task-definition',service.taskDefinition).taskDefinition;
  assert.equal(task.cpu,'256');assert.equal(task.memory,'512');
  const worker = task.containerDefinitions.find(c => c.name==='marketplace-workers');
  const env = environment(worker);
  assert.equal(env.RUN_WORKERS,'true');assert.equal(env.IN_PROCESS_SWEEPS,'true');assert.equal(env.DB_MAX_OPEN_CONNS,'2');
  const tasks = aws('ecs','list-tasks','--cluster',clusters[0],'--service-name','Backend').taskArns;
  assert.equal(tasks.length,1);
  const live = aws('ecs','describe-tasks','--cluster',clusters[0],'--tasks',tasks[0]).tasks[0];
  const eni = live.attachments.flatMap(a => a.details ?? []).find(d => d.name==='networkInterfaceId').value;
  assert.equal(aws('ec2','describe-network-interfaces','--network-interface-ids',eni).NetworkInterfaces[0].VpcId,targetVpc);
  console.log('PASS backend: one private task, 0.25 vCPU / 0.5 GiB, shared VPC');
  for (const host of ['dev.mark8ly.com','admin.dev.mark8ly.com','api.dev.mark8ly.com']) {
    const res = await response(`https://${host}/api/health`,200);
    assert.equal((await res.json()).status,'ok');
    console.log(`PASS https://${host}/api/health`);
  }
  const objects = aws('s3api','list-objects-v2','--bucket',bucket,'--max-keys','1').Contents;
  assert(objects?.length,'Media verification needs an existing public object');
  const key = objects[0].Key.split('/').map(encodeURIComponent).join('/');
  await response(`https://cdn.dev.mark8ly.com/${key}`,200,undefined,{method:'HEAD'});
  console.log('PASS public media through its existing CDN hostname');
} catch (error) {
  console.error(error instanceof assert.AssertionError ? error.message : 'Development verification failed; private diagnostics suppressed');
  process.exitCode = 1;
}
