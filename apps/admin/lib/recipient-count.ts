/** "1 recipient", "2,400 recipients". */
export function recipientCount(n: number): string {
  return `${n.toLocaleString()} ${n === 1 ? "recipient" : "recipients"}`;
}
