import { formatMoney } from './money'

/** Euro-zone member states, by ISO region code. */
const EURO_REGIONS = [
  'AT', 'BE', 'CY', 'DE', 'EE', 'ES', 'FI', 'FR', 'GR', 'HR', 'IE', 'IT', 'LT', 'LU', 'LV', 'MT', 'NL', 'PT', 'SI', 'SK',
]

/** The currency most people in a region expect to see prices in. Only the common ones are mapped. */
const REGION_CURRENCY: Record<string, string> = {
  US: 'USD',
  GB: 'GBP',
  AU: 'AUD',
  CA: 'CAD',
  ...Object.fromEntries(EURO_REGIONS.map((r) => [r, 'EUR'])),
}

/**
 * Guess a visitor's currency from a browser locale, such as "en-GB" → GBP.
 * Returns undefined when the locale names no region we map, so the price stays in its own currency.
 */
export function currencyForLocale(locale: string | undefined): string | undefined {
  if (!locale) return undefined
  let region: string | undefined
  try {
    region = new Intl.Locale(locale).region
  } catch {
    return undefined
  }
  return region ? REGION_CURRENCY[region] : undefined
}

/** A converted price, always marked approximate: "≈ €45,200". */
export function approxMoney(cents: number, currency: string): string {
  return `≈ ${formatMoney(cents, currency, 'en-US', { trimZeroFraction: true })}`
}

/** Whether a converted price should be shown beside the listing's own price. */
export function showsConversion(
  listing: { currency: string; displayPriceCents?: number | null; displayCurrency?: string },
): listing is { currency: string; displayPriceCents: number; displayCurrency: string } {
  return (
    typeof listing.displayPriceCents === 'number' &&
    listing.displayCurrency !== undefined &&
    listing.displayCurrency !== '' &&
    listing.displayCurrency !== listing.currency
  )
}
