const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>We'll be right back</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#F7F4EE;color:#1F1B16;font:16px/1.6 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:30rem;padding:2rem 1.5rem;text-align:center}
h1{font:600 2rem/1.2 Georgia,"Times New Roman",serif;margin:0 0 1rem}
p{margin:0 0 1.5rem}
a{display:inline-block;padding:.75rem 1.5rem;border-radius:.5rem;background:#1F1B16;color:#F7F4EE;text-decoration:none;font-weight:600}
a:focus-visible{outline:3px solid #8A5A00;outline-offset:2px}
</style></head><body><main>
<h1>We'll be right back</h1>
<p>This page is briefly unavailable. Please try again in a few minutes.</p>
<a href="">Try again</a>
</main></body></html>`;

// An app-built error passes through: JSON (our API and /api proxies), or HTML marked
// x-mark8ly-maintenance (the storefront's own "back soon" page, #1576).
// An AWS-built error (x-amzn-errortype, e.g. Lambda TooManyRequestsException 429) is
// infrastructure, not the app, so it gets the page even though its body is JSON.
export async function handler(event) {
  const { request, response } = event.Records[0].cf;
  const type = response.headers['content-type']?.[0]?.value ?? '';
  if (response.headers['x-mark8ly-maintenance']) return response;
  const fromAws = Boolean(response.headers['x-amzn-errortype']);
  const accept = request.headers.accept?.map(h => h.value).join(',') ?? '';
  const statuses = fromAws ? ['429', '500', '502', '503', '504'] : ['502', '503', '504'];
  if (!statuses.includes(String(response.status))
    || !['GET', 'HEAD'].includes(request.method)
    || request.uri.startsWith('/api/') || request.uri.startsWith('/_next/')
    || !accept.includes('text/html')
    || (type.includes('application/json') && !fromAws)) return response;
  return {
    status: '503', statusDescription: 'Service Unavailable',
    headers: {
      'content-type': [{ key: 'Content-Type', value: 'text/html; charset=utf-8' }],
      'cache-control': [{ key: 'Cache-Control', value: 'no-store' }],
      'retry-after': [{ key: 'Retry-After', value: '120' }],
    },
    body: request.method === 'HEAD' ? '' : PAGE,
  };
}
