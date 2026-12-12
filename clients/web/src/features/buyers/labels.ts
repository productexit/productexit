import type { BuyerType, ProofTier } from './schemas'

export const buyerTypes = ['individual', 'company', 'fund', 'search_fund'] as const satisfies readonly BuyerType[]

export const proofTiers = ['under_50k', '50k_250k', '250k_1m', '1m_plus'] as const satisfies readonly ProofTier[]

export function buyerTypeLabel(buyerType: BuyerType): string {
  switch (buyerType) {
    case 'individual':
      return 'Individual'
    case 'company':
      return 'Company'
    case 'fund':
      return 'Fund'
    case 'search_fund':
      return 'Search fund'
    case '':
      return ''
    default: {
      const unexpected: never = buyerType
      return unexpected
    }
  }
}

export function tierLabel(tier: ProofTier): string {
  switch (tier) {
    case 'under_50k':
      return 'Under $50k'
    case '50k_250k':
      return '$50k–$250k'
    case '250k_1m':
      return '$250k–$1m'
    case '1m_plus':
      return '$1m+'
    case '':
      return ''
    default: {
      const unexpected: never = tier
      return unexpected
    }
  }
}

/** Lowest tier whose ceiling covers priceCents, in US dollars. A listing carries its own converted tier (proofTier). */
export function tierForPrice(priceCents: number): Exclude<ProofTier, ''> {
  if (priceCents < 5_000_000) return 'under_50k'
  if (priceCents <= 25_000_000) return '50k_250k'
  if (priceCents <= 100_000_000) return '250k_1m'
  return '1m_plus'
}
