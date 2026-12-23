import { Link, useParams } from 'react-router'
import { useSoldSale } from '../features/sold/api'
import { badgeLabels, saleMultiple, salePrice, saleTitle } from '../features/sold/format'
import { shortDate } from '../lib/format'
import { PageError } from '../components/page-error'

/** /sold/<dealId>: one public sale. */
export function SoldSalePage() {
  const { saleId = '' } = useParams()
  const sale = useSoldSale(saleId)
  if (sale.isLoadingError) return <PageError error={sale.error} onRetry={() => void sale.refetch()} />
  if (sale.isPending) return <p className="mx-auto max-w-4xl px-6 py-16 text-slate-500" aria-busy="true">Loading…</p>
  const s = sale.data
  const multiple = saleMultiple(s.multipleX100)

  return (
    <div className="mx-auto max-w-4xl px-6 py-12">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/sold" className="hover:text-ink">Recently sold</Link> /</li>
          <li aria-current="page" className="text-ink">{saleTitle(s)}</li>
        </ol>
      </nav>
      <p className="mt-6 text-sm text-slate-500">{s.categoryLabel} · sold {shortDate(s.completedOn)}</p>
      <h1 className="font-display mt-2 text-5xl">{saleTitle(s)}</h1>
      <dl className="mt-8 grid gap-6 rounded-2xl border border-slate-200 bg-white p-7 sm:grid-cols-2">
        <Fact label={s.visibility === 'full' ? 'Sale price' : 'Price range'} value={salePrice(s)} />
        <Fact label="Multiple" value={multiple ?? (s.mrrBand === 'Not shown' ? 'Not shown' : 'No revenue at sale')} />
        <Fact label="Revenue at sale" value={s.mrrBand} />
        <Fact label="Business model" value={s.businessModel.replace(/_/g, ' ')} />
        {s.daysToSell !== null && <Fact label="Time to sell" value={`${s.daysToSell} days`} />}
      </dl>
      {s.badges.length > 0 && (
        <ul className="mt-6 flex flex-wrap gap-2">
          {s.badges.map((b) => (
            <li key={b} className="rounded-full bg-emerald-50 px-3 py-1 text-sm font-semibold text-emerald-800">{badgeLabels[b]}</li>
          ))}
        </ul>
      )}
      <p className="mt-10 text-slate-600">
        Thinking of selling a business like this? <Link to="/valuation" className="font-semibold text-brand-700">Estimate its value</Link>{' '}
        or <Link to="/studio/listings/new" className="font-semibold text-brand-700">list your SaaS</Link>.
      </p>
    </div>
  )
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm font-semibold text-slate-500">{label}</dt>
      <dd className="mt-1 text-lg text-ink">{value}</dd>
    </div>
  )
}
