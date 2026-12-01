import { describe, expect, it } from 'vitest'
import { approxMoney, currencyForLocale, showsConversion } from './currency'

describe('currencyForLocale', () => {
  it('maps common regions', () => {
    expect(currencyForLocale('en-GB')).toBe('GBP')
    expect(currencyForLocale('de-DE')).toBe('EUR')
    expect(currencyForLocale('fr-FR')).toBe('EUR')
    expect(currencyForLocale('en-AU')).toBe('AUD')
    expect(currencyForLocale('en-US')).toBe('USD')
  })

  it('returns undefined when no mapped region is known', () => {
    expect(currencyForLocale('en')).toBeUndefined()
    expect(currencyForLocale('ja-JP')).toBeUndefined()
    expect(currencyForLocale(undefined)).toBeUndefined()
    expect(currencyForLocale('not a locale!!')).toBeUndefined()
  })
})

describe('approxMoney', () => {
  it('marks a converted amount as approximate and keeps whole units', () => {
    expect(approxMoney(4_520_000, 'EUR')).toBe('≈ €45,200')
  })
})

describe('showsConversion', () => {
  it('shows only a conversion into a different currency', () => {
    expect(showsConversion({ currency: 'USD', displayPriceCents: 4_520_000, displayCurrency: 'EUR' })).toBe(true)
    expect(showsConversion({ currency: 'EUR', displayPriceCents: 4_520_000, displayCurrency: 'EUR' })).toBe(false)
    expect(showsConversion({ currency: 'USD', displayPriceCents: null, displayCurrency: 'EUR' })).toBe(false)
    expect(showsConversion({ currency: 'USD' })).toBe(false)
  })
})
