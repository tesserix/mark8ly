import test from 'node:test';
import assert from 'node:assert/strict';
import { lambdaSsm } from './lambda-environment.mjs';

// marketplaceSecrets as sst.config.ts builds them per stage (development reads Resend from the
// shared Secrets Manager ARN and has no Slack notices webhook).
const devResendArn = 'arn:aws:secretsmanager:ap-south-1:111111111111:secret:/shared/development/resend/api-key-AbCdEf';
const secrets = (prod) => ({
  MANAGED_SHIPPING_CONNECTIONS: 'shipping/connections',
  DATABASE_URL: 'marketplace-api/database-url',
  MARKETPLACE_INTERNAL_AUTH_SECRET: 'internal-auth-secret',
  MARKETPLACE_PLATFORM_API_SECRET: 'platform-internal-auth-secret',
  INTERNAL_AUTH_SECRET: 'platform-internal-auth-secret',
  AUDIT_INGEST_SECRET: 'audit-ingest-secret',
  MARKETPLACE_STOREFRONT_KEY: 'storefront-key',
  CUSTOMER_SESSION_SECRET: 'marketplace-api/customer-session-secret',
  ENCRYPTION_KEY: 'marketplace-api/encryption-key',
  SESSION_ENCRYPT_KEY: 'auth/session-encrypt-key',
  EMAIL_OTP_PEPPER: 'auth/email-otp-pepper',
  STRIPE_BILLING_SECRET_KEY: 'stripe/billing-secret-key',
  STRIPE_BILLING_WEBHOOK_SECRET: 'stripe/billing-webhook-secret',
  RESEND_API_KEY: prod ? 'resend/api-key' : devResendArn,
  RESEND_WEBHOOK_SECRET: 'resend/webhook-secret',
  ...(prod ? { SLACK_WEBHOOK_URL: 'slack/notices-webhook' } : {}),
  GOOGLE_CLIENT_ID: 'google/client-id',
  GOOGLE_CLIENT_SECRET: 'google/client-secret',
});

// The previous asLambdaSsm: every entry carried the full prefix.
const absolute = (prefix, s) =>
  Object.fromEntries(Object.entries(s).map(([k, v]) => [k, v.startsWith('arn:') ? v : `${prefix}/${v}`]));

// Same rule as ssmenv.go and ssm-env.ts.
const resolve = ({ SSM_PREFIX, SSM_ENV }) => Object.fromEntries(SSM_ENV.split(',').map(pair => {
  const [name, path] = pair.split(/=(.*)/s);
  return [name, path.startsWith('/') || path.startsWith('arn:') ? path : `${SSM_PREFIX}/${path}`];
}));

for (const stage of ['production', 'development']) {
  test(`${stage} SSM_ENV relative paths resolve to the same absolute parameters`, () => {
    const prefix = `/mark8ly/${stage}`;
    const s = secrets(stage === 'production');
    const env = lambdaSsm(prefix, s);
    assert.equal(env.SSM_PREFIX, prefix);
    assert.deepEqual(resolve(env), absolute(prefix, s));
    assert.ok(!env.SSM_ENV.includes(`=${prefix}/`), 'no entry repeats the prefix');
    const before = Object.entries(absolute(prefix, s)).map(([k, v]) => `${k}=${v}`).join(',');
    assert.ok(JSON.stringify(env).length < JSON.stringify({ SSM_ENV: before }).length);
  });
}
