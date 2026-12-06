import { installSignedFetch } from "./signed-fetch";
import { loadSsmEnv } from "./ssm-env";

let ready: Promise<void> | null = null;

/** Loads SSM secrets and installs request signing, once per process. */
export function ensureAwsRuntime(): Promise<void> {
  // A failed load is not cached, so the next request on this instance tries again.
  ready ??= loadSsmEnv()
    .then(() => installSignedFetch())
    .catch((err) => {
      ready = null;
      throw err;
    });
  return ready;
}
