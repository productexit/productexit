import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import {
  intervalLabel,
  BUYER_PRO,
  subjectTypeSchema,
  useAdminCatalog,
  useAdminEntitlements,
  useGrantEntitlement,
  useRevokeEntitlement,
  useSaveBillingProduct,
  type BillingKind,
  type BillingProduct,
  type SubjectType,
} from '../../features/billing/api'
import { amountHint, longDate, moneyTextToCents } from '../../lib/format'
import { formatMoney } from '../../lib/money'

const field = 'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** The catalog of things Product Exit sells, and manual entitlement grants. Saving syncs the price to Stripe. */
export function AdminBillingPage() {
  const catalog = useAdminCatalog()
  const [editing, setEditing] = useState<BillingProduct | 'new' | null>(null)
  return (
    <div>
      <p className="mb-2">
        <Link to="/admin/billing" className="text-sm font-semibold text-brand-700 hover:text-brand-800">← Revenue and review calls</Link>
      </p>
      <h2 className="text-3xl font-bold tracking-tight">Billing catalog</h2>
      <p className="mt-1 text-slate-600">
        Code refers to a product by its key. Saving creates or updates the Stripe product and price, so the amount lives in one place.
      </p>
      {catalog.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading…</p>
      ) : catalog.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{catalog.error.message}</p>
      ) : (
        <section className="mt-6 rounded-2xl border border-slate-200 bg-white p-6">
          <div className="flex items-center justify-between">
            <h3 className="text-xl font-bold">Products</h3>
            <button type="button" onClick={() => setEditing('new')} className="rounded-md bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800">
              New product
            </button>
          </div>
          {catalog.data.length === 0 ? (
            <p className="mt-3 text-slate-600">Nothing in the catalog yet.</p>
          ) : (
            <ul className="mt-3 divide-y divide-slate-100">
              {catalog.data.map((p) => (
                <li key={p.key} className="flex flex-wrap items-center justify-between gap-3 py-3">
                  <div>
                    <p className="font-semibold">{p.name} <code className="ml-1 text-sm font-normal text-slate-500">{p.key}</code></p>
                    <p className="text-sm text-slate-600">
                      {formatMoney(p.amountCents, p.currency.toUpperCase())} {intervalLabel(p)} · {p.active ? 'On sale' : 'Off sale'} ·{' '}
                      {p.synced ? 'Synced to Stripe' : 'Not synced to Stripe'}
                    </p>
                  </div>
                  <button type="button" onClick={() => setEditing(p)} className="text-sm font-semibold text-brand-700 hover:text-brand-800">Edit</button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      {editing !== null && (
        <ProductForm key={editing === 'new' ? 'new' : editing.key} product={editing === 'new' ? null : editing} onDone={() => setEditing(null)} />
      )}
      <Entitlements products={catalog.data ?? []} />
    </div>
  )
}

function ProductForm({ product, onDone }: { product: BillingProduct | null; onDone: () => void }) {
  const save = useSaveBillingProduct()
  const [key, setKey] = useState(product?.key ?? '')
  const [name, setName] = useState(product?.name ?? '')
  const [description, setDescription] = useState(product?.description ?? '')
  const [kind, setKind] = useState<BillingKind>(product?.kind ?? 'one_time')
  const [amount, setAmount] = useState(product ? (product.amountCents / 100).toFixed(2) : '')
  const [amountError, setAmountError] = useState('')
  const [currency, setCurrency] = useState(product?.currency ?? 'usd')
  const [interval, setInterval] = useState<'month' | 'year'>(product?.interval === 'year' ? 'year' : 'month')
  const [active, setActive] = useState(product?.active ?? true)
  const [subject, setSubject] = useState<SubjectType>(product?.metadata.subject === 'listing' ? 'listing' : 'user')
  const [days, setDays] = useState(typeof product?.metadata.duration_days === 'number' ? String(product.metadata.duration_days) : '')

  const [pro, setPro] = useState(product?.metadata.grants === BUYER_PRO)
  const canBePro = kind === 'subscription' && subject === 'user'

  function submit(e: FormEvent) {
    e.preventDefault()
    const amountCents = moneyTextToCents(amount)
    setAmountError(amountCents === null ? amountHint : '')
    if (amountCents === null) return
    const metadata: Record<string, unknown> = { ...product?.metadata, subject }
    delete metadata.duration_days
    // Only the Pro grant is edited here. A boost package or an extra seat keeps its own.
    if (canBePro && pro) metadata.grants = BUYER_PRO
    else if (metadata.grants === BUYER_PRO) delete metadata.grants
    if (kind === 'one_time' && days.trim() !== '') metadata.duration_days = Number(days)
    save.mutate(
      {
        key,
        draft: {
          name, description, kind, currency, active, metadata,
          amountCents,
          interval: kind === 'subscription' ? interval : '',
        },
      },
      { onSuccess: onDone },
    )
  }

  return (
    <form onSubmit={submit} className="mt-6 space-y-4 rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-xl font-bold">{product ? `Edit ${product.key}` : 'New product'}</h3>
      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block text-sm font-medium text-slate-700">
          Key
          <input className={field} value={key} onChange={(e) => setKey(e.target.value)} disabled={product !== null} placeholder="featured_7d" required />
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Name
          <input className={field} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} required />
        </label>
      </div>
      <label className="block text-sm font-medium text-slate-700">
        Description
        <input className={field} value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} />
      </label>
      <div className="grid gap-4 sm:grid-cols-4">
        <label className="block text-sm font-medium text-slate-700">
          Kind
          <select className={field} value={kind} onChange={(e) => setKind(e.target.value as BillingKind)}>
            <option value="one_time">One-time</option>
            <option value="subscription">Subscription</option>
          </select>
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Amount
          <input className={field} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} required />
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Currency
          <input className={field} value={currency} onChange={(e) => setCurrency(e.target.value)} maxLength={3} required />
        </label>
        {kind === 'subscription' ? (
          <label className="block text-sm font-medium text-slate-700">
            Interval
            <select className={field} value={interval} onChange={(e) => setInterval(e.target.value === 'year' ? 'year' : 'month')}>
              <option value="month">Monthly</option>
              <option value="year">Yearly</option>
            </select>
          </label>
        ) : (
          <label className="block text-sm font-medium text-slate-700">
            Lasts (days)
            <input className={field} inputMode="numeric" value={days} onChange={(e) => setDays(e.target.value)} placeholder="no end" />
          </label>
        )}
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block text-sm font-medium text-slate-700">
          Applies to
          <select className={field} value={subject} onChange={(e) => setSubject(subjectTypeSchema.parse(e.target.value))}>
            <option value="user">The buyer's account</option>
            <option value="listing">One of their listings</option>
          </select>
        </label>
        {canBePro && (
          <label className="mt-6 flex items-center gap-2 text-sm font-medium text-slate-700">
            <input type="checkbox" checked={pro} onChange={(e) => setPro(e.target.checked)} /> Pro buyer membership plan
          </label>
        )}
        <label className="mt-6 flex items-center gap-2 text-sm font-medium text-slate-700">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} /> On sale
        </label>
      </div>
      {amountError && <p role="alert" className="text-sm text-red-700">Amount: {amountError}</p>}
      <FormError error={save.error} />
      <div className="flex gap-3">
        <button type="submit" disabled={save.isPending} className="rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60">
          {save.isPending ? 'Saving…' : 'Save and sync to Stripe'}
        </button>
        <button type="button" onClick={onDone} className="rounded-md border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Cancel</button>
      </div>
    </form>
  )
}

/** Bought but not started: a featured placement waiting its turn. */
function isScheduled(e: { startsAt: string }): boolean {
  return new Date(e.startsAt).getTime() > Date.now()
}

function Entitlements({ products }: { products: BillingProduct[] }) {
  const [userId, setUserId] = useState('')
  const [lookup, setLookup] = useState<string | null>(null)
  const list = useAdminEntitlements(lookup)
  const grant = useGrantEntitlement()
  const revoke = useRevokeEntitlement()
  const [productKey, setProductKey] = useState('')
  const [subjectId, setSubjectId] = useState('')
  const chosen = products.find((p) => p.key === productKey)
  const subjectType: SubjectType = chosen?.metadata.subject === 'listing' ? 'listing' : 'user'

  return (
    <section className="mt-6 rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-xl font-bold">Entitlements</h3>
      <p className="mt-1 text-sm text-slate-600">Grant or revoke by hand. Both are recorded in the audit log.</p>
      <form
        className="mt-4 flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault()
          setLookup(userId.trim() || null)
        }}
      >
        <label className="block text-sm font-medium text-slate-700">
          User id
          <input className={field} value={userId} onChange={(e) => setUserId(e.target.value)} />
        </label>
        <button type="submit" className="rounded-md border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Look up</button>
      </form>
      {lookup && (
        <div className="mt-4">
          {list.isPending ? (
            <p className="text-slate-500 animate-loading">Loading…</p>
          ) : list.isLoadingError ? (
            <p role="alert" className="text-red-700">{list.error.message}</p>
          ) : list.data.length === 0 ? (
            <p className="text-slate-600">No entitlements.</p>
          ) : (
            <ul className="divide-y divide-slate-100">
              {list.data.map((e) => (
                <li key={e.id} className="flex flex-wrap items-center justify-between gap-3 py-2">
                  <span>
                    {e.productName} · {e.source} · {e.active ? 'active' : e.revokedAt ? 'revoked' : isScheduled(e) ? 'scheduled' : 'ended'}
                    {e.endsAt && ` · until ${longDate(e.endsAt)}`}
                  </span>
                  {(e.active || (!e.revokedAt && isScheduled(e))) && (
                    <button type="button" disabled={revoke.isPending} onClick={() => revoke.mutate(e.id)} className="text-sm font-semibold text-red-700 hover:text-red-900">
                      Revoke
                    </button>
                  )}
                </li>
              ))}
            </ul>
          )}
          <FormError error={revoke.error} />
          <form
            className="mt-4 flex flex-wrap items-end gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              grant.mutate({ userId: lookup, productKey, subjectType, subjectId: subjectType === 'listing' ? subjectId.trim() : undefined })
            }}
          >
            <label className="block text-sm font-medium text-slate-700">
              Grant
              <select className={field} value={productKey} onChange={(e) => setProductKey(e.target.value)} required>
                <option value="">Choose a product</option>
                {products.map((p) => <option key={p.key} value={p.key}>{p.name}</option>)}
              </select>
            </label>
            {subjectType === 'listing' && (
              <label className="block text-sm font-medium text-slate-700">
                Product id of the listing
                <input className={field} value={subjectId} onChange={(e) => setSubjectId(e.target.value)} required />
              </label>
            )}
            <button type="submit" disabled={grant.isPending} className="rounded-md bg-ink px-4 py-2 font-semibold text-white hover:bg-slate-800 disabled:opacity-60">Grant</button>
          </form>
          <FormError error={grant.error} />
        </div>
      )}
    </section>
  )
}
