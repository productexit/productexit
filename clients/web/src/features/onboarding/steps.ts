import type { KYCStatus } from '../../lib/schemas'
import type { ListingStatus } from '../studio/schemas'

export type StepState = 'done' | 'in_progress' | 'todo' | 'info'

export type OnboardingStep = {
  key: string
  title: string
  detail: string
  state: StepState
  optional: boolean
  href: string
  cta: string
}

export type BuyerInputs = {
  hasBuyerProfile: boolean
  savedSearchCount: number
  kycStatus: KYCStatus
  watchCount: number
}

function kycState(status: KYCStatus): StepState {
  switch (status) {
    case 'verified':
      return 'done'
    case 'pending':
      return 'in_progress'
    case 'unverified':
    case 'rejected':
      return 'todo'
    default: {
      const never: never = status
      return never
    }
  }
}

/** Buyer first-run steps, derived from data the app already loads. */
export function buyerSteps(i: BuyerInputs): OnboardingStep[] {
  return [
    {
      key: 'buyer-profile',
      title: 'Set up your buyer profile',
      detail: 'Tell sellers your budget and what you look for so they take your offers seriously.',
      state: i.hasBuyerProfile ? 'done' : 'todo',
      optional: false,
      href: '/account/buyer-profile',
      cta: 'Set up profile',
    },
    {
      key: 'saved-search',
      title: 'Create a saved search',
      detail: 'Save a search from the marketplace and get alerted when a matching listing goes live.',
      state: i.savedSearchCount > 0 ? 'done' : 'todo',
      optional: false,
      href: '/',
      cta: 'Search the marketplace',
    },
    {
      key: 'identity',
      title: 'Verify your identity',
      detail: 'A verified badge shows next to your name and builds trust before you make an offer.',
      state: kycState(i.kycStatus),
      optional: false,
      href: '/profile',
      cta: 'Verify identity',
    },
    {
      key: 'watch',
      title: 'Watch a listing',
      detail: 'Optional. Use the heart on a listing to follow price, status and auction changes.',
      state: i.watchCount > 0 ? 'done' : 'todo',
      optional: true,
      href: '/',
      cta: 'Browse listings',
    },
  ]
}

export type SellerInputs = {
  /** Listing status of each product the seller owns (null when never listed). */
  listingStatuses: (ListingStatus | null)[]
  /** Link to a product's readiness page, or the new-listing page. */
  firstProductHref: string | null
  /** Success fee as a ready-to-show percentage, or null while unknown. */
  successFeeText: string | null
}

function isLive(status: ListingStatus | null): boolean {
  switch (status) {
    case 'published':
    case 'under_offer':
    case 'sold':
      return true
    case null:
    case 'draft':
    case 'ended':
    case 'pending_review':
    case 'removed':
    case 'withdrawn':
      return false
    default: {
      const never: never = status
      return never
    }
  }
}

/** Seller first-run steps. Fee figures come from the server and are never hard-coded. */
export function sellerSteps(i: SellerInputs): OnboardingStep[] {
  const hasProduct = i.listingStatuses.length > 0
  const live = i.listingStatuses.some(isLive)
  return [
    {
      key: 'create',
      title: 'Create your first listing',
      detail: 'Paste your website to pre-fill the details, or enter them yourself.',
      state: hasProduct ? 'done' : 'todo',
      optional: false,
      href: '/studio/listings/new',
      cta: 'New listing',
    },
    {
      key: 'readiness',
      title: 'Work through the readiness checklist',
      detail:
        'Open a listing in Studio to see its checklist. Each step is checked by Product Exit from what you have saved, and every required step must be done before you can publish.',
      state: live ? 'done' : hasProduct ? 'todo' : 'info',
      optional: false,
      href: i.firstProductHref ?? '/studio/listings/new',
      cta: hasProduct ? 'Open checklist' : 'Start a listing',
    },
    {
      key: 'fees',
      title: 'Know what fees apply',
      detail: i.successFeeText
        ? `Product Exit charges a ${i.successFeeText} success fee on the sale price, and your listing plan can change that rate. Read the fees page for what applies to you.`
        : 'Read the fees page for the success fee and any plan or escrow costs. Your listing plan can change the rate.',
      state: 'info',
      optional: false,
      href: '/legal/fees',
      cta: 'Read the fees page',
    },
  ]
}

export function progress(steps: OnboardingStep[]): { done: number; total: number } {
  const counted = steps.filter((s) => s.state !== 'info')
  return { done: counted.filter((s) => s.state === 'done').length, total: counted.length }
}

export function dismissKey(role: 'buyer' | 'seller', userId: string): string {
  return `productexit.onboarding.${role}.${userId}`
}
