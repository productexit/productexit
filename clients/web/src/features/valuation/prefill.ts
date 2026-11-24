import { valuationInputsSchema, type ValuationInputs } from './schemas'

const KEY = 'productexit.valuation-prefill'

/** Keep the calculator's inputs through signup, so "List your SaaS" can pre-fill a new listing. */
export function savePrefill(inputs: ValuationInputs) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(inputs))
  } catch {
    // Storage can be blocked; the listing form just starts empty.
  }
}

export function readPrefill(): ValuationInputs | null {
  try {
    const raw = sessionStorage.getItem(KEY)
    if (!raw) return null
    const parsed = valuationInputsSchema.safeParse(JSON.parse(raw))
    return parsed.success ? parsed.data : null
  } catch {
    return null
  }
}

export function clearPrefill() {
  try {
    sessionStorage.removeItem(KEY)
  } catch {
    // Nothing to clear.
  }
}


/** The stats body for a listing created from the calculator's inputs. */
export function prefillStats(inputs: ValuationInputs, now = new Date()) {
  const started = new Date(now)
  started.setMonth(started.getMonth() - inputs.ageMonths)
  return {
    mrrCents: inputs.mrrCents > 0 ? inputs.mrrCents : null,
    trailingRevenueCents: inputs.ttmRevenueCents > 0 ? inputs.ttmRevenueCents : null,
    payingCustomers: null,
    churnBps: inputs.monthlyChurnBps,
    nrrBps: null,
    churnedMrrCents: null,
    newCustomers: null,
    marketingSpendCents: null,
    monthlyCostsCents: null,
    startedOn: started.toISOString().slice(0, 10),
    traction: [],
  }
}
