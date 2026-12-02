import { describe, expect, it } from 'vitest'
import { buyerSteps, dismissKey, progress, sellerSteps } from './steps'

const base = { hasBuyerProfile: false, savedSearchCount: 0, kycStatus: 'unverified' as const, watchCount: 0 }
const state = (steps: ReturnType<typeof buyerSteps>, key: string) => steps.find((s) => s.key === key)?.state

describe('buyerSteps', () => {
  it('starts with everything to do', () => {
    expect(buyerSteps(base).map((s) => s.state)).toEqual(['todo', 'todo', 'todo', 'todo'])
  })
  it('marks completed steps', () => {
    const s = buyerSteps({ hasBuyerProfile: true, savedSearchCount: 2, kycStatus: 'verified', watchCount: 1 })
    expect(s.every((x) => x.state === 'done')).toBe(true)
  })
  it('treats pending identity as in progress and rejected as to do', () => {
    expect(state(buyerSteps({ ...base, kycStatus: 'pending' }), 'identity')).toBe('in_progress')
    expect(state(buyerSteps({ ...base, kycStatus: 'rejected' }), 'identity')).toBe('todo')
  })
  it('keeps watching optional', () => {
    expect(buyerSteps(base).find((s) => s.key === 'watch')?.optional).toBe(true)
  })
})

describe('sellerSteps', () => {
  const inputs = { listingStatuses: [], firstProductHref: null, successFeeText: '5%' }
  it('asks for a first listing when none exist', () => {
    const s = sellerSteps(inputs)
    expect(state(s, 'create')).toBe('todo')
    expect(state(s, 'readiness')).toBe('info')
  })
  it('readiness is to do while only drafts exist and done once live', () => {
    expect(state(sellerSteps({ ...inputs, listingStatuses: ['draft'], firstProductHref: '/studio/listings/x' }), 'readiness')).toBe('todo')
    expect(state(sellerSteps({ ...inputs, listingStatuses: ['draft', 'published'] }), 'readiness')).toBe('done')
  })
  it('uses the server fee figure and never invents one', () => {
    expect(sellerSteps(inputs).find((s) => s.key === 'fees')?.detail).toContain('5%')
    expect(sellerSteps({ ...inputs, successFeeText: null }).find((s) => s.key === 'fees')?.detail).not.toMatch(/\d%/)
  })
})

describe('progress and dismissKey', () => {
  it('ignores info steps in the count', () => {
    expect(progress(sellerSteps({ listingStatuses: ['draft'], firstProductHref: null, successFeeText: null }))).toEqual({ done: 1, total: 2 })
  })
  it('keys dismissal per user and role', () => {
    expect(dismissKey('buyer', 'u1')).not.toBe(dismissKey('seller', 'u1'))
    expect(dismissKey('buyer', 'u1')).not.toBe(dismissKey('buyer', 'u2'))
  })
})
