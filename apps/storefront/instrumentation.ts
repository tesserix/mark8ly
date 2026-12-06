// On AWS (SSM_ENV / API_SIGV4_HOSTS set by infra/aws), load secrets from SSM and
// sign server-side calls to the IAM-only API function URLs. No-op on GKE.
export async function register() {
  if (process.env.SSM_ENV || process.env.API_SIGV4_HOSTS) {
    const { ensureAwsRuntime } = await import("@repo/aws-runtime");
    await ensureAwsRuntime();
  }
}
