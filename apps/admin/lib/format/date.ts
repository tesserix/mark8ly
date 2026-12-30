/**
 * Date formatting utilities.
 *
 * Uses Intl.DateTimeFormat for locale-aware formatting without pulling in
 * a heavy date library dependency. All billing period dates are rendered
 * with the en-GB locale (day-first, spelled-out month) per the plan spec.
 */

const BILLING_DATE_FORMAT: Intl.DateTimeFormatOptions = {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
}

/**
 * Format an ISO date string (or Date) into the billing display format:
 * "18 April 2027"
 *
 * Returns an empty string for null/undefined input so callers can safely
 * inline without conditional guards.
 */
export function formatBillingDate(
  input: string | Date | null | undefined,
): string {
  if (!input) return ''
  const date = typeof input === 'string' ? new Date(input) : input
  if (isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('en-GB', BILLING_DATE_FORMAT).format(date)
}

/**
 * Format a timestamp in the store's own timezone, day first:
 * "24 Dec 2026" (date) or "24 Dec 2026, 11:30 am" (dateTime).
 * Falls back to the viewer's timezone when the store has none.
 */
export function formatStoreDate(
  input: string | Date | null | undefined,
  timeZone?: string | null,
  withTime = false,
): string {
  if (!input) return ''
  const date = typeof input === 'string' ? new Date(input) : input
  if (isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('en-GB', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    ...(withTime ? { hour: 'numeric', minute: '2-digit', hour12: true } : {}),
    timeZone: timeZone || undefined,
  }).format(date)
}

// Milliseconds the zone is ahead of UTC at that instant.
function zoneOffset(ms: number, timeZone: string): number {
  const p: Record<string, string> = Object.fromEntries(
    new Intl.DateTimeFormat('en-US', {
      timeZone,
      hourCycle: 'h23',
      year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', second: '2-digit',
    }).formatToParts(ms).map((x) => [x.type, x.value]),
  )
  const n = (k: string) => Number(p[k])
  const wall = Date.UTC(n('year'), n('month') - 1, n('day'), n('hour'), n('minute'), n('second'))
  return wall - Math.floor(ms / 1000) * 1000
}

/**
 * Turn a date-time picker value ("2027-02-28T23:59") into an ISO instant,
 * reading it as the store's wall clock rather than the viewer's.
 * Falls back to the viewer's timezone when the store has none.
 */
export function storeLocalToISO(local: string, timeZone?: string | null): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(local)
  if (!m) return ''
  if (!timeZone) return new Date(local).toISOString()
  const [, y, mo, d, h, mi, s] = m.map(Number) as number[]
  const asUTC = Date.UTC(y!, mo! - 1, d!, h!, mi!, s || 0)
  let t = asUTC - zoneOffset(asUTC, timeZone)
  // Second pass picks up a DST change between the guess and the answer.
  t = asUTC - zoneOffset(t, timeZone)
  return new Date(t).toISOString()
}
