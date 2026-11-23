type FormatMoneyOptions = {
  /** Omit the fraction when it is zero: $64,000 instead of $64,000.00. Non-zero cents are still shown. */
  trimZeroFraction?: boolean
}

/** Format integer minor units (cents) as currency. Never do float math on prices. */
export function formatMoney(
  amountCents: number,
  currency = 'USD',
  locale?: string,
  { trimZeroFraction = false }: FormatMoneyOptions = {},
): string {
  if (!Number.isSafeInteger(amountCents)) {
    throw new RangeError('amountCents must be a safe integer')
  }
  let formatter = new Intl.NumberFormat(locale, { style: 'currency', currency })
  const digits = formatter.resolvedOptions().maximumFractionDigits ?? 2
  const unit = 10 ** digits
  if (trimZeroFraction && amountCents % unit === 0) {
    formatter = new Intl.NumberFormat(locale, {
      style: 'currency',
      currency,
      minimumFractionDigits: 0,
      maximumFractionDigits: 0,
    })
  }
  return formatter.format(amountCents / unit)
}
