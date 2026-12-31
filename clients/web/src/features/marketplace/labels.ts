import { assetTypeSchema, categorySchema, type AssetType, type BillingModel, type Category, type ListingSort, type ListingType, type Stage } from './schemas'

export const categories: readonly Category[] = categorySchema.options

export const billingModels: readonly BillingModel[] = ['subscription', 'usage_based', 'seat_based', 'one_time', 'none']

export const listingSorts: readonly ListingSort[] = ['newest', 'price_asc', 'price_desc', 'mrr_desc', 'ending_soon', 'profit_desc', 'growth_desc']

export const assetTypes: readonly AssetType[] = assetTypeSchema.options

export const listingTypes: readonly ListingType[] = ['fixed_price', 'auction']

export function listingTypeLabel(type: ListingType): string {
  switch (type) {
    case 'fixed_price':
      return 'Fixed price'
    case 'auction':
      return 'Auction'
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

export function categoryLabel(category: Category): string {
  switch (category) {
    case 'agriculture':
      return 'Agriculture'
    case 'construction':
      return 'Construction'
    case 'developer_tools':
      return 'Developer tools'
    case 'ecommerce':
      return 'Ecommerce'
    case 'education':
      return 'Education'
    case 'energy':
      return 'Energy'
    case 'finance':
      return 'Finance'
    case 'food_and_beverage':
      return 'Food & beverage'
    case 'government':
      return 'Government'
    case 'healthcare':
      return 'Healthcare'
    case 'hospitality':
      return 'Hospitality'
    case 'human_resources':
      return 'Human resources'
    case 'insurance':
      return 'Insurance'
    case 'legal':
      return 'Legal'
    case 'logistics':
      return 'Logistics'
    case 'manufacturing':
      return 'Manufacturing'
    case 'marketing':
      return 'Marketing'
    case 'media':
      return 'Media'
    case 'nonprofit':
      return 'Nonprofit'
    case 'productivity':
      return 'Productivity'
    case 'professional_services':
      return 'Professional services'
    case 'real_estate':
      return 'Real estate'
    case 'retail':
      return 'Retail'
    case 'security':
      return 'Security'
    case 'other':
      return 'Other'
    default: {
      const exhaustive: never = category
      return exhaustive
    }
  }
}

/** Case-insensitive match against the label and the stored value. */
export function categoryMatches(category: Category, query: string): boolean {
  const needle = query.trim().toLowerCase()
  if (needle === '') return true
  return categoryLabel(category).toLowerCase().includes(needle) || category.replaceAll('_', ' ').includes(needle)
}

export function billingModelLabel(model: BillingModel): string {
  switch (model) {
    case 'subscription':
      return 'Subscription'
    case 'usage_based':
      return 'Usage-based'
    case 'seat_based':
      return 'Seat-based'
    case 'one_time':
      return 'One-time purchase'
    case 'none':
      return 'None (free)'
    default: {
      const exhaustive: never = model
      return exhaustive
    }
  }
}

/** How a product charges, in a sentence: "Subscription billing", "One-time purchase", "Free, no billing". */
export function billingModelPhrase(model: BillingModel): string {
  switch (model) {
    case 'subscription':
    case 'usage_based':
    case 'seat_based':
      return `${billingModelLabel(model)} billing`
    case 'one_time':
      return billingModelLabel(model)
    case 'none':
      return 'Free, no billing'
    default: {
      const exhaustive: never = model
      return exhaustive
    }
  }
}

/** What a listing sells, as buyers and sellers see it named. */
export function assetTypeLabel(type: AssetType): string {
  switch (type) {
    case 'web_app':
      return 'Web app'
    case 'mobile_app':
      return 'Mobile app'
    case 'browser_extension':
      return 'Browser extension'
    case 'api':
      return 'API'
    case 'company':
      return 'Company'
    case 'social_channel':
      return 'YouTube channel'
    case 'other':
      return 'Other software'
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

export function stageLabel(stage: Stage): string {
  switch (stage) {
    case 'pre_revenue':
      return 'Pre-revenue'
    case 'post_revenue':
      return 'Post-revenue'
    default: {
      const exhaustive: never = stage
      return exhaustive
    }
  }
}

export function sortLabel(sort: ListingSort): string {
  switch (sort) {
    case 'newest':
      return 'Newest listed'
    case 'price_asc':
      return 'Price: low to high'
    case 'price_desc':
      return 'Price: high to low'
    case 'mrr_desc':
      return 'Highest MRR'
    case 'ending_soon':
      return 'Auctions ending soonest'
    case 'profit_desc':
      return 'Highest annual profit'
    case 'growth_desc':
      return 'Fastest growth'
    default: {
      const exhaustive: never = sort
      return exhaustive
    }
  }
}
