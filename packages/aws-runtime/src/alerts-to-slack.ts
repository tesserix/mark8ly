// SNS (CloudWatch alarm state changes) -> Slack incoming webhook. AWS Chatbot is denied by the
// org SCP in member accounts, so alarms reach Slack through this function.
//
// Env: STAGE, SLACK_WEBHOOK_URL (via SSM_ENV).

import { loadSsmEnv } from "./ssm-env";

interface SnsEvent {
  Records: { Sns: { Message: string; Subject?: string | null } }[];
}

interface Alarm {
  AlarmName?: string;
  NewStateValue?: string;
  NewStateReason?: string;
  AlarmDescription?: string | null;
}

/** Slack text for one SNS message; non-alarm messages are passed through as-is. */
export function formatAlert(stage: string, message: string, subject?: string | null): string {
  let alarm: Alarm;
  try {
    alarm = JSON.parse(message) as Alarm;
  } catch {
    return `[mark8ly ${stage}] ${subject ?? "notification"}: ${message}`;
  }
  if (!alarm.AlarmName) return `[mark8ly ${stage}] ${subject ?? "notification"}: ${message}`;
  const icon = alarm.NewStateValue === "ALARM" ? ":red_circle:" : alarm.NewStateValue === "OK" ? ":large_green_circle:" : ":grey_question:";
  const lines = [`${icon} *[mark8ly ${stage}] ${alarm.AlarmName}* is ${alarm.NewStateValue}`];
  // The description says what is wrong; on recovery it would read as a fresh failure.
  if (alarm.NewStateValue !== "OK") {
    if (alarm.AlarmDescription) lines.push(alarm.AlarmDescription);
    if (alarm.NewStateReason) lines.push(`_${alarm.NewStateReason}_`);
  }
  return lines.join("\n");
}

export async function handler(event: SnsEvent): Promise<void> {
  await loadSsmEnv();
  const stage = process.env.STAGE ?? "unknown";
  for (const r of event.Records) {
    const res = await fetch(process.env.SLACK_WEBHOOK_URL!, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text: formatAlert(stage, r.Sns.Message, r.Sns.Subject) }),
      signal: AbortSignal.timeout(5000),
    });
    // Throwing makes SNS retry instead of dropping the alert.
    if (!res.ok) throw new Error(`alerts-to-slack: slack ${res.status}`);
  }
}
