import { money } from '../../lib/format'

/**
 * Which offers open a letter of intent whatever the listing's own setting. The
 * limit is the server's, in the listing's currency. 0 means it has no exchange
 * rate to compare with, so every offer opens one.
 */
export function loiRule(thresholdCents: number | undefined, currency: string): string {
  if (thresholdCents === undefined) return 'Offers of the platform threshold or more always open a letter of intent.'
  if (thresholdCents === 0) return `Every offer in ${currency} opens a letter of intent at the moment.`
  return `Offers of ${money(thresholdCents, currency)} or more always open a letter of intent.`
}
