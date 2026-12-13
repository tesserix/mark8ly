export function validateLambdaEnvironment(variables) {
  const bytes = Object.entries(variables).reduce((total, [key, value]) =>
    total + Buffer.byteLength(key, 'utf8') + Buffer.byteLength(value, 'utf8'), 0);
  if (bytes > 4096) throw new Error(`Lambda environment is ${bytes} bytes; AWS permits 4096`);
  return variables;
}
