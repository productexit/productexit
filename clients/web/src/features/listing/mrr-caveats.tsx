import type { MrrCaveat } from './schemas'

const sourceNames: Record<MrrCaveat['source'], string> = {
  stripe: 'Stripe',
  paddle: 'Paddle',
  lemon_squeezy: 'Lemon Squeezy',
  dodo_payments: 'Dodo Payments',
}

function codeText(code: MrrCaveat['codes'][number]): string {
  switch (code) {
    case 'rebuilt_from_current_subscriptions':
      return 'MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months.'
    case 'discounts_not_subtracted':
      return 'Discounts are not subtracted, so MRR may be higher than what customers actually paid.'
    case 'current_variant_prices':
      return 'MRR uses each plan variant’s current price, not the price at the time.'
    default: {
      const unreachable: never = code
      return unreachable
    }
  }
}

/** Plain-language limits of the connector figures behind the MRR chart. */
export function MrrCaveats({ caveats }: { caveats: MrrCaveat[] }) {
  if (caveats.length === 0) return null
  return (
    <div className="mt-3 rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-600" data-testid="mrr-caveats">
      <p className="font-medium text-slate-700">How to read these figures</p>
      <ul className="mt-1 list-disc space-y-1 pl-5">
        {caveats.map((c) => (
          <li key={c.source}>
            <span className="font-medium">{sourceNames[c.source]}:</span>{' '}
            {c.codes.map(codeText).join(' ')}
            {c.note ? ` ${c.note}` : ''}
          </li>
        ))}
      </ul>
    </div>
  )
}
