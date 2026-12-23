import { EmptyState } from '../../components/empty-state'
import { SaveSearchButton } from '../watch/save-search'
import { useBuyerUpdatesAction, useSellAction, valuationAction } from './calls-to-action'
import { emptyFilters } from './filters'

/**
 * Nothing is listed at all and no filter is set. Instead of "0 listings" and
 * an empty grid: one panel for buyers, one for sellers.
 */
export function NoSupply() {
  const updates = useBuyerUpdatesAction('empty_marketplace')
  const sell = useSellAction('Start a listing')
  return (
    <div className="mt-8 grid gap-5 md:grid-cols-2">
      <EmptyState
        title="Hear about new listings first"
        actions={[updates]}
        extra={
          <SaveSearchButton
            filters={emptyFilters}
            label="Get listing alerts"
            className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400"
          />
        }
      >
        <p>
          Nothing is for sale right now. Turn on listing alerts and we'll email you when something is listed, or subscribe to the
          weekly digest.
        </p>
      </EmptyState>
      <EmptyState title="Selling something you built?" actions={[sell, valuationAction]}>
        <p>
          List it now and it's among the first that buyers see here. Selling software and not sure what to ask? The valuation
          calculator gives you a price range from your revenue and growth.
        </p>
      </EmptyState>
    </div>
  )
}
