import { describe, expect, it } from 'vitest'
import { allDone, buyerSteps, dismissKey, progress, sellerSteps, type OnboardingStep, type SellerInputs, type SellerProduct } from './steps'

const find = (steps: OnboardingStep[], key: string) => steps.find((s) => s.key === key)
const state = (steps: OnboardingStep[], key: string) => find(steps, key)?.state
const href = (steps: OnboardingStep[], key: string) => {
  const action = find(steps, key)?.action
  return action?.kind === 'link' ? action.href : undefined
}

describe('buyerSteps', () => {
  const base = { emailVerified: true, hasBuyerProfile: false, savedSearchCount: 0, kycStatus: 'unverified' as const, watchCount: 0 }

  it('starts with everything but the confirmed email to do', () => {
    expect(buyerSteps(base).map((s) => [s.key, s.state])).toEqual([
      ['email', 'done'],
      ['buyer-profile', 'todo'],
      ['saved-search', 'todo'],
      ['identity', 'todo'],
      ['watch', 'todo'],
    ])
  })
  it('asks an unconfirmed address to confirm, with a resend action', () => {
    const email = find(buyerSteps({ ...base, emailVerified: false }), 'email')
    expect(email?.state).toBe('todo')
    expect(email?.action.kind).toBe('resend_verification')
  })
  it('marks completed steps and counts the panel as done without the optional watch', () => {
    const s = buyerSteps({ emailVerified: true, hasBuyerProfile: true, savedSearchCount: 2, kycStatus: 'verified', watchCount: 0 })
    expect(state(s, 'watch')).toBe('todo')
    expect(allDone(s)).toBe(true)
    expect(progress(s)).toEqual({ done: 4, total: 4 })
  })
  it('treats pending identity as in progress and rejected as to do', () => {
    expect(state(buyerSteps({ ...base, kycStatus: 'pending' }), 'identity')).toBe('in_progress')
    expect(state(buyerSteps({ ...base, kycStatus: 'rejected' }), 'identity')).toBe('todo')
  })
  it('links identity to the identity section and searches to the listings', () => {
    const s = buyerSteps(base)
    expect(href(s, 'identity')).toBe('/profile#profile-identity')
    expect(href(s, 'saved-search')).toBe('/#listings')
  })
  it('keeps watching optional and promises no price-drop alerts', () => {
    const watch = find(buyerSteps(base), 'watch')
    expect(watch?.optional).toBe(true)
    expect(watch?.detail).not.toMatch(/price/i)
  })
})

describe('sellerSteps', () => {
  const inputs: SellerInputs = {
    emailVerified: true,
    kycStatus: 'unverified',
    products: [],
    successFeeText: '1.5%',
    escrowFeePayer: 'buyer',
    publishRequiresKyc: false,
    listingReviewMode: 'off',
    earlyAccessHours: 48,
  }
  const product = (over: Partial<SellerProduct> = {}): SellerProduct => ({
    id: 'p1',
    name: 'Formwell',
    listingStatus: null,
    readyCount: 2,
    readyTotal: 6,
    ...over,
  })

  it('asks for a first listing when none exist', () => {
    const s = sellerSteps(inputs)
    expect(state(s, 'create')).toBe('todo')
    expect(state(s, 'readiness')).toBe('todo')
    expect(href(s, 'readiness')).toBe('/studio/listings/new')
    expect(progress(s)).toEqual({ done: 1, total: 4 })
  })
  it('uses the server readiness count, not client state', () => {
    const draft = sellerSteps({ ...inputs, products: [product()] })
    expect(state(draft, 'readiness')).toBe('todo')
    expect(find(draft, 'readiness')?.detail).toContain('2 of 6 required steps done on Formwell')
    expect(href(draft, 'readiness')).toBe('/studio/listings/p1')
    const ready = sellerSteps({ ...inputs, products: [product({ readyCount: 6 })] })
    expect(state(ready, 'readiness')).toBe('done')
    expect(state(ready, 'publish')).toBe('todo')
  })
  it('shows a listing in review as in progress, not as an unfinished checklist', () => {
    const s = sellerSteps({ ...inputs, listingReviewMode: 'all', products: [product({ listingStatus: 'pending_review' })] })
    expect(state(s, 'readiness')).toBe('done')
    expect(state(s, 'publish')).toBe('in_progress')
    expect(find(s, 'publish')?.detail).toMatch(/waiting for Product Exit review/)
  })
  it('is done once a listing went live', () => {
    for (const status of ['published', 'under_offer', 'ended', 'withdrawn'] as const) {
      const s = sellerSteps({ ...inputs, products: [product({ listingStatus: status })] })
      expect(allDone(s)).toBe(true)
    }
    expect(state(sellerSteps({ ...inputs, products: [product({ listingStatus: 'removed' })] }), 'publish')).toBe('todo')
  })
  it('describes each review mode', () => {
    const detail = (mode: SellerInputs['listingReviewMode']) => find(sellerSteps({ ...inputs, listingReviewMode: mode }), 'publish')?.detail
    expect(detail('off')).toMatch(/goes live as soon as you publish/)
    expect(detail('first_listing')).toMatch(/Your first listing is checked/)
    expect(detail('all')).toMatch(/Every listing is checked/)
  })
  it('mentions early access only when it is on', () => {
    expect(find(sellerSteps(inputs), 'publish')?.detail).toMatch(/first 48 hours, only Pro buyers/)
    expect(find(sellerSteps({ ...inputs, earlyAccessHours: 0 }), 'publish')?.detail).not.toMatch(/Pro/)
  })
  it('adds a required identity step only when publishing needs KYC', () => {
    expect(find(sellerSteps(inputs), 'identity')).toBeUndefined()
    const s = sellerSteps({ ...inputs, publishRequiresKyc: true })
    expect(state(s, 'identity')).toBe('todo')
    expect(href(s, 'identity')).toBe('/profile#profile-identity')
    expect(state(sellerSteps({ ...inputs, publishRequiresKyc: true, kycStatus: 'verified' }), 'identity')).toBe('done')
    // A live listing is not enough while identity is still missing.
    expect(allDone(sellerSteps({ ...inputs, publishRequiresKyc: true, products: [product({ listingStatus: 'published' })] }))).toBe(false)
  })
  it('asks an unconfirmed seller to confirm the email', () => {
    expect(state(sellerSteps({ ...inputs, emailVerified: false }), 'email')).toBe('todo')
  })
  it('uses the server fee and escrow payer', () => {
    const fees = (payer: SellerInputs['escrowFeePayer']) => find(sellerSteps({ ...inputs, escrowFeePayer: payer }), 'fees')?.detail ?? ''
    expect(fees('buyer')).toContain('1.5% success fee')
    expect(fees('buyer')).toContain('the buyer pays it')
    expect(fees('seller')).toContain('you pay it')
    expect(fees('split')).toContain('you and the buyer split it')
    expect(fees('buyer')).not.toMatch(/plan can change/)
    expect(find(sellerSteps(inputs), 'fees')?.state).toBe('info')
  })
})

describe('dismissKey', () => {
  it('keys dismissal per user and role', () => {
    expect(dismissKey('buyer', 'u1')).not.toBe(dismissKey('seller', 'u1'))
    expect(dismissKey('buyer', 'u1')).not.toBe(dismissKey('buyer', 'u2'))
  })
})
