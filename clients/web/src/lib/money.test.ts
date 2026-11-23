import { describe, expect, it } from 'vitest'
import { formatMoney } from './money'

describe('formatMoney', () => {
  it('formats cents as dollars', () => {
    expect(formatMoney(1_250_000, 'USD', 'en-US')).toBe('$12,500.00')
  })

  it('handles zero-decimal currencies', () => {
    expect(formatMoney(5000, 'JPY', 'en-US')).toBe('¥5,000')
  })

  it('can trim a zero fraction but keeps real cents', () => {
    expect(formatMoney(6_400_000, 'USD', 'en-US', { trimZeroFraction: true })).toBe('$64,000')
    expect(formatMoney(214_050, 'USD', 'en-US', { trimZeroFraction: true })).toBe('$2,140.50')
  })

  it('rejects non-integer amounts', () => {
    expect(() => formatMoney(10.5)).toThrow(RangeError)
  })
})
