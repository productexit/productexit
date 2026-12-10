import { useRef, useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../../components/form'
import {
  useEndListingPromotion,
  useSetListingPromotion,
  useShowListingToEveryone,
  type AdminListingDetail,
  type ListingPromotion,
  type PromotionEndRule,
} from '../../features/admin/listings-api'
import { longDate, promotionLastDay } from '../../lib/format'

const inputClass =
  'mt-1 block rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function endRuleLabel(rule: PromotionEndRule): string {
  switch (rule) {
    case 'days':
      return 'For a number of days'
    case 'date':
      return 'Until a date (UTC)'
    case 'until_sold':
      return 'Until sold'
    case 'until_removed':
      return 'Until removed'
    default: {
      const exhaustive: never = rule
      return exhaustive
    }
  }
}

const rules: PromotionEndRule[] = ['days', 'date', 'until_sold', 'until_removed']

function activeUntil(p: ListingPromotion): string {
  switch (p.endRule) {
    case 'days':
    case 'date':
      return p.endsAt ? `until ${promotionLastDay(p.endsAt)}` : ''
    case 'until_sold':
      return 'until sold'
    case 'until_removed':
      return 'until removed'
    default: {
      const exhaustive: never = p.endRule
      return exhaustive
    }
  }
}

function endedWhy(p: ListingPromotion): string {
  if (!p.active && p.endedAt === null) return 'expired'
  switch (p.endReason) {
    case 'sold':
      return 'sold'
    case 'removed':
      return 'removed'
    case 'relisted':
      return 'the listing was relisted — promote the new listing'
    case 'admin':
    case '':
      return 'ended by staff'
    default: {
      const exhaustive: never = p.endReason
      return exhaustive
    }
  }
}

/** Free featuring (success fee waived while it runs) and the early-access shortcut, for admins. */
export function PromotionSection({ l }: { l: AdminListingDetail }) {
  const set = useSetListingPromotion(l.id)
  const end = useEndListingPromotion(l.id)
  const everyone = useShowListingToEveryone(l.id)
  const heading = useRef<HTMLHeadingElement>(null)
  const promo = l.promotion
  const [openedAt] = useState(() => Date.now())
  const inEarlyAccess = l.status === 'published' && l.publicAt !== null && new Date(l.publicAt).getTime() > openedAt
  const open = !['sold', 'removed', 'ended', 'withdrawn'].includes(l.status)

  const [rule, setRule] = useState<PromotionEndRule>('days')
  const [days, setDays] = useState('30')
  const [endsOn, setEndsOn] = useState('')
  const [note, setNote] = useState('')
  const [alsoEarly, setAlsoEarly] = useState(true)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (set.isPending) return
    set.mutate(
      {
        endRule: rule,
        ...(rule === 'days' ? { days: Number(days) } : {}),
        ...(rule === 'date' ? { endsOn } : {}),
        note: note.trim(),
        endEarlyAccess: inEarlyAccess && alsoEarly,
      },
      { onSuccess: () => heading.current?.focus() },
    )
  }

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="promotion-heading">
      <h3 id="promotion-heading" ref={heading} tabIndex={-1} className="text-xl font-bold focus:outline-none">Featured promotion</h3>
      <div className="mt-3 space-y-3">
        {promo?.active ? (
          <div>
            <p className="font-semibold">Featured and success fee waived {activeUntil(promo)}</p>
            {promo.note && <p className="whitespace-pre-wrap text-slate-700">{promo.note}</p>}
            <p className="text-sm text-slate-500">Set by {promo.createdByName} on {longDate(promo.createdAt)}</p>
            {l.canAct && (
              <button
                type="button"
                aria-disabled={end.isPending || undefined}
                onClick={() => {
                  if (end.isPending) return
                  end.mutate(undefined, { onSuccess: () => heading.current?.focus() })
                }}
                className="press mt-2 rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-60"
              >
                End promotion
              </button>
            )}
            <FormError error={end.error} />
          </div>
        ) : (
          promo && (
            <p className="text-slate-700">
              Last promotion ended {promo.endedAt ? longDate(promo.endedAt) : promo.endsAt ? promotionLastDay(promo.endsAt) : longDate(promo.createdAt)} ({endedWhy(promo)})
            </p>
          )
        )}

        {inEarlyAccess && l.publicAt && (
          <div>
            <p>In early access until {longDate(l.publicAt)}. It joins the featured strip once public.</p>
            {l.canAct && (
              <button
                type="button"
                aria-disabled={everyone.isPending || undefined}
                onClick={() => {
                  if (everyone.isPending) return
                  everyone.mutate(undefined, { onSuccess: () => heading.current?.focus() })
                }}
                className="press mt-2 rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-60"
              >
                End early access now
              </button>
            )}
            <FormError error={everyone.error} />
          </div>
        )}

        {l.canAct && open && (
          <form onSubmit={onSubmit} className="space-y-3">
            <fieldset>
              <legend className="text-sm font-medium text-slate-700">How long</legend>
              <div className="mt-1 space-y-2">
                {rules.map((r) => (
                  <div key={r} className="flex flex-wrap items-center gap-3">
                    <label className="flex items-center gap-2 text-[15px]">
                      <input type="radio" name="promotion-rule" checked={rule === r} onChange={() => setRule(r)} />
                      {endRuleLabel(r)}
                    </label>
                    {r === 'days' && rule === 'days' && (
                      <input type="number" min={1} aria-label="Number of days" value={days} onChange={(e) => setDays(e.target.value)} className={`${inputClass} mt-0 w-24`} />
                    )}
                    {r === 'date' && rule === 'date' && (
                      <input type="date" aria-label="End date (UTC)" value={endsOn} onChange={(e) => setEndsOn(e.target.value)} className={`${inputClass} mt-0`} />
                    )}
                  </div>
                ))}
              </div>
            </fieldset>
            <label className="block text-sm font-medium text-slate-700">
              Note
              <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={2} maxLength={500} className={`${inputClass} w-full`} />
            </label>
            {inEarlyAccess && (
              <label className="flex items-center gap-2 text-[15px]">
                <input type="checkbox" checked={alsoEarly} onChange={(e) => setAlsoEarly(e.target.checked)} /> Also end early access now
              </label>
            )}
            <FormError error={set.error} />
            <div className="max-w-xs">
              <SubmitButton pending={set.isPending}>{promo?.active ? 'Replace promotion' : 'Feature this listing'}</SubmitButton>
            </div>
          </form>
        )}

        <p className="text-sm text-slate-500">
          A promotion only shows once the listing is published and public. Deals opened while it runs carry no success fee.
        </p>
      </div>
    </section>
  )
}
