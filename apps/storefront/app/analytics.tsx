"use client";

import { useEffect, useState } from "react";

import { initPostHog, setAnalyticsStore } from "@/lib/posthog";

interface AnalyticsConfig {
  posthogKey: string | null;
  posthogHost: string | null;
  posthogEnvironment?: string | null;
}

// PostHog Cloud (EU). Pages are prerendered at build time,
// so the config the Helm chart injects into the pod has to be read from the
// route handler at runtime. A missing key leaves that tool off.
export function Analytics({ storeId }: { storeId?: string | null }) {
  const [config, setConfig] = useState<AnalyticsConfig | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetch("/api/analytics-config")
      .then((response) => (response.ok ? response.json() : null))
      .then((loaded) => {
        if (!cancelled) setConfig(loaded);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (config?.posthogKey && config.posthogHost) {
      initPostHog(config.posthogKey, config.posthogHost, config.posthogEnvironment);
      setAnalyticsStore(storeId);
    }
  }, [config, storeId]);

  return null;
}
