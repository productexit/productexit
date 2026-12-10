import { ApiKeySourceRow, StripeSourceRow } from './revenue-source'
import { PlausibleSourceRow } from './traffic-source'
import type { SourceKind, StudioProduct } from './schemas'

/** Sources shown in Studio. Google Analytics is not built, so it has no kind yet. */
const kinds: SourceKind[] = ['github', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments', 'plausible', 'domain']

function sourceLabel(kind: SourceKind): { name: string; code: string } {
  switch (kind) {
    case 'github':
      return { name: 'GitHub', code: 'GH' }
    case 'stripe':
      return { name: 'Stripe', code: 'S' }
    case 'paddle':
      return { name: 'Paddle', code: 'PD' }
    case 'lemon_squeezy':
      return { name: 'Lemon Squeezy', code: 'LS' }
    case 'dodo_payments':
      return { name: 'Dodo Payments', code: 'DP' }
    case 'plausible':
      return { name: 'Plausible', code: 'PL' }
    case 'domain':
      return { name: 'Domain', code: 'DNS' }
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

/** The services behind a listing's verified numbers, shown when the listing editor's row is open. */
export function ConnectedSources({ product }: { product: StudioProduct }) {
  return (
    <div role="region" aria-label="Connected sources" className="mt-4">
      <ul className="space-y-4">
        {kinds.map((kind) => {
          if (kind === 'stripe') return <StripeSourceRow key={kind} product={product} />
          if (kind === 'paddle' || kind === 'lemon_squeezy' || kind === 'dodo_payments') return <ApiKeySourceRow key={kind} product={product} kind={kind} />
          if (kind === 'plausible') return <PlausibleSourceRow key={kind} product={product} />
          const s = product.sources.find((x) => x.kind === kind)
          const label = sourceLabel(kind)
          const pending = kind === 'domain' && !s ? product.domainChallenge : null
          return (
            <li key={kind} className="flex items-center gap-3">
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-sm font-semibold" aria-hidden="true">{label.code}</span>
              <div className="min-w-0 flex-1">
                <p className="font-medium">{label.name}</p>
                <p className="truncate text-sm text-slate-500">{s?.externalRef ?? pending?.domain ?? 'Not connected'}</p>
              </div>
              {s ? (
                <span className="text-[15px] font-semibold text-brand-600">Connected</span>
              ) : pending ? (
                <span className="text-[15px] font-semibold text-slate-500">Pending</span>
              ) : kind === 'github' ? (
                <a
                  href="#github"
                  className="rounded-lg border border-slate-300 px-4 py-2 text-[15px] font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50"
                >
                  Open GitHub card
                </a>
              ) : (
                <button
                  type="button"
                  disabled
                  title="Verify domain ownership in the checklist"
                  className="rounded-lg border border-slate-300 px-4 py-2 text-[15px] font-semibold text-slate-400"
                >
                  Connect
                </button>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
