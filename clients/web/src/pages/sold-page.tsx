import { Link, useSearchParams } from 'react-router'
import { FactList } from '../components/fact-list'
import { EmptyState } from '../components/empty-state'
import { useSellAction, valuationAction } from '../features/marketplace/calls-to-action'
import { DigestPanel } from '../features/newsletter/digest-form'
import { useCaseStudies, useSoldAggregates, useSoldSales } from '../features/sold/api'
import { badgeLabels, saleMultiple, salePrice, saleTitle } from '../features/sold/format'
import type { SoldSale } from '../features/sold/schemas'
import { shortDate } from '../lib/format'
import { soldReading } from '../lib/page-copy'

/** /sold: what software businesses sold for, the category medians, and the success stories. */
export function SoldPage() {
  const [params, setParams] = useSearchParams()
  const category = params.get('category') ?? ''
  const sales = useSoldSales(category)
  const aggregates = useSoldAggregates()
  const stories = useCaseStudies()
  const categories = aggregates.data?.categories.filter((c) => c.sampleSize > 0) ?? []
  const sell = useSellAction()
  // No public sale anywhere yet: one panel replaces the empty table and the empty list.
  const nothingSold = aggregates.isSuccess && categories.length === 0 && (stories.data?.length ?? 0) === 0

  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/listings" className="hover:text-ink">Marketplace</Link> /</li>
          <li aria-current="page" className="text-ink">Recently sold</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">Recently sold</h1>
      <p className="mt-4 max-w-3xl text-lg leading-relaxed text-slate-600">
        Software businesses that closed on Product Exit. Each sale shows what the business sold for as a multiple of its annual revenue,
        and how long it took to sell. Sellers choose how much they show.
      </p>

      {nothingSold ? (
        <EmptyState
          title="The first sales will appear here"
          headingLevel={2}
          className="mt-10"
          actions={[valuationAction, { to: '/guides/how-to-value-a-saas', label: 'How to value a SaaS business' }, sell]}
        >
          <p>
            When a deal closes on Product Exit, the seller chooses whether the sale is shown here, by name or anonymously. Category
            medians appear once a category has {aggregates.data.minSample} public sales.
          </p>
          <p>Until then, the valuation calculator prices a software or SaaS business from its revenue, growth and churn.</p>
        </EmptyState>
      ) : (
      <>
      <section aria-labelledby="medians-heading" className="mt-10">
        <h2 id="medians-heading" className="font-display text-2xl">Category medians</h2>
        {aggregates.isPending ? (
          <p className="mt-4 text-slate-500" aria-busy="true">Loading…</p>
        ) : categories.length === 0 ? (
          <p className="mt-4 text-slate-600">No sales are public yet. Medians appear once a category has {aggregates.data?.minSample ?? 5} public sales.</p>
        ) : (
          <div className="mt-4 overflow-x-auto">
            <table className="w-full min-w-[32rem] text-left text-[15px]">
              <thead className="border-b border-slate-200 text-slate-600">
                <tr>
                  <th scope="col" className="py-2 font-semibold">Category</th>
                  <th scope="col" className="py-2 font-semibold">Sales</th>
                  <th scope="col" className="py-2 font-semibold">Median multiple</th>
                  <th scope="col" className="py-2 font-semibold">Median days to sell</th>
                </tr>
              </thead>
              <tbody>
                {categories.map((c) => {
                  const multiple = c.medianMultipleX100
                  return (
                    <tr key={c.category} className="border-b border-slate-100">
                      <th scope="row" className="py-3 font-semibold text-ink">
                        <button type="button" onClick={() => setParams({ category: c.category })} className="hover:text-brand-700">{c.label}</button>
                      </th>
                      <td className="py-3">{c.sampleSize}</td>
                      <td className="py-3">{multiple !== null ? `${(multiple / 100).toFixed(2)}x` : `Needs ${aggregates.data?.minSample ?? 5} sales`}</td>
                      <td className="py-3">{c.medianDaysToSell !== null ? `${c.medianDaysToSell} days` : '—'}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section aria-labelledby="sales-heading" className="mt-12">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h2 id="sales-heading" className="font-display text-2xl">Sales</h2>
          <label className="text-sm text-slate-600">
            Category{' '}
            <select
              value={category}
              onChange={(e) => setParams(e.target.value ? { category: e.target.value } : {})}
              className="ml-2 rounded-lg border border-slate-300 bg-white px-3 py-2 text-ink"
            >
              <option value="">All categories</option>
              {(aggregates.data?.categories ?? []).map((c) => (
                <option key={c.category} value={c.category}>{c.label}</option>
              ))}
            </select>
          </label>
        </div>
        {sales.isPending ? (
          <p className="mt-6 text-slate-500" aria-busy="true">Loading…</p>
        ) : sales.isLoadingError ? (
          <p role="alert" className="mt-6 text-red-700">{sales.error.message}</p>
        ) : sales.data.length === 0 ? (
          <EmptyState
            title={category ? 'No public sales in this category yet' : 'No public sales yet'}
            className="mt-6"
            actions={[valuationAction]}
            extra={category ? (
              <button type="button" onClick={() => setParams({})} className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400">
                Show all categories
              </button>
            ) : undefined}
          >
            <p>Sellers choose whether a closed deal is shown here. The valuation calculator gives a price range in the meantime.</p>
          </EmptyState>
        ) : (
          <ul className="mt-6 grid gap-5 md:grid-cols-2 xl:grid-cols-3">
            {sales.data.map((s) => <li key={s.id} className="flex"><SaleCard sale={s} /></li>)}
          </ul>
        )}
      </section>

      </>
      )}

      {stories.data && stories.data.length > 0 && (
        <section aria-labelledby="stories-heading" className="mt-14">
          <h2 id="stories-heading" className="font-display text-2xl">Success stories</h2>
          <ul className="mt-6 grid gap-5 md:grid-cols-2">
            {stories.data.map((cs) => (
              <li key={cs.id} className="rounded-2xl border border-slate-200 bg-white p-6">
                <Link to={`/sold/stories/${cs.id}`} className="font-display text-2xl text-ink hover:text-brand-700">{cs.headline}</Link>
                <p className="mt-2 text-slate-600">{cs.summary.length > 160 ? `${cs.summary.slice(0, 160)}…` : cs.summary}</p>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="reading-heading" className="mt-14 max-w-3xl">
        <h2 id="reading-heading" className="font-display text-2xl">How to read these figures</h2>
        <FactList facts={soldReading} className="mt-4 text-slate-600" />
      </section>

      <DigestPanel source="sold" title="Follow the market" className="mt-14">
        New listings, recent sales and one guide, by email every Monday.
      </DigestPanel>
    </div>
  )
}

function SaleCard({ sale }: { sale: SoldSale }) {
  const multiple = saleMultiple(sale.multipleX100)
  return (
    <Link to={`/sold/${sale.id}`} className="flex w-full flex-col rounded-2xl border border-slate-200 bg-white p-6 hover:border-brand-600">
      <p className="text-sm text-slate-500">{sale.categoryLabel} · sold {shortDate(sale.completedOn)}</p>
      <h3 className="font-display mt-2 text-2xl text-ink">{saleTitle(sale)}</h3>
      <p className="mt-3 text-lg font-semibold text-ink">{salePrice(sale)}</p>
      <dl className="mt-4 grid grid-cols-2 gap-3 text-sm text-slate-600">
        <div><dt className="font-semibold text-slate-500">Revenue</dt><dd>{sale.mrrBand}</dd></div>
        <div><dt className="font-semibold text-slate-500">Multiple</dt><dd>{multiple ?? 'No revenue at sale'}</dd></div>
        {sale.daysToSell !== null && (
          <div><dt className="font-semibold text-slate-500">Time to sell</dt><dd>{sale.daysToSell} days</dd></div>
        )}
      </dl>
      {sale.badges.length > 0 && (
        <ul className="mt-4 flex flex-wrap gap-2">
          {sale.badges.map((b) => (
            <li key={b} className="rounded-full bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-800">{badgeLabels[b]}</li>
          ))}
        </ul>
      )}
    </Link>
  )
}
