// Mirrors services/*/pkg/config/ssmenv.go: SSM_ENV is "NAME=/param/path,..." (a path not
// starting with "/" or "arn:" is relative to SSM_PREFIX); each
// variable not already set is read from SSM or a plain Secrets Manager ARN through the Lambda
// extension. Values are never logged.
const EXTENSION_URL = "http://localhost:2773/systemsmanager/parameters/get";

export async function loadSsmEnv(
  spec: string | undefined = process.env.SSM_ENV,
  fetchImpl: typeof fetch = fetch,
): Promise<void> {
  if (!spec) return;
  for (const raw of spec.split(",")) {
    const entry = raw.trim();
    if (!entry) continue;
    const eq = entry.indexOf("=");
    const name = entry.slice(0, eq).trim();
    const given = entry.slice(eq + 1).trim();
    if (eq < 1 || !given) throw new Error(`ssm-env: malformed entry "${name || entry}"`);
    if (process.env[name] !== undefined) continue;
    const path = resolvePath(name, given);
    const secret = path.startsWith("arn:aws:secretsmanager:");
    const endpoint = secret
      ? `http://localhost:2773/secretsmanager/get?secretId=${encodeURIComponent(path)}`
      : `${EXTENSION_URL}?withDecryption=true&name=${encodeURIComponent(path)}`;
    const res = await fetchImpl(endpoint, {
      headers: { "X-Aws-Parameters-Secrets-Token": process.env.AWS_SESSION_TOKEN ?? "" },
      signal: AbortSignal.timeout(5000), // same limit as the Go loader
    });
    if (res.status !== 200) throw new Error(`ssm-env: ${path}: ${res.status}`);
    const body = (await res.json()) as { Parameter?: { Value?: string }; SecretString?: string };
    const value = secret ? body.SecretString : body.Parameter?.Value;
    if (!value) throw new Error(`ssm-env: ${path}: empty value`);
    process.env[name] = value;
  }
}

function resolvePath(name: string, path: string): string {
  if (path.startsWith("/") || path.startsWith("arn:")) return path;
  const prefix = (process.env.SSM_PREFIX ?? "").trim().replace(/\/$/, "");
  if (!prefix.startsWith("/")) {
    throw new Error(`ssm-env: ${name} has a path relative to SSM_PREFIX, but SSM_PREFIX is unset or not absolute`);
  }
  return `${prefix}/${path}`;
}
