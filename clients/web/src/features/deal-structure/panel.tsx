import type { FormEvent } from 'react'
import { FormError, SubmitButton } from '../../components/form'
import { longDate, money as formatDealMoney } from '../../lib/format'
import { SignatureFields } from '../deals/signature-field'
import type { AssetType } from '../marketplace/schemas'
import { signingError, useDocumentSigning } from '../deals/signing'
import { useDealStructure, useStructureMutation, type DealStructure } from './api'

type Role = 'buyer' | 'seller'

const cents = (dollars: FormDataEntryValue | null) => Math.round(Number(dollars ?? 0) * 100)
const field = (form: FormData, name: string) => String(form.get(name) ?? '').trim()

/** The deal's shape beyond the price: share sale, seller note, earnout and support. */
export function DealStructurePanel({ dealId, role, status, currency, assetType, escrowOpen = false }: {
  dealId: string
  role: Role
  status: string
  currency?: string
  /** A social channel takes no earnout. */
  assetType: AssetType
  /** Escrow.com has a transaction for this deal, so a note can't be agreed any more. */
  escrowOpen?: boolean
}) {
  const q = useDealStructure(dealId)
  if (q.isPending) return null
  if (q.error) return <FormError error={q.error} />
  const s = q.data
  const open = ['awaiting_signatures', 'loi', 'due_diligence', 'awaiting_funding'].includes(status)
  const closed = status === 'cancelled' || status === 'refunded'
  const completed = status === 'completed'

  return (
    <section aria-labelledby="structure-heading" className="space-y-8">
      <h2 id="structure-heading" className="text-xl font-bold">Deal structure</h2>
      <p className="text-sm text-slate-600">
        {s.saleType === 'share' ? 'Share sale: the company itself changes hands.' : 'Asset sale: the business assets change hands.'}
      </p>
      {s.saleType === 'share' && (
        <DisclosureBlock dealId={dealId} role={role} current={s.disclosure} editable={open && role === 'seller'} />
      )}
      {open && (!escrowOpen || s.sellerNote?.status === 'accepted') && <SellerNoteBlock currency={currency} dealId={dealId} role={role} structure={s} />}
      {s.sellerNote?.status === 'accepted' && <Schedule currency={currency} dealId={dealId} role={role} structure={s} />}
      {!closed && assetType !== 'social_channel' && <EarnoutBlock currency={currency} dealId={dealId} role={role} structure={s} locked={completed} />}
      {!closed && <TransitionBlock dealId={dealId} role={role} structure={s} completed={completed} />}
    </section>
  )
}

function DisclosureBlock({ dealId, role, current, editable }: { dealId: string; role: Role; current: DealStructure['disclosure']; editable: boolean }) {
  const save = useStructureMutation<FormData>(dealId, (form) => ({
    path: `/api/v1/deals/${dealId}/disclosure`,
    method: 'PUT',
    body: { jurisdiction: field(form, 'jurisdiction'), noUndisclosedLiabilities: form.get('confirmed') === 'on' },
  }))
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    save.mutate(new FormData(e.currentTarget))
  }
  return (
    <div className="space-y-3 rounded-xl border border-slate-200 p-5">
      <h3 className="font-semibold">Disclosure</h3>
      {current && <p className="text-sm text-slate-700">Registered in {current.jurisdiction}. The seller confirmed there are no undisclosed liabilities.</p>}
      {editable && (
        <form onSubmit={onSubmit} className="space-y-3">
          <p className="text-sm text-slate-600">We recommend legal counsel for share sales above $100,000.</p>
          <label className="block text-sm font-medium text-slate-700">
            Jurisdiction the company is registered in
            <input name="jurisdiction" required minLength={2} maxLength={80} defaultValue={current?.jurisdiction ?? ''} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input name="confirmed" type="checkbox" required className="mt-1" />
            <span>I confirm the company has no liabilities I haven't disclosed.</span>
          </label>
          <FormError error={save.error} />
          <SubmitButton pending={save.isPending}>Save disclosure</SubmitButton>
        </form>
      )}
      {role === 'buyer' && !current && <p className="text-sm text-slate-600">The seller hasn't made the disclosure yet.</p>}
    </div>
  )
}

/** The exact text a signature is recorded against. */
function DocumentToSign({ label, text }: { label: string; text: string }) {
  return (
    // Focusable so a keyboard user can scroll the whole document.
    // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
    <pre tabIndex={0} role="region" aria-label={`${label} text`}
      className="max-h-56 overflow-y-auto whitespace-pre-wrap rounded-lg bg-slate-50 p-3 font-sans text-sm leading-relaxed text-slate-700">{text}</pre>
  )
}

function SellerNoteBlock({ currency, dealId, role, structure }: { currency?: string; dealId: string; role: Role; structure: DealStructure }) {
  const money = (c: number) => formatDealMoney(c, currency)
  const propose = useStructureMutation<FormData>(dealId, (form) => ({
    path: `/api/v1/deals/${dealId}/seller-note`,
    method: 'PUT',
    body: {
      principalCents: cents(form.get('principal')),
      rateBps: Math.round(Number(form.get('rate') ?? 0) * 100),
      termMonths: Number(form.get('term')),
      frequency: field(form, 'frequency'),
    },
  }))
  // Only one party's signing form shows at a time.
  const note = structure.sellerNote
  const signing = useDocumentSigning(note?.documentHash)
  const accept = useStructureMutation<void>(dealId, () => ({
    path: `/api/v1/deals/${dealId}/seller-note/accept`,
    method: 'POST',
    body: signing.body,
  }))
  const countersign = useStructureMutation<void>(dealId, () => ({
    path: `/api/v1/deals/${dealId}/seller-note/countersign`,
    method: 'POST',
    body: signing.body,
  }))

  if (note && note.status === 'accepted') {
    return (
      <div className="space-y-4 rounded-xl border border-slate-200 p-5 text-sm">
        <h3 className="font-semibold">Seller note</h3>
        <p>
          {money(note.upfrontCents)} is paid through escrow at close. {money(note.principalCents)} is paid over {note.termMonths} months
          ({note.frequency}) at {(note.rateBps / 100).toFixed(2)}% a year.
        </p>
        <p className="text-slate-600">
          The success fee is on the full price.{' '}
          {note.deferredFeeCents > 0
            ? `The part on the note, ${money(note.deferredFeeCents)}, is invoiced to the seller once the deal completes.`
            : 'All of it comes out of the part paid at close.'}{' '}
          Product Exit doesn't collect the payments.
        </p>
        {note.buyerSignedAt ? (
          <p className="text-slate-600">Countersigned by {note.buyerSignedName}. Escrow can open.</p>
        ) : role === 'buyer' ? (
          <form onSubmit={(e) => { e.preventDefault(); if (signing.ready) countersign.mutate(undefined, { onError: signing.onError }) }} className="space-y-3">
            <p>Escrow opens once you countersign the note.</p>
            <DocumentToSign label="Seller note" text={note.documentText} />
            <SignatureFields signing={signing} label="Type your full name to countersign" />
            <FormError error={signingError(countersign.error)} />
            <SubmitButton pending={countersign.isPending}>Countersign the note</SubmitButton>
          </form>
        ) : (
          <p className="text-slate-600">Waiting for the buyer to countersign. Escrow opens after that.</p>
        )}
      </div>
    )
  }

  if (note && note.status === 'proposed' && role === 'seller') {
    return (
      <form onSubmit={(e) => { e.preventDefault(); if (signing.ready) accept.mutate(undefined, { onError: signing.onError }) }} className="space-y-3 rounded-xl border border-slate-200 p-5">
        <h3 className="font-semibold">Seller note offered</h3>
        <p className="text-sm">
          The buyer proposes {money(note.principalCents)} over {note.termMonths} months ({note.frequency}) at {(note.rateBps / 100).toFixed(2)}% a year.
          {' '}{money(note.upfrontCents)} is paid through escrow at close.
        </p>
        <DocumentToSign label="Seller note" text={note.documentText} />
        <SignatureFields signing={signing} label="Type your full name to accept" />
        <FormError error={signingError(accept.error)} />
        <SubmitButton pending={accept.isPending}>Accept the note</SubmitButton>
      </form>
    )
  }

  if (role !== 'buyer') return null
  const proposed = note?.status === 'proposed' ? note : null
  return (
    <form onSubmit={(e) => { e.preventDefault(); propose.mutate(new FormData(e.currentTarget)) }} className="space-y-3 rounded-xl border border-slate-200 p-5">
      <h3 className="font-semibold">Offer to pay part over time</h3>
      {proposed && (
        <p role="status" className="rounded-lg bg-brand-50 p-3 text-sm text-brand-900">
          You proposed {money(proposed.principalCents)} over {proposed.termMonths} months ({proposed.frequency}) at {(proposed.rateBps / 100).toFixed(2)}% a year.
          {' '}{money(proposed.upfrontCents)} would be paid through escrow at close. Waiting for the seller to accept. A new offer replaces this one.
        </p>
      )}
      <p className="text-sm text-slate-600">It applies only if the seller accepts it. Only the upfront part goes through escrow. You pay the rest directly.</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="text-sm font-medium text-slate-700">Amount over time ({currency ?? 'USD'})<input name="principal" type="number" min={1} step="0.01" required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
        <label className="text-sm font-medium text-slate-700">Interest a year (%)<input name="rate" type="number" min={0} max={30} step="0.01" required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
        <label className="text-sm font-medium text-slate-700">Term (months)<input name="term" type="number" min={1} max={120} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
        <label className="text-sm font-medium text-slate-700">Payments<select name="frequency" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"><option value="monthly">Monthly</option><option value="quarterly">Quarterly</option></select></label>
      </div>
      <FormError error={propose.error} />
      <SubmitButton pending={propose.isPending}>{proposed ? 'Send a new offer' : 'Send the offer'}</SubmitButton>
    </form>
  )
}

function Schedule({ currency, dealId, role, structure }: { currency?: string; dealId: string; role: Role; structure: DealStructure }) {
  const money = (c: number) => formatDealMoney(c, currency)
  const confirm = useStructureMutation<string>(dealId, (id) => ({ path: `/api/v1/deals/${dealId}/installments/${id}/confirm`, method: 'POST' }))
  return (
    <div className="space-y-3">
      <h3 className="font-semibold">Payment schedule</h3>
      <p className="text-sm text-slate-600">Both of you confirm each payment once it's made. We remind you three days before it's due.</p>
      <table className="w-full text-sm">
        <thead className="text-left text-slate-500">
          <tr><th className="py-2 font-medium">#</th><th className="py-2 font-medium">Due</th><th className="py-2 font-medium">Amount</th><th className="py-2 font-medium">Status</th></tr>
        </thead>
        <tbody>
          {structure.installments.map((i) => {
            const mine = role === 'buyer' ? i.buyerConfirmedAt : i.sellerConfirmedAt
            return (
              <tr key={i.id} className="border-t border-slate-200">
                <td className="py-2">{i.seq}</td>
                <td className="py-2">{longDate(i.dueOn)}</td>
                <td className="py-2">{money(i.amountCents)}<span className="text-slate-500"> ({money(i.interestCents)} interest)</span></td>
                <td className="py-2">
                  {i.paidAt ? 'Paid' : mine ? 'Waiting for the other side' : (
                    <button type="button" onClick={() => confirm.mutate(i.id)} className="font-semibold text-brand-700">Confirm paid</button>
                  )}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
      <FormError error={confirm.error} />
    </div>
  )
}

function EarnoutBlock({ currency, dealId, role, structure, locked }: { currency?: string; dealId: string; role: Role; structure: DealStructure; locked: boolean }) {
  const money = (c: number) => formatDealMoney(c, currency)
  const propose = useStructureMutation<FormData>(dealId, (form) => {
    const kind = field(form, 'kind')
    return {
      path: `/api/v1/deals/${dealId}/earnout`,
      method: 'PUT',
      body: {
        kind,
        percentBps: kind === 'revenue_share' ? Math.round(Number(form.get('percent') ?? 0) * 100) : null,
        targetMrrCents: kind === 'mrr_target' ? cents(form.get('target')) : null,
        amountCents: kind === 'mrr_target' ? cents(form.get('amount')) : null,
        months: Number(form.get('months')),
        intervalMonths: Number(form.get('interval')),
      },
    }
  })
  const e = structure.earnout
  const signing = useDocumentSigning(e?.documentHash)
  const accept = useStructureMutation<void>(dealId, () => ({ path: `/api/v1/deals/${dealId}/earnout/accept`, method: 'POST', body: signing.body }))
  const confirm = useStructureMutation<string>(dealId, (id) => ({ path: `/api/v1/deals/${dealId}/earnout-measurements/${id}/confirm`, method: 'POST' }))

  return (
    <div className="space-y-4 rounded-xl border border-slate-200 p-5">
      <h3 className="font-semibold">Earnout</h3>
      {e ? (
        <p className="text-sm text-slate-700">
          {e.kind === 'revenue_share'
            ? `${((e.percentBps ?? 0) / 100).toFixed(2)}% of revenue`
            : `${money(e.amountCents ?? 0)} if MRR reaches ${money(e.targetMrrCents ?? 0)}`}
          {' '}over {e.months} months, measured every {e.intervalMonths}. {e.status === 'accepted' ? 'Agreed.' : 'Waiting for the seller.'}
        </p>
      ) : (
        <p className="text-sm text-slate-600">An earnout pays part of the price on the business's results after close.</p>
      )}
      {e && e.status === 'proposed' && role === 'seller' && !locked && (
        <form onSubmit={(ev) => { ev.preventDefault(); if (signing.ready && !accept.isPending) accept.mutate(undefined, { onError: signing.onError }) }} className="space-y-3">
          <DocumentToSign label="Earnout" text={e.documentText} />
          <SignatureFields signing={signing} label="Type your full name to accept" />
          <button type="submit" disabled={!signing.ready} aria-disabled={accept.isPending || undefined}
            className="rounded-lg bg-ink px-3 py-1.5 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60 aria-disabled:opacity-60">
            Accept the earnout
          </button>
        </form>
      )}
      {role === 'buyer' && !locked && (!e || e.status === 'proposed') && (
        <form onSubmit={(ev) => { ev.preventDefault(); propose.mutate(new FormData(ev.currentTarget)) }} className="grid gap-3 sm:grid-cols-2">
          <label className="text-sm font-medium text-slate-700">Kind<select name="kind" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"><option value="revenue_share">Share of revenue</option><option value="mrr_target">Paid if MRR reaches a target</option></select></label>
          <label className="text-sm font-medium text-slate-700">Share of revenue (%)<input name="percent" type="number" min={0.01} max={50} step="0.01" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">MRR target ({currency ?? 'USD'})<input name="target" type="number" min={1} step="0.01" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">Payment if reached ({currency ?? 'USD'})<input name="amount" type="number" min={1} step="0.01" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">Months<input name="months" type="number" min={3} max={36} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">Measure every (months)<select name="interval" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"><option value="3">3</option><option value="6">6</option></select></label>
          <div className="sm:col-span-2"><SubmitButton pending={propose.isPending}>Propose the earnout</SubmitButton></div>
          <FormError error={propose.error} />
        </form>
      )}
      {structure.measurements.length > 0 && (
        <table className="w-full text-sm">
          <thead className="text-left text-slate-500"><tr><th className="py-2 font-medium">Date</th><th className="py-2 font-medium">Result</th><th className="py-2 font-medium">Payment</th><th className="py-2 font-medium">Status</th></tr></thead>
          <tbody>
            {structure.measurements.map((m) => {
              const mine = role === 'buyer' ? m.buyerConfirmedAt : m.sellerConfirmedAt
              return (
                <tr key={m.id} className="border-t border-slate-200">
                  <td className="py-2">{longDate(m.measureOn)}</td>
                  <td className="py-2">{m.status === 'measured' ? (m.achieved ? 'Target met' : 'Not met') : 'Due'}{m.mrrCents != null && m.status === 'measured' && <span className="text-slate-500"> · MRR {money(m.mrrCents)}</span>}</td>
                  <td className="py-2">{m.paymentCents != null ? money(m.paymentCents) : '—'}</td>
                  <td className="py-2">
                    {m.paidAt ? 'Paid' : m.status !== 'measured' ? '' : mine ? 'Waiting for the other side' : (
                      <button type="button" onClick={() => confirm.mutate(m.id)} className="font-semibold text-brand-700">Confirm payment</button>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
      <FormError error={signingError(accept.error)} />
      <FormError error={confirm.error} />
    </div>
  )
}

function TransitionBlock({ dealId, role, structure, completed }: { dealId: string; role: Role; structure: DealStructure; completed: boolean }) {
  const plan = structure.transitionPlan
  const save = useStructureMutation<FormData>(dealId, (form) => ({
    path: `/api/v1/deals/${dealId}/transition-plan`,
    method: 'PUT',
    body: {
      hoursPerWeek: Number(form.get('hours')),
      durationWeeks: Number(form.get('weeks')),
      channels: form.getAll('channel').map(String),
      tasks: String(form.get('tasks') ?? '').split('\n'),
    },
  }))
  const log = useStructureMutation<FormData>(dealId, (form) => ({
    path: `/api/v1/deals/${dealId}/support-sessions`,
    method: 'POST',
    body: { hours: Number(form.get('hours')), sessionOn: field(form, 'on'), notes: field(form, 'notes') },
  }))
  const confirm = useStructureMutation<string>(dealId, (id) => ({ path: `/api/v1/deals/${dealId}/support-sessions/${id}/confirm`, method: 'POST' }))
  const channels = ['email', 'call', 'video', 'chat'] as const

  return (
    <div className="space-y-5 rounded-xl border border-slate-200 p-5">
      <h3 className="font-semibold">Support after close</h3>
      {plan ? (
        <p className="text-sm text-slate-700">
          {plan.hoursPerWeek} hours a week for {plan.durationWeeks} weeks ({plan.hoursAgreed} hours). {plan.hoursUsed} hours confirmed by
          the buyer, {plan.hoursLogged} logged in total. Channels: {plan.channels.join(', ') || 'to be agreed'}.
        </p>
      ) : (
        <p className="text-sm text-slate-600">The seller proposes the support plan here.</p>
      )}
      {plan && plan.tasks.length > 0 && <ul className="list-disc pl-5 text-sm text-slate-700">{plan.tasks.map((t) => <li key={t}>{t}</li>)}</ul>}
      {role === 'seller' && (
        <form onSubmit={(e) => { e.preventDefault(); save.mutate(new FormData(e.currentTarget)) }} className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="text-sm font-medium text-slate-700">Hours a week<input name="hours" type="number" min={0.5} max={80} step="0.5" defaultValue={plan?.hoursPerWeek ?? 2} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
            <label className="text-sm font-medium text-slate-700">Weeks<input name="weeks" type="number" min={1} max={104} defaultValue={plan?.durationWeeks ?? 4} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          </div>
          <fieldset className="flex flex-wrap gap-4 text-sm">
            <legend className="mb-1 font-medium text-slate-700">Channels</legend>
            {channels.map((c) => (
              <label key={c} className="flex items-center gap-1.5">
                <input type="checkbox" name="channel" value={c} defaultChecked={plan?.channels.includes(c) ?? c === 'email'} /> {c}
              </label>
            ))}
          </fieldset>
          <label className="block text-sm font-medium text-slate-700">Tasks, one per line<textarea name="tasks" rows={3} defaultValue={plan?.tasks.join('\n') ?? ''} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <FormError error={save.error} />
          <SubmitButton pending={save.isPending}>Save the plan</SubmitButton>
        </form>
      )}
      {structure.supportSessions.length > 0 && (
        <ul className="space-y-2 text-sm">
          {structure.supportSessions.map((s) => (
            <li key={s.id} className="flex flex-wrap items-center gap-3 border-t border-slate-200 pt-2">
              <span>{longDate(s.sessionOn)} · {s.hours} h</span>
              <span className="text-slate-600">{s.notes}</span>
              <span className="ml-auto">
                {s.buyerConfirmedAt ? 'Confirmed' : role === 'buyer' ? (
                  <button type="button" onClick={() => confirm.mutate(s.id)} className="font-semibold text-brand-700">Confirm</button>
                ) : 'Waiting for the buyer'}
              </span>
            </li>
          ))}
        </ul>
      )}
      {role === 'seller' && completed && (
        <form onSubmit={(e) => {
          e.preventDefault()
          // React clears currentTarget after the handler returns, so keep the form.
          const form = e.currentTarget
          log.mutate(new FormData(form), { onSuccess: () => form.reset() })
        }} className="grid gap-3 sm:grid-cols-3">
          <label className="text-sm font-medium text-slate-700">Hours<input name="hours" type="number" min={0.25} max={24} step="0.25" required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">Date<input name="on" type="date" required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <label className="text-sm font-medium text-slate-700">What you covered<input name="notes" maxLength={1000} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" /></label>
          <div className="sm:col-span-3"><SubmitButton pending={log.isPending}>Log the session</SubmitButton></div>
          <FormError error={log.error} />
        </form>
      )}
      <FormError error={confirm.error} />
    </div>
  )
}

