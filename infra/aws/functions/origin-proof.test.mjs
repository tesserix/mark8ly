import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createOriginProofHandler} from './origin-proof.mjs';
const event=()=>({Records:[{cf:{request:{clientIp:'203.0.113.10',headers:{'x-mark8ly-origin':[{value:'forged'}]},method:'POST',uri:'/api/synthetic'}}}]});
test('loads the origin proof at runtime, replaces spoofed headers and preserves requests',async()=>{
 let calls=0;const proof='synthetic'.padEnd(64,'p');
 const handler=createOriginProofHandler(async()=>{calls++;return proof;});
 const request=await handler(event());
 assert.equal(request.headers['x-mark8ly-origin'][0].value,proof);
 assert.equal(request.headers['x-mark8ly-viewer-ip'][0].value,'203.0.113.10');
 assert.equal(request.headers['x-forwarded-for'][0].value,'203.0.113.10');
 assert.equal(request.method,'POST');assert.equal(request.uri,'/api/synthetic');
 await handler(event());assert.equal(calls,1);
});
test('failed SSM reads deny origin access without returning private errors and recover',async()=>{
 let fail=true;const handler=createOriginProofHandler(async()=>{if(fail)throw new Error('private provider detail');return 'synthetic'.padEnd(64,'p');});
 const response=await handler(event());assert.equal(response.status,'503');assert.ok(!JSON.stringify(response).includes('private'));
 fail=false;assert.equal((await handler(event())).method,'POST');
});
test('concurrent cold requests share one SSM lookup and refreshed proof replaces expired cache',async()=>{
 let calls=0,now=0;const handler=createOriginProofHandler(async()=>{calls++;return String(calls).repeat(64);},()=>now);
 await Promise.all([handler(event()),handler(event()),handler(event())]);assert.equal(calls,1);
 now=300001;const request=await handler(event());assert.equal(calls,2);assert.equal(request.headers['x-mark8ly-origin'][0].value,'2'.repeat(64));
});

test('a bounded cold SSM lookup can complete after three seconds',async t=>{
 const originalFetch=globalThis.fetch, originalTimeout=AbortSignal.timeout;
 const keys=['AWS_ACCESS_KEY_ID','AWS_SECRET_ACCESS_KEY','AWS_SESSION_TOKEN','ORIGIN_GUARD_PARAMETER'];
 const prior=Object.fromEntries(keys.map(key=>[key,process.env[key]]));
 Object.assign(process.env,{AWS_ACCESS_KEY_ID:'synthetic-access',AWS_SECRET_ACCESS_KEY:'synthetic-secret',AWS_SESSION_TOKEN:'synthetic-session',ORIGIN_GUARD_PARAMETER:'/mark8ly/synthetic/origin-guard'});
 t.mock.timers.enable({apis:['Date','setTimeout'],now:0});
 AbortSignal.timeout=milliseconds=>{const controller=new AbortController();setTimeout(()=>controller.abort(new Error('synthetic timeout')),milliseconds);return controller.signal;};
 let started;
 const fetchStarted=new Promise(resolve=>{started=resolve;});
 globalThis.fetch=async(input,init)=>{
  const request=new Request(input,init);
  return new Promise((resolve,reject)=>{
   request.signal.addEventListener('abort',()=>reject(new Error('synthetic timeout')),{once:true});
   setTimeout(()=>resolve(new Response(JSON.stringify({Parameter:{Value:'synthetic'.padEnd(64,'p')}}),{status:200})),3500);
   started();
  });
 };
 try {
  const {handler}=await import('./origin-proof.mjs?slow-ssm');
  const response=handler(event());
  await fetchStarted;
  t.mock.timers.tick(3500);
  assert.equal((await response).method,'POST');
 } finally {
  globalThis.fetch=originalFetch;AbortSignal.timeout=originalTimeout;t.mock.timers.reset();
  for(const key of keys){if(prior[key]===undefined)delete process.env[key];else process.env[key]=prior[key];}
 }
});

test('an unresponsive SSM dependency still fails closed within the budget',async t=>{
 const originalFetch=globalThis.fetch,originalTimeout=AbortSignal.timeout;
 const keys=['AWS_ACCESS_KEY_ID','AWS_SECRET_ACCESS_KEY','AWS_SESSION_TOKEN','ORIGIN_GUARD_PARAMETER'];
 const prior=Object.fromEntries(keys.map(key=>[key,process.env[key]]));
 Object.assign(process.env,{AWS_ACCESS_KEY_ID:'synthetic-access',AWS_SECRET_ACCESS_KEY:'synthetic-secret',AWS_SESSION_TOKEN:'synthetic-session',ORIGIN_GUARD_PARAMETER:'/mark8ly/synthetic/origin-guard'});
 t.mock.timers.enable({apis:['setTimeout']});
 AbortSignal.timeout=milliseconds=>{const controller=new AbortController();setTimeout(()=>controller.abort(new Error('private synthetic timeout')),milliseconds);return controller.signal;};
 let started;const fetchStarted=new Promise(resolve=>{started=resolve;});
 globalThis.fetch=async(input,init)=>new Promise((_resolve,reject)=>{const request=new Request(input,init);request.signal.addEventListener('abort',()=>reject(new Error('private synthetic timeout')),{once:true});started();});
 try {
  const {handler}=await import('./origin-proof.mjs?unresponsive-ssm');
  const response=handler(event());await fetchStarted;t.mock.timers.tick(8000);
  const result=await response;assert.equal(result.status,'503');assert.ok(!JSON.stringify(result).includes('private'));
 } finally {
  globalThis.fetch=originalFetch;AbortSignal.timeout=originalTimeout;t.mock.timers.reset();
  for(const key of keys){if(prior[key]===undefined)delete process.env[key];else process.env[key]=prior[key];}
 }
});
