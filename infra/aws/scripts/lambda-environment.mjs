// AWS measures a function's environment as its JSON-serialised variables (quotes, colons,
// commas and braces included), not the sum of key and value bytes.
export function validateLambdaEnvironment(variables) {
  const bytes = Buffer.byteLength(JSON.stringify(variables), 'utf8');
  if (bytes > 4096) throw new Error(`Lambda environment is ${bytes} bytes; AWS permits 4096`);
  return variables;
}

// SSM_ENV entries are NAME=<path relative to SSM_PREFIX>; ARNs stay whole. The readers
// (marketplace-api pkg/config/ssmenv.go, packages/aws-runtime/src/ssm-env.ts) resolve them.
export function lambdaSsm(prefix, secrets) {
  return {
    SSM_PREFIX: prefix,
    SSM_ENV: Object.entries(secrets).map(([name, path]) => `${name}=${path}`).join(','),
  };
}
