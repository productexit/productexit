import { formatMoney } from '../../lib/money'
import { emptyFilters, type MarketplaceFilters } from './filters'
import { isAllSoftware, kindOf, withKind } from './kind'
import { assetTypeLabel, billingModelLabel, categoryLabel, listingTypeLabel, stageLabel } from './labels'

type Chip = { id: string; label: string; without: MarketplaceFilters }

/** One chip for each filter in use, with the filters that remain once it's removed. The tab itself isn't a chip. */
export function filterChips(f: MarketplaceFilters, currency: string): Chip[] {
  const chips: Chip[] = []
  const add = (label: string, patch: Partial<MarketplaceFilters>) =>
    chips.push({ id: `${Object.keys(patch).join()}:${label}`, label, without: { ...f, ...patch } })
  const price = (whole: number) => formatMoney(whole * 100, currency, 'en-US', { trimZeroFraction: true })

  if (f.q) add(`“${f.q}”`, { q: '' })
  if (!isAllSoftware(f.assetTypes) && kindOf(f.assetTypes) !== 'channel') {
    for (const t of f.assetTypes) {
      const left = f.assetTypes.filter((v) => v !== t)
      // Removing the last type stays on the tab it was picked from.
      add(assetTypeLabel(t), { assetTypes: left.length > 0 ? left : withKind(f, kindOf(f.assetTypes)).assetTypes })
    }
  }
  for (const c of f.categories) add(categoryLabel(c), { categories: f.categories.filter((v) => v !== c) })
  if (f.stage) add(stageLabel(f.stage), { stage: null })
  if (f.minPrice !== null) add(`From ${price(f.minPrice)}`, { minPrice: null })
  if (f.maxPrice !== null) add(`Up to ${price(f.maxPrice)}`, { maxPrice: null })
  if (f.listingType) add(listingTypeLabel(f.listingType), { listingType: null })
  for (const b of f.billingModels) add(billingModelLabel(b), { billingModels: f.billingModels.filter((v) => v !== b) })
  if (f.revenueVerified) add('Verified revenue', { revenueVerified: false })
  if (f.codeScanPassed) add('Code scan passed', { codeScanPassed: false })
  if (f.maxChurn !== null) add(`Churn up to ${f.maxChurn}%`, { maxChurn: null })
  if (f.minNrr !== null) add(`NRR from ${f.minNrr}%`, { minNrr: null })
  if (f.minGrowth !== null) add(`Growth from ${f.minGrowth}%`, { minGrowth: null })
  if (f.minMargin !== null) add(`Margin from ${f.minMargin}%`, { minMargin: null })
  for (const s of f.techStack) add(s, { techStack: f.techStack.filter((v) => v !== s) })
  return chips
}

/** Every filter cleared but the tab, the order and the currency. */
export function clearFilters(f: MarketplaceFilters): MarketplaceFilters {
  return withKind({ ...emptyFilters, sort: f.sort, currency: f.currency }, kindOf(f.assetTypes))
}
