export const GENERIC_ERROR = "Something went wrong. Please try again.";

// shortcut: a pattern guess at "technical" text (status codes, service names,
// snake_case codes); upgrade to typed user-facing errors if one slips through.
const TECHNICAL = /(?:^|[\s(:])[45]\d\d(?=$|[\s).:,])|marketplace-api|platform-api|\bHTTP\b|\bStatus \d|Failed to fetch|NetworkError|\bPUT\b|\bGET\b|\bPOST\b|\b[a-z]+_[a-z_]+\b|^\s*[[{<]/;

/** The sentence a person may read for err, or fallback when it is technical. */
export function userMessage(err: unknown, fallback: string = GENERIC_ERROR): string {
  const msg = typeof err === "string" ? err : err instanceof Error ? err.message : "";
  return msg.trim() && !TECHNICAL.test(msg) ? msg : fallback;
}
