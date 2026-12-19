// A new courier fee and the last service's tax must never appear together.
export function checkoutEstimate(
  beforeTax: number,
  tax: number | null,
  giftCard: number,
  taxLoading: boolean,
) {
  if (taxLoading) return { total: null, giftCardDeduction: 0 };
  const amount = beforeTax + (tax ?? 0);
  const giftCardDeduction = Math.min(giftCard, Math.max(0, amount));
  return { total: amount - giftCardDeduction, giftCardDeduction };
}
