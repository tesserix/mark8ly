"use client";

import { useEffect, useRef, useState } from "react";

import type { SetupProgress } from "@/lib/api/marketplace-api";

const POLL_INTERVAL_MS = 30_000;

/**
 * Live store-setup progress: polls every 30s (through /api/admin so the BFF
 * session applies). Returns the latest SetupProgress, seeded with the
 * server-rendered snapshot so there is no flash of empty state.
 *
 * Polling, not the SSE stream: on AWS the API runs on Lambda with buffered
 * responses, so a stream never delivers and each attempt holds a Lambda
 * until its 30s timeout. Stops once every step is complete.
 */
export function useSetupProgress(
  storeId: string,
  initial: SetupProgress,
): SetupProgress {
  const [progress, setProgress] = useState<SetupProgress>(initial);
  const doneRef = useRef(initial.completed_steps === initial.total_steps);

  useEffect(() => {
    if (doneRef.current) return;

    let stopped = false;
    let pollTimer: ReturnType<typeof setInterval> | null = null;

    const apply = (next: SetupProgress) => {
      setProgress(next);
      if (next.completed_steps === next.total_steps) {
        doneRef.current = true;
        teardown();
      }
    };

    const teardown = () => {
      stopped = true;
      if (pollTimer) clearInterval(pollTimer);
    };

    const startPolling = () => {
      if (stopped || pollTimer) return;
      pollTimer = setInterval(async () => {
        try {
          const res = await fetch(
            `/api/admin/stores/${storeId}/setup-progress`,
            { cache: "no-store" },
          );
          if (!res.ok) return;
          apply((await res.json()) as SetupProgress);
        } catch {
          // transient network failure — next tick retries
        }
      }, POLL_INTERVAL_MS);
    };

    startPolling();
    return teardown;
  }, [storeId]);

  return progress;
}
