import type { KYCStatus } from '../../lib/schemas'
import type { ListingStatus } from '../studio/schemas'

export type StepState = 'done' | 'in_progress' | 'todo' | 'info'

/** What a step's call to action does: open a page, or resend the confirmation email. */
export type StepAction = { kind: 'link'; href: string; label: string } | { kind: 'resend_verification'; label: string }

export type OnboardingStep = {
  key: string
  title: string
  detail: string
  state: StepState
  optional: boolean
  action: StepAction
}

export type ListingReviewMode = 'off' | 'first_listing' | 'all'
export type EscrowFeePayer = 'buyer' | 'seller' | 'split'

const identityHref = '/profile#profile-identity'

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

function emailStep(emailVerified: boolean, needs: string): OnboardingStep {
  return {
    key: 'email',
    title: 'Confirm your email',
    detail: emailVerified
      ? 'Your email address is confirmed.'
      : `Open the link we emailed you. ${needs} need a confirmed address.`,
    state: emailVerified ? 'done' : 'todo',
    optional: false,
    action: { kind: 'resend_verification', label: 'Resend the link' },
  }
}

export type BuyerInputs = {
  emailVerified: boolean
  hasBuyerProfile: boolean
  savedSearchCount: number
  kycStatus: KYCStatus
  watchCount: number
}

/** Buyer first-run steps, derived from data the app already loads from the server. */
export function buyerSteps(i: BuyerInputs): OnboardingStep[] {
  return [
    emailStep(i.emailVerified, 'Watching listings, messaging sellers, offers and bids'),
    {
      key: 'buyer-profile',
      title: 'Set up your buyer profile',
      detail: 'Tell sellers your budget and what you look for so they take your offers seriously.',
      state: i.hasBuyerProfile ? 'done' : 'todo',
      optional: false,
      action: { kind: 'link', href: '/account/buyer-profile', label: 'Set up profile' },
    },
    {
      key: 'saved-search',
      title: 'Create a saved search',
      detail: 'Filter the marketplace, then use Save search. We email you about new listings that match.',
      state: i.savedSearchCount > 0 ? 'done' : 'todo',
      optional: false,
      action: { kind: 'link', href: '/#listings', label: 'Search the marketplace' },
    },
    {
      key: 'identity',
      title: 'Verify your identity',
      detail:
        i.kycStatus === 'pending'
          ? 'Stripe is checking your ID. The verified badge appears next to your name once it passes.'
          : 'A verified badge shows next to your name and builds trust before you make an offer. Some sellers require it.',
      state: kycState(i.kycStatus),
      optional: false,
      action: { kind: 'link', href: identityHref, label: i.kycStatus === 'rejected' ? 'Try again' : 'Verify identity' },
    },
    {
      key: 'watch',
      title: 'Watch a listing',
      detail: 'Use the heart on a listing to hear when it goes under offer, sells or an auction is about to end.',
      state: i.watchCount > 0 ? 'done' : 'todo',
      optional: true,
      action: { kind: 'link', href: '/#listings', label: 'Browse listings' },
    },
  ]
}

/** What the seller panel needs to know about each Studio product (from the server). */
export type SellerProduct = {
  id: string
  name: string
  /** Listing status, or null when never listed. */
  listingStatus: ListingStatus | null
  /** Required readiness steps done and in total, as `service.Readiness` counts them. */
  readyCount: number
  readyTotal: number
}

export type SellerInputs = {
  emailVerified: boolean
  kycStatus: KYCStatus
  products: SellerProduct[]
  /** Success fee in basis points, already formatted ("1.5%"). */
  successFeeText: string
  escrowFeePayer: EscrowFeePayer
  publishRequiresKyc: boolean
  listingReviewMode: ListingReviewMode
  earlyAccessHours: number
}

type PublishProgress = 'not_yet' | 'in_review' | 'went_live'

function publishProgress(status: ListingStatus | null): PublishProgress {
  switch (status) {
    case 'published':
    case 'under_offer':
    case 'sold':
    case 'ended':
    case 'withdrawn':
      return 'went_live'
    case 'pending_review':
      return 'in_review'
    case null:
    case 'draft':
    case 'removed':
      return 'not_yet'
    default: {
      const never: never = status
      return never
    }
  }
}

function escrowPayerText(payer: EscrowFeePayer): string {
  switch (payer) {
    case 'buyer':
      return 'the buyer pays it'
    case 'seller':
      return 'you pay it'
    case 'split':
      return 'you and the buyer split it'
    default: {
      const never: never = payer
      return never
    }
  }
}

function reviewText(mode: ListingReviewMode): string {
  switch (mode) {
    case 'off':
      return 'It goes live as soon as you publish.'
    case 'first_listing':
      return 'Your first listing is checked by Product Exit staff before it goes live. We email you when it is approved or needs changes.'
    case 'all':
      return 'Every listing is checked by Product Exit staff before it goes live. We email you when it is approved or needs changes.'
    default: {
      const never: never = mode
      return never
    }
  }
}

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`
}

/** Seller first-run steps. Fee figures and platform rules come from the server and are never hard-coded. */
export function sellerSteps(i: SellerInputs): OnboardingStep[] {
  const first = i.products[0]
  const hasProduct = first !== undefined
  const progressOf = i.products.map((p) => publishProgress(p.listingStatus))
  const live = progressOf.includes('went_live')
  const inReview = progressOf.includes('in_review')
  const checklistDone = live || inReview || i.products.some((p) => p.readyTotal > 0 && p.readyCount >= p.readyTotal)
  const productHref = first ? `/studio/listings/${first.id}` : '/studio/listings/new'

  const steps: OnboardingStep[] = [
    emailStep(i.emailVerified, 'Confirming your price and publishing'),
    {
      key: 'create',
      title: 'Create your first listing',
      detail: 'Paste your website to pre-fill the details, or enter them yourself.',
      state: hasProduct ? 'done' : 'todo',
      optional: false,
      action: { kind: 'link', href: '/studio/listings/new', label: 'New listing' },
    },
    {
      key: 'readiness',
      title: 'Finish the readiness checklist',
      detail:
        'Each listing has a checklist in Studio. Product Exit ticks each step off from what you have saved, and every required step must be done before you can publish.' +
        (first && !checklistDone && first.readyTotal > 0
          ? ` ${first.readyCount} of ${first.readyTotal} required steps done on ${first.name}.`
          : ''),
      state: checklistDone ? 'done' : 'todo',
      optional: false,
      action: { kind: 'link', href: productHref, label: hasProduct ? 'Open checklist' : 'Start a listing' },
    },
  ]
  if (i.publishRequiresKyc) {
    steps.push({
      key: 'identity',
      title: 'Verify your identity',
      detail:
        i.kycStatus === 'pending'
          ? 'Stripe is checking your ID. You can publish once it passes.'
          : 'Product Exit needs a verified identity before a listing can go live. Stripe checks your ID and a selfie.',
      state: kycState(i.kycStatus),
      optional: false,
      action: { kind: 'link', href: identityHref, label: i.kycStatus === 'rejected' ? 'Try again' : 'Verify identity' },
    })
  }
  const earlyAccess =
    i.earlyAccessHours > 0
      ? ` For the first ${plural(i.earlyAccessHours, 'hour', 'hours')}, only Pro buyers see it, or you can show it to everyone sooner.`
      : ''
  steps.push(
    {
      key: 'publish',
      title: 'Publish your listing',
      detail: inReview && !live
        ? 'Your listing is waiting for Product Exit review. We email you when it is approved or needs changes.'
        : `Choose a listing plan and publish. ${reviewText(i.listingReviewMode)}${earlyAccess}`,
      state: live ? 'done' : inReview ? 'in_progress' : 'todo',
      optional: false,
      action: { kind: 'link', href: productHref, label: hasProduct ? 'Open listing' : 'Start a listing' },
    },
    {
      key: 'fees',
      title: 'Know what fees apply',
      detail: `Product Exit charges a ${i.successFeeText} success fee on the sale price, only when a sale completes. Escrow.com charges its own fee, and ${escrowPayerText(i.escrowFeePayer)}. The plan step shows each listing plan's price and rate before you publish.`,
      state: 'info',
      optional: false,
      action: { kind: 'link', href: '/legal/fees', label: 'Read the fees page' },
    },
  )
  return steps
}

export function progress(steps: OnboardingStep[]): { done: number; total: number } {
  const counted = steps.filter((s) => s.state !== 'info' && !s.optional)
  return { done: counted.filter((s) => s.state === 'done').length, total: counted.length }
}

/** Every counted step is done, so the panel has nothing left to ask for. */
export function allDone(steps: OnboardingStep[]): boolean {
  const { done, total } = progress(steps)
  return done === total
}

export function dismissKey(role: 'buyer' | 'seller', userId: string): string {
  return `productexit.onboarding.${role}.${userId}`
}
