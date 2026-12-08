import assert from 'node:assert/strict';

export const account = '737498657979';
export const region = 'ap-south-1';
export const targetVpc = 'vpc-0bdd0f13b1cb22fdd';
export const targetResource = 'db-3JVMXNZ43HN2PRVLUOVJWQSAQU';
export const databaseParameter = '/mark8ly/development/migration-canary/database-url';
export const logGroup = '/mark8ly/development/shared-canary';
const parameterArn = name => `arn:aws:ssm:${region}:${account}:parameter${name}`;
const probeImage = 'public.ecr.aws/docker/library/busybox@sha256:d82c2ab94640ded77cf76514ce6a84870761105058a4a9e51b05a8a79be97a6c';

export function buildCanary(input) {
  assert.equal(input.vpcId, targetVpc);
  assert.equal(input.resourceId, targetResource);
  assert.match(input.taskRoleArn, /^arn:aws:iam::737498657979:role\/mark8ly-development-/);
  assert.match(input.kmsKeyArn, /^arn:aws:kms:ap-south-1:737498657979:key\/[a-f0-9-]+$/);
  assert.match(input.image, /^737498657979\.dkr\.ecr\.ap-south-1\.amazonaws\.com\/[a-zA-Z0-9_./-]+@sha256:[a-f0-9]{64}$/);
  for (const env of input.worker.environment ?? []) {
    const metadata = (env.name === 'APP_SECRETS_SSM_PREFIX' && env.value === '/mark8ly/development/app-secrets')
      || (env.name === 'SHIPPING_SECRET_STORE' && env.value === 'inline');
    assert(metadata || !/(DATABASE_URL|DB_URL|DSN|PASSWORD|SECRET|TOKEN|API_KEY|ACCESS_KEY)/.test(env.name), 'Source task has plaintext credentials; refusing template');
  }
  const environment = new Map((input.worker.environment ?? []).filter(e => e.name !== 'SSM_ENV').map(e => [e.name,e.value]));
  for (const [key,value] of Object.entries({ RUN_WORKERS:'false', IN_PROCESS_SWEEPS:'false', HTTP_PORT:'8087', METRICS_PORT:'9091', MODE:'admin', DB_MAX_OPEN_CONNS:'2' })) environment.set(key,value);
  const secrets = (input.worker.secrets ?? []).filter(s => s.name !== 'DATABASE_URL').map(s => {
    assert(s.valueFrom.startsWith(parameterArn('/mark8ly/development/')), 'Cross-product secret access refused');
    return {Name:s.name,ValueFrom:s.valueFrom};
  });
  secrets.push({Name:'DATABASE_URL',ValueFrom:parameterArn(databaseParameter)});
  const resources = [...new Set(secrets.map(s=>s.ValueFrom))];
  const logging = prefix => ({ LogDriver:'awslogs', Options:{ 'awslogs-group':{Ref:'Logs'},'awslogs-region':region,'awslogs-stream-prefix':prefix } });
  const probe = 'for n in $(seq 1 90); do if wget -q -T 2 -O /dev/null http://127.0.0.1:8087/health && wget -q -T 2 -O /dev/null http://127.0.0.1:8087/ready; then echo "PASS: private shared-VPC API and database readiness"; exit 0; fi; sleep 2; done; echo "FAIL: private canary readiness"; exit 1';
  return {
    AWSTemplateFormatVersion:'2010-09-09', Description:'Mark8ly development private shared-network canary; no public traffic or workers',
    Resources:{
      Logs:{Type:'AWS::Logs::LogGroup',Properties:{LogGroupName:logGroup,RetentionInDays:7}},
      Execution:{Type:'AWS::IAM::Role',Properties:{
        AssumeRolePolicyDocument:{Version:'2012-10-17',Statement:[{Effect:'Allow',Principal:{Service:'ecs-tasks.amazonaws.com'},Action:'sts:AssumeRole'}]},
        Policies:[{PolicyName:'PrivateCanaryExecution',PolicyDocument:{Version:'2012-10-17',Statement:[
          {Effect:'Allow',Action:['ecr:GetAuthorizationToken'],Resource:'*'},
          {Effect:'Allow',Action:['ecr:BatchGetImage','ecr:GetDownloadUrlForLayer','ecr:BatchCheckLayerAvailability'],Resource:`arn:aws:ecr:${region}:${account}:repository/${input.image.split('.amazonaws.com/')[1].split('@')[0]}`},
          {Effect:'Allow',Action:['logs:CreateLogStream','logs:PutLogEvents'],Resource:`arn:aws:logs:${region}:${account}:log-group:${logGroup}:*`},
          {Effect:'Allow',Action:['ssm:GetParameters'],Resource:resources},
          {Effect:'Allow',Action:['kms:Decrypt'],Resource:input.kmsKeyArn,Condition:{StringEquals:{'kms:ViaService':`ssm.${region}.amazonaws.com`}}},
        ]}}],
      }},
      Task:{Type:'AWS::ECS::TaskDefinition',Properties:{
        Family:'mark8ly-development-shared-canary',RequiresCompatibilities:['FARGATE'],NetworkMode:'awsvpc',Cpu:'256',Memory:'512',
        RuntimePlatform:{CpuArchitecture:'ARM64',OperatingSystemFamily:'LINUX'},
        ExecutionRoleArn:{'Fn::GetAtt':['Execution','Arn']},TaskRoleArn:input.taskRoleArn,
        ContainerDefinitions:[
          {Name:'api',Image:input.image,Essential:true,Command:['/usr/local/bin/marketplace-api'],ReadonlyRootFilesystem:true,
            Environment:[...environment].map(([Name,Value])=>({Name,Value})),Secrets:secrets,LogConfiguration:logging('api')},
          {Name:'probe',Image:probeImage,Essential:true,ReadonlyRootFilesystem:true,User:'10001',
            DependsOn:[{ContainerName:'api',Condition:'START'}],Command:['sh','-ec',probe],LogConfiguration:logging('probe')},
        ],
      }},
    },
    Outputs:{TaskDefinition:{Value:{Ref:'Task'}}},
  };
}
