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
