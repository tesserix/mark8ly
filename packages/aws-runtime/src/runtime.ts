import { installSignedFetch } from "./signed-fetch";
import { loadSsmEnv } from "./ssm-env";

let ready: Promise<void> | null = null;

/** Loads SSM secrets and installs request signing, once per process. */
export function ensureAwsRuntime(): Promise<void> {
  // A failed load is not cached, so the next request on this instance tries again.
  ready ??= loadSsmEnv()
    .then(() => installSignedFetch())
    .catch((err: unknown) => {
      ready = null;
      // Next prefixes err.message on instrumentation failures; errors whose message is a getter
      // (DOMException, e.g. a fetch timeout) make that throw and hide the cause. Rethrow plainly.
      const e = err as { name?: unknown; message?: unknown } | null;
      const why = `${String(e?.name ?? typeof err)}: ${String(e?.message ?? err)}`;
      console.error(`aws-runtime: startup failed: ${why}`);
      throw new Error(`aws-runtime startup failed: ${why}`, { cause: err });
    });
  return ready;
}
