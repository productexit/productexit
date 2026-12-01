import { describe, expect, it } from 'vitest'
import { residenceCountries } from './countries'

// Vite reads glob options statically, so this spells them out.
const countryGo = import.meta.glob<string>('../../../../../server/internal/models/country.go', {
  query: '?raw', import: 'default', eager: true,
})

describe('residence countries', () => {
  it('matches the server list', () => {
    const go = Object.values(countryGo)[0] ?? ''
    const block = go.slice(go.indexOf('var residenceCountries'), go.indexOf('var sanctioned'))
    const codes = [...block.matchAll(/"([A-Z]{2})":/g)].map((m) => m[1]!)
    expect(residenceCountries.map((c) => c.code).sort()).toEqual([...codes].sort())
    expect(new Set(codes).size).toBe(250)
  })
})
