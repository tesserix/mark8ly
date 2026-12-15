// Scheduled probe of the public sites. Each run writes one CloudWatch metric per target
// (namespace mark8ly/Uptime, metric Up, 1 or 0) through the embedded metric format: a JSON
// log line CloudWatch turns into a metric, so the function needs no CloudWatch permission.
// The alarms treat missing data as down, so a checker that stops running also alerts.
//
// Env: UPTIME_TARGETS = "name=https://url,name2=https://url2", STAGE.

export interface Target {
  name: string;
  url: string;
}

/** Parses UPTIME_TARGETS; ignores blank or malformed entries. */
export function parseTargets(spec: string | undefined): Target[] {
  return (spec ?? "")
    .split(",")
    .map((pair) => {
      const i = pair.indexOf("=");
      return i > 0 ? { name: pair.slice(0, i).trim(), url: pair.slice(i + 1).trim() } : null;
    })
    .filter((t): t is Target => !!t && !!t.name && t.url.startsWith("https://"));
}

/** One EMF log record for a probe result. */
export function metricRecord(stage: string, target: string, up: boolean, ms: number, now = Date.now()): string {
  return JSON.stringify({
    _aws: {
      Timestamp: now,
      CloudWatchMetrics: [
        {
          Namespace: "mark8ly/Uptime",
          Dimensions: [["Stage", "Target"]],
          Metrics: [{ Name: "Up", Unit: "Count" }, { Name: "LatencyMs", Unit: "Milliseconds" }],
        },
      ],
    },
    Stage: stage,
    Target: target,
    Up: up ? 1 : 0,
    LatencyMs: ms,
  });
}

async function probe(t: Target): Promise<{ up: boolean; ms: number; detail: string }> {
  const start = Date.now();
  try {
    const res = await fetch(t.url, {
      redirect: "manual",
      headers: { "User-Agent": "mark8ly-uptime-check" },
      signal: AbortSignal.timeout(10_000),
    });
    return { up: res.status >= 200 && res.status < 300, ms: Date.now() - start, detail: `status ${res.status}` };
  } catch (e) {
    return { up: false, ms: Date.now() - start, detail: e instanceof Error ? e.name : "error" };
  }
}

export async function handler(): Promise<void> {
  const stage = process.env.STAGE ?? "unknown";
  const targets = parseTargets(process.env.UPTIME_TARGETS);
  const results = await Promise.all(targets.map(async (t) => ({ t, r: await probe(t) })));
  for (const { t, r } of results) {
    console.log(metricRecord(stage, t.name, r.up, r.ms));
    if (!r.up) console.warn(`uptime-check: ${t.name} down (${r.detail}, ${r.ms} ms)`);
  }
}
