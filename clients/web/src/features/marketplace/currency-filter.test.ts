import { describe, expect, it } from 'vitest'
import { emptyFilters, parseCurrency, readFilters, toApiQuery, writeFilters } from './filters'

describe('currency in marketplace filters', () => {
  it('reads a valid currency from the URL and drops anything else', () => {
    expect(readFilters(new URLSearchParams('cur=EUR')).currency).toBe('EUR')
    expect(readFilters(new URLSearchParams('cur=eur')).currency).toBeNull()
    expect(readFilters(new URLSearchParams('cur=EURO')).currency).toBeNull()
    expect(readFilters(new URLSearchParams('')).currency).toBeNull()
    expect(parseCurrency('GBP')).toBe('GBP')
  })

  it('round-trips through the URL and is omitted when unset', () => {
    const params = writeFilters({ ...emptyFilters, currency: 'AUD' })
    expect(params.get('cur')).toBe('AUD')
    expect(readFilters(params).currency).toBe('AUD')
    expect(writeFilters(emptyFilters).has('cur')).toBe(false)
  })

  it('sends the currency with price bounds typed in it, converted to cents', () => {
    const query = new URLSearchParams(toApiQuery({ ...emptyFilters, currency: 'EUR', minPrice: 50_000, maxPrice: 90_000 }, 24))
    expect(query.get('currency')).toBe('EUR')
    expect(query.get('minPriceCents')).toBe('5000000')
    expect(query.get('maxPriceCents')).toBe('9000000')
  })

  it('omits the currency from the API query when none is set', () => {
    expect(new URLSearchParams(toApiQuery(emptyFilters, 24)).has('currency')).toBe(false)
  })
})
