import { useId, useState } from 'react'
import { centsToText, currencySymbol, moneyTextToCents, symbolPadding } from '../../lib/format'
import { useSaveChannel } from './api'
import { EditorShell, inputClass, Labeled } from './editors'
import type { StudioProduct } from './schemas'

/** Live or in review: the answers buyers rely on most can't change. */
function answersLocked(product: StudioProduct): boolean {
  const status = product.listing?.status
  return status === 'published' || status === 'pending_review'
}

/** "12,500" → 12500. Null for anything that isn't a whole number. */
function wholeNumber(text: string): number | null {
  const digits = text.replace(/[,\s]/g, '')
  if (!/^\d{1,15}$/.test(digits)) return null
  return Number(digits)
}

/** A loss is typed with a minus sign: "-120.50". */
function signedMoneyTextToCents(text: string): number | null {
  const t = text.trim()
  if (!t.startsWith('-')) return moneyTextToCents(t)
  const cents = moneyTextToCents(t.slice(1))
  return cents === null ? null : -cents
}

function YesNo({ legend, hint, value, disabled, onChange }: {
  legend: string
  hint: string
  value: boolean | null
  disabled: boolean
  onChange: (value: boolean) => void
}) {
  const id = useId()
  return (
    <fieldset disabled={disabled} aria-describedby={`${id}-hint`} className="disabled:opacity-60">
      <legend className="text-sm font-medium text-slate-700">{legend}</legend>
      <div className="mt-1 flex gap-5">
        {[true, false].map((answer) => (
          <label key={String(answer)} className="flex items-center gap-2 text-[15px]">
            <input type="radio" name={id} required checked={value === answer} onChange={() => onChange(answer)} className="size-4 accent-brand-600" />
            {answer ? 'Yes' : 'No'}
          </label>
        ))}
      </div>
      <p id={`${id}-hint`} className="mt-1 text-sm text-slate-500">{hint}</p>
    </fieldset>
  )
}

/** A YouTube channel's facts: where it is, who watches it and what it earns. */
export function ChannelDetailsEditor({ product, onDone }: { product: StudioProduct; onDone: () => void }) {
  const save = useSaveChannel(product.id)
  const saved = product.channel
  const locked = saved !== null && answersLocked(product)
  const currency = product.listing?.currency ?? 'USD'
  const [url, setUrl] = useState(saved?.channelUrl ?? '')
  const [niche, setNiche] = useState(saved?.niche ?? '')
  const [subscribers, setSubscribers] = useState(saved ? String(saved.subscribers) : '')
  const [views, setViews] = useState(saved ? String(saved.monthlyViews) : '')
  const [monetized, setMonetized] = useState<boolean | null>(saved?.monetized ?? null)
  const [brandAccount, setBrandAccount] = useState<boolean | null>(saved?.brandAccount ?? null)
  const [strikes, setStrikes] = useState(saved?.activeStrikes ?? 0)
  const [notes, setNotes] = useState(saved?.contentNotes ?? '')
  const [revenue, setRevenue] = useState(centsToText(saved?.monthlyRevenueCents ?? null))
  const [profit, setProfit] = useState(centsToText(saved?.monthlyProfitCents ?? null))
  const [formError, setFormError] = useState('')
  const reviewStatus = product.channelReview?.status
  const reviewAtStake = !locked && (reviewStatus === 'pending' || reviewStatus === 'approved')

  function submit() {
    setFormError('')
    const subscriberCount = wholeNumber(subscribers)
    const viewCount = wholeNumber(views)
    const revenueCents = locked ? saved.monthlyRevenueCents : moneyTextToCents(revenue)
    const profitCents = profit.trim() === '' ? null : signedMoneyTextToCents(profit)
    if (subscriberCount === null) return setFormError('Subscribers must be a whole number.')
    if (viewCount === null) return setFormError('Monthly views must be a whole number.')
    if (revenueCents === null) return setFormError('Monthly revenue isn’t a valid amount. Enter 0 if the channel earns nothing yet.')
    if (profit.trim() !== '' && profitCents === null) return setFormError('Monthly profit isn’t a valid amount.')
    if (monetized === null || brandAccount === null) return setFormError('Answer both questions about the channel.')
    save.mutate(
      {
        platform: 'youtube',
        channelUrl: url.trim(),
        niche: niche.trim(),
        subscribers: subscriberCount,
        monthlyViews: viewCount,
        monetized,
        brandAccount,
        activeStrikes: strikes,
        contentNotes: notes.trim(),
        monthlyRevenueCents: revenueCents,
        monthlyProfitCents: profitCents,
      },
      { onSuccess: onDone },
    )
  }

  const money = (id: string, value: string, set: (v: string) => void, options: { required?: boolean; disabled?: boolean } = {}) => (
    <div className="relative">
      <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(currency)}</span>
      <input id={id} inputMode="decimal" autoComplete="off" value={value} onChange={(e) => set(e.target.value)} {...options}
        className={`${inputClass} ${symbolPadding(currency)} font-mono disabled:bg-slate-100 disabled:text-slate-500`} />
    </div>
  )

  return (
    <EditorShell
      pending={save.isPending}
      error={formError ? new Error(formError) : save.error}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <p className="text-sm text-slate-600">
        Buyers see these on your listing as your own statement. Use averages over the last three months or longer.
      </p>
      {locked && (
        <p className="rounded-lg bg-slate-100 p-3 text-sm text-slate-700">
          The channel link, revenue, monetization and Brand Account answers are locked while you’re listed or in review.
        </p>
      )}
      {reviewAtStake && (
        <p className="rounded-lg bg-orange-50 p-3 text-sm text-orange-900">
          Changing the channel link or the monthly revenue ends your {reviewStatus === 'pending' ? 'pending' : 'current'} revenue review, and you’ll need to send your exports again.
        </p>
      )}
      <Labeled label="Channel link">
        {(id) => (
          <input id={id} required maxLength={200} inputMode="url" autoComplete="off" placeholder="https://www.youtube.com/@yourchannel" value={url} disabled={locked}
            onChange={(e) => setUrl(e.target.value)} className={`${inputClass} disabled:bg-slate-100 disabled:text-slate-500`} />
        )}
      </Labeled>
      <Labeled label="Niche">
        {(id) => (
          <input id={id} required maxLength={80} placeholder="Personal finance explainers" value={niche} onChange={(e) => setNiche(e.target.value)} className={inputClass} />
        )}
      </Labeled>
      <div className="grid gap-3 sm:grid-cols-2">
        <Labeled label="Subscribers">
          {(id) => <input id={id} required inputMode="numeric" autoComplete="off" value={subscribers} onChange={(e) => setSubscribers(e.target.value)} className={`${inputClass} font-mono`} />}
        </Labeled>
        <Labeled label="Monthly views">
          {(id) => <input id={id} required inputMode="numeric" autoComplete="off" value={views} onChange={(e) => setViews(e.target.value)} className={`${inputClass} font-mono`} />}
        </Labeled>
        <Labeled label="Monthly revenue">{(id) => money(id, revenue, setRevenue, { required: true, disabled: locked })}</Labeled>
        <Labeled label="Monthly profit (optional)">{(id) => money(id, profit, setProfit)}</Labeled>
        <YesNo legend="Is it in the YouTube Partner Program?" hint="That is, monetized with ads." value={monetized} disabled={locked} onChange={setMonetized} />
        <YesNo legend="Is it on a Brand Account?" hint="A channel changes owner through its Brand Account. You can move it to one in YouTube’s settings."
          value={brandAccount} disabled={locked} onChange={setBrandAccount} />
      </div>
      <Labeled label="Active strikes">
        {(id) => (
          <select id={id} value={strikes} onChange={(e) => setStrikes(Number(e.target.value))} className={inputClass}>
            {[0, 1, 2, 3].map((n) => <option key={n} value={n}>{n === 0 ? 'None' : n}</option>)}
          </select>
        )}
      </Labeled>
      <Labeled label="Content notes (optional)">
        {(id) => (
          <textarea id={id} rows={3} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)} className={inputClass}
            placeholder="Reused, licensed or AI-generated content, music rights, and past strikes" />
        )}
      </Labeled>
    </EditorShell>
  )
}
