import { formatMoney } from '../../lib/money'
import type { SoldSale } from './schemas'

/** A sold business's name: the real name for a full sale, otherwise its category. */
export function saleTitle(sale: SoldSale): string {
  return sale.name ?? `${sale.categoryLabel} ${sale.assetType === 'social_channel' ? 'YouTube channel' : 'software business'}`
}

/** The price: the exact figure for a full sale, otherwise the range it falls in. */
export function salePrice(sale: SoldSale): string {
  return sale.priceCents !== null ? formatMoney(sale.priceCents, sale.currency) : sale.priceBand
}

/** The multiple of annual revenue, or null for a business with no revenue at sale. */
export function saleMultiple(multipleX100: number | null): string | null {
  return multipleX100 === null ? null : `${(multipleX100 / 100).toFixed(2)}x annual revenue`
}

export const badgeLabels: Record<'revenue' | 'code_scan' | 'domain' | 'traffic', string> = {
  revenue: 'Revenue verified',
  code_scan: 'Code scanned',
  domain: 'Domain verified',
  traffic: 'Traffic verified',
}
