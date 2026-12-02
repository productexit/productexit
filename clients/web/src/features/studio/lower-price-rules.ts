import { moneyTextToCents } from '../../lib/format'
import { formatMoney } from '../../lib/money'

/**
 * Checks a typed price against the current asking price. Returns the new price
 * in cents, or an error message. Whole-currency text with optional cents.
 */
export function validateLowerPrice(
  text: string,
  currentCents: number,
  currency: string,
): { cents: number; error?: undefined } | { cents?: undefined; error: string } {
  const cents = moneyTextToCents(text)
  if (cents === null || cents <= 0) return { error: 'Enter a price, for example 9,500 or 9,500.50.' }
  if (cents >= currentCents) {
    return { error: `The new price must be lower than the current ${formatMoney(currentCents, currency)}. Prices can only go down.` }
  }
  return { cents }
}
