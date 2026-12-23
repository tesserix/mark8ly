"use client";

/** A timestamp in the shopper's own time zone, even inside a server-rendered card. */
export function LocalTime({ iso, className }: { iso: string; className?: string }) {
  let text = iso;
  try {
    text = new Date(iso).toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
  } catch {
    // keep the raw value
  }
  // The server renders in UTC and the browser in local time; the browser's wins.
  return (
    <time dateTime={iso} className={className} suppressHydrationWarning>
      {text}
    </time>
  );
}
