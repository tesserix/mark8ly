// Lambda@Edge receives headers only; original request bodies remain untouched.
export function createOriginProofHandler(loadProof, now = Date.now) {
  let proof, expires = 0, pending;
  async function currentProof() {
    if (proof && now() < expires) return proof;
    pending ??= Promise.resolve().then(loadProof).then(value => {
      if (typeof value !== 'string' || value.length !== 64) throw new Error('origin unavailable');
      proof = value;
      expires = now() + 300000;
      return proof;
    }).finally(() => { pending = undefined; });
    return pending;
  }
  return async event => {
    try {
      const value = await currentProof();
      const request = event.Records[0].cf.request;
      request.headers['x-mark8ly-origin'] = [{ key: 'X-Mark8ly-Origin', value }];
      request.headers['x-mark8ly-viewer-ip'] = [{ key: 'X-Mark8ly-Viewer-IP', value: request.clientIp }];
      request.headers['x-forwarded-for'] = [{ key: 'X-Forwarded-For', value: request.clientIp }];
      return request;
    } catch {
      return {status:'503',statusDescription:'Service Unavailable',headers:{'cache-control':[{key:'Cache-Control',value:'no-store'}]},body:'Service temporarily unavailable.'};
    }
  };
}

async function loadProof() {
  const { AwsClient } = await import('aws4fetch');
  const client = new AwsClient({accessKeyId:process.env.AWS_ACCESS_KEY_ID,secretAccessKey:process.env.AWS_SECRET_ACCESS_KEY,sessionToken:process.env.AWS_SESSION_TOKEN,service:'ssm',region:'ap-south-1',retries:0});
  const response = await client.fetch('https://ssm.ap-south-1.amazonaws.com/', {
    method:'POST',headers:{'Content-Type':'application/x-amz-json-1.1','X-Amz-Target':'AmazonSSM.GetParameter'},
    body:JSON.stringify({Name:process.env.ORIGIN_GUARD_PARAMETER,WithDecryption:true}),signal:AbortSignal.timeout(8000),
  });
  if (!response.ok) throw new Error('origin unavailable');
  const result = await response.json();
  return result.Parameter?.Value;
}

export const handler = createOriginProofHandler(loadProof);
