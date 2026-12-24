import {test} from 'node:test';
import assert from 'node:assert/strict';
import {handler} from './outage-page.mjs';
const MARK='x-mark8ly-maintenance';
const ev=({status='503',method='GET',uri='/shop',accept='text/html,*/*',type,maintenance,amzn}={})=>({Records:[{cf:{
 request:{method,uri,headers:accept===null?{}:{accept:[{key:'Accept',value:accept}]}},
 response:{status,statusDescription:'x',headers:{...(type?{'content-type':[{key:'Content-Type',value:type}]}:{}),...(maintenance?{[MARK]:[{key:MARK,value:'1'}]}:{}),...(amzn?{'x-amzn-errortype':[{key:'x-amzn-errortype',value:amzn}]}:{})},body:'orig'}}}]});
const untouched=async o=>{const e=ev(o);assert.equal(await handler(e),e.Records[0].cf.response);};
test('503 page request is replaced with the static page',async()=>{
 const r=await handler(ev({type:'text/plain'}));
 assert.equal(r.status,'503');
 assert.equal(r.headers['content-type'][0].value,'text/html; charset=utf-8');
 assert.equal(r.headers['cache-control'][0].value,'no-store');
 assert.equal(r.headers['retry-after'][0].value,'120');
 assert.match(r.body,/<html lang="en">/);assert.match(r.body,/We'll be right back/);
 assert.match(r.body,/This page is briefly unavailable\. Please try again in a few minutes\./);
 assert.match(r.body,/Try again/);assert.doesNotMatch(r.body,/https?:\/\//);
});
test('502 and 504 are replaced too',async()=>{
 for(const status of['502','504'])assert.equal((await handler(ev({status}))).status,'503');
});
test('app-built JSON 503 passes through',()=>untouched({type:'application/json; charset=utf-8'}));
test('/api and /_next paths pass through',async()=>{await untouched({status:'502',uri:'/api/x'});await untouched({uri:'/_next/data/x.json'});});
test('POST passes through',()=>untouched({method:'POST'}));
test('200 passes through',()=>untouched({status:'200'}));
test('504 with accept */* only passes through',()=>untouched({status:'504',accept:'*/*'}));
test('missing accept passes through',()=>untouched({accept:null}));
test('HEAD is replaced with an empty body and the same headers',async()=>{
 const r=await handler(ev({method:'HEAD'}));
 assert.equal(r.status,'503');assert.equal(r.body,'');
 assert.equal(r.headers['retry-after'][0].value,'120');
});
test('storefront maintenance page (HTML 503 marked x-mark8ly-maintenance) passes through',()=>untouched({type:'text/html; charset=utf-8',maintenance:true}));
test('Lambda throttle 429 (AWS JSON) gets the outage page',async()=>{
 const r=await handler(ev({status:'429',type:'application/json',amzn:'TooManyRequestsException'}));
 assert.equal(r.status,'503');assert.match(r.body,/We'll be right back/);
});
test('app-built 429 passes through',()=>untouched({status:'429',type:'text/html'}));
test('AWS 429 on /api passes through',()=>untouched({status:'429',uri:'/api/x',type:'application/json',amzn:'TooManyRequestsException'}));
