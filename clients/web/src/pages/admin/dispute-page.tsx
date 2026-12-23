import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { useAdminDispute, useDisputeActions, type AdminDisputeDetail } from '../../features/admin/disputes-api'
import { activityText, dealStatusLabel } from '../../features/deals/labels'
import { PdfDownload } from '../../features/signed-documents/list'
import { activityTime, longDate, money } from '../../lib/format'

const textareaClass =
  'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-xl font-bold">{title}</h3>
      <div className="mt-3">{children}</div>
    </section>
  )
}

/** One dispute with the deal room beside it, read-only, plus notes and the resolution. */
export function AdminDisputePage() {
  const { disputeId = '' } = useParams()
  const query = useAdminDispute(disputeId)
  return (
    <div>
      <p><Link to="/admin/disputes" className="text-sm font-semibold text-brand-700 hover:text-brand-900">← Disputes</Link></p>
      {query.isPending ? (
        <p className="mt-4 text-slate-500 animate-loading">Loading dispute…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-4 text-red-700">{query.error.message}</p>
      ) : (
        <Detail d={query.data} />
      )}
    </div>
  )
}

function Detail({ d }: { d: AdminDisputeDetail }) {
  const deal = d.deal
  return (
    <div className="mt-3 space-y-6">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">
          {d.listingName}
          <span className={`ml-3 rounded-full px-3 py-1 align-middle text-sm font-semibold ${d.status === 'open' ? 'bg-red-50 text-red-700' : 'bg-slate-100 text-slate-600'}`}>
            {d.status === 'open' ? 'Open' : 'Resolved'}
          </span>
        </h2>
        <p className="text-slate-600">
          Deal #{d.dealReference} · {dealStatusLabel(deal.status)} · <span className="font-mono">{money(d.amountCents, d.currency)}</span> · opened by {d.openedByName} {activityTime(d.createdAt)}
        </p>
      </header>

      <div role="note" className="rounded-xl bg-slate-100 px-4 py-3 text-[15px] text-slate-700">
        Read-only view of the deal room. Every view is logged. Disputes can't move escrow money: Escrow.com holds the funds and its own process decides them.
      </div>

      <Section title="The issue">
        <p className="whitespace-pre-wrap">{d.reason}</p>
        {d.status === 'resolved' && (
          <p className="mt-3 rounded-lg bg-slate-50 p-3 text-[15px]">
            Resolved {d.resolvedAt ? longDate(d.resolvedAt) : ''} ({d.outcome?.replaceAll('_', ' ')}): {d.resolutionNote}
          </p>
        )}
      </Section>

      <div className="grid gap-6 lg:grid-cols-2">
        <Section title="Buyer">
          <PartyBlock name={d.buyerCheck.displayName} id={d.buyerCheck.id} kyc={d.buyerCheck.kycStatus} bg={d.buyerCheck.backgroundCheckStatus} />
        </Section>
        <Section title="Seller">
          <PartyBlock name={d.sellerCheck.displayName} id={d.sellerCheck.id} kyc={d.sellerCheck.kycStatus} bg={d.sellerCheck.backgroundCheckStatus} />
        </Section>
      </div>

      <Section title="Escrow">
        {deal.escrow ? (
          <p>
            Escrow.com transaction {deal.escrow.transactionId} · {deal.escrow.status} · buyer {deal.escrow.buyerAgreed ? 'agreed' : 'not agreed'}, seller {deal.escrow.sellerAgreed ? 'agreed' : 'not agreed'}
            {deal.escrow.url && <> · <a href={deal.escrow.url} target="_blank" rel="noopener noreferrer" className="font-semibold text-brand-700">Open on Escrow.com</a></>}
          </p>
        ) : (
          <p className="text-slate-600">No escrow transaction yet.</p>
        )}
      </Section>

      <Section title="Agreements">
        <ul className="space-y-1 text-[15px]">
          {deal.agreements.map((a) => (
            <li key={a.kind}>
              {a.kind.replaceAll('_', ' ')}: buyer {a.buyerSignedAt ? `signed ${activityTime(a.buyerSignedAt)}` : 'unsigned'}, seller {a.sellerSignedAt ? `signed ${activityTime(a.sellerSignedAt)}` : 'unsigned'}
            </li>
          ))}
        </ul>
      </Section>

      <Section title="Handover items">
        <ul className="space-y-1 text-[15px]">
          {deal.items.map((i) => (
            <li key={i.id}>
              {i.title}: {i.sentAt ? `sent ${activityTime(i.sentAt)}` : 'not sent'}
              {i.confirmedAt ? `, confirmed ${activityTime(i.confirmedAt)}` : i.sentAt ? ', not confirmed' : ''}
            </li>
          ))}
        </ul>
      </Section>

      <Section title="Deal activity">
        {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
        <ol tabIndex={0} className="max-h-[28rem] space-y-3 overflow-y-auto rounded-md focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none" aria-label="Deal activity, newest first">
          {deal.activity.map((a) => (
            <li key={a.id}>
              <p className="text-sm text-slate-500"><span className="font-semibold text-ink">{a.type === 'message' ? a.actorName : 'System'}</span> · {activityTime(a.createdAt)}</p>
              <p className="whitespace-pre-line">{activityText(a, deal.currency, deal.supportDays)}</p>
            </li>
          ))}
        </ol>
      </Section>

      {d.documents.length > 0 && <SignedCopies d={d} />}

      <Notes d={d} />
      {d.canResolve && <Resolve d={d} />}
    </div>
  )
}

function PartyBlock({ name, id, kyc, bg }: { name: string; id: string; kyc: string; bg: string }) {
  return (
    <dl className="text-[15px]">
      <dt className="font-semibold"><Link to={`/admin/users/${id}`} className="text-brand-700">{name}</Link></dt>
      <dd className="text-slate-600">Identity: {kyc} · Background check: {bg}</dd>
    </dl>
  )
}

/** Both parties' executed copies. Each download is written to the audit log. */
function SignedCopies({ d }: { d: AdminDisputeDetail }) {
  return (
    <Section title="Signed documents">
      <ul className="divide-y divide-slate-200">
        {d.documents.map((doc) => (
          <li key={`${doc.id}-${doc.role}`} className="flex flex-wrap items-center justify-between gap-3 py-2">
            <span>{doc.title} · {doc.role}’s copy · signed {longDate(doc.signedAt)}</span>
            {doc.status === 'ready' ? (
              <PdfDownload
                path={`/api/v1/admin/disputes/${d.id}/documents/${doc.id}?party=${doc.role}`}
                filename={doc.filename}
                label="Download PDF"
                name={`Download PDF: the ${doc.role}’s copy of ${doc.title}`}
              />
            ) : (
              <span className="text-sm text-slate-500">Preparing the PDF…</span>
            )}
          </li>
        ))}
      </ul>
    </Section>
  )
}

function Notes({ d }: { d: AdminDisputeDetail }) {
  const { addNote } = useDisputeActions(d.id)
  const [body, setBody] = useState('')
  const [visibility, setVisibility] = useState<'internal' | 'parties'>('internal')

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    addNote.mutate({ body: body.trim(), visibility }, { onSuccess: () => setBody('') })
  }

  return (
    <Section title="Notes">
      {d.notes.length === 0 ? <p className="text-slate-600">No notes yet.</p> : (
        <ul className="space-y-3">
          {d.notes.map((n) => (
            <li key={n.id} className="rounded-lg bg-slate-50 p-3 text-[15px]">
              <p className="text-sm text-slate-500">
                {n.authorName} · {activityTime(n.createdAt)} ·{' '}
                <span className={n.visibility === 'internal' ? 'font-semibold' : 'font-semibold text-brand-700'}>
                  {n.visibility === 'internal' ? 'Internal' : 'Visible to both parties'}
                </span>
              </p>
              <p className="whitespace-pre-wrap">{n.body}</p>
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={submit} className="mt-4 space-y-3">
        <label className="block text-sm font-medium text-slate-700">
          Add a note
          <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={3} maxLength={4000} required className={textareaClass} />
        </label>
        <fieldset className="flex flex-wrap gap-4 text-[15px]">
          <legend className="sr-only">Who can see it</legend>
          <label className="flex items-center gap-2">
            <input type="radio" name="visibility" checked={visibility === 'internal'} onChange={() => setVisibility('internal')} /> Internal only
          </label>
          <label className="flex items-center gap-2">
            <input type="radio" name="visibility" checked={visibility === 'parties'} onChange={() => setVisibility('parties')} /> Send to both parties
          </label>
        </fieldset>
        {visibility === 'parties' && <p className="text-sm text-slate-500">It appears in the deal room as “Product Exit support” and is emailed to the buyer and the seller.</p>}
        <FormError error={addNote.error} />
        <button type="submit" disabled={addNote.isPending || body.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {addNote.isPending ? 'Saving…' : 'Add note'}
        </button>
      </form>
    </Section>
  )
}

function Resolve({ d }: { d: AdminDisputeDetail }) {
  const [open, setOpen] = useState(false)
  return (
    <Section title="Resolve">
      <p className="text-slate-600">Record how this ends. Both parties are emailed the outcome and your note.</p>
      <button type="button" onClick={() => setOpen(true)} className="press mt-3 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">
        Resolve dispute…
      </button>
      {open && <ResolveDialog d={d} onClose={() => setOpen(false)} />}
    </Section>
  )
}

function ResolveDialog({ d, onClose }: { d: AdminDisputeDetail; onClose: () => void }) {
  const { resolve } = useDisputeActions(d.id)
  const [outcome, setOutcome] = useState<'resume' | 'cancel' | 'refer_to_escrow'>(d.funded ? 'refer_to_escrow' : 'resume')
  const [note, setNote] = useState('')
  // The deal finished with the dispute still open: closing it changes nothing else, so there is no outcome to pick.
  const ended = ['completed', 'refunded', 'cancelled'].includes(d.dealStatus)
  return (
    <Dialog title="Resolve dispute" onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          resolve.mutate({ outcome, note: note.trim() }, { onSuccess: onClose })
        }}
        className="space-y-4"
      >
        {ended ? (
          <p className="text-[15px] text-slate-700">This deal has already ended ({d.dealStatus}). This closes the dispute and leaves the deal and its listing as they are.</p>
        ) : (
        <fieldset className="space-y-2 text-[15px]">
          <legend className="text-sm font-medium text-slate-700">Outcome</legend>
          <label className="flex items-start gap-2">
            <input type="radio" name="outcome" className="mt-1" checked={outcome === 'resume'} onChange={() => setOutcome('resume')} />
            <span><strong>Resume the deal</strong> where it was ({d.statusBeforeDispute ?? 'unknown'}).</span>
          </label>
          <label className="flex items-start gap-2">
            <input type="radio" name="outcome" className="mt-1" disabled={d.funded} checked={outcome === 'cancel'} onChange={() => setOutcome('cancel')} />
            <span><strong>Cancel the deal</strong> and put the listing back on the market (unless the seller is suspended). {d.funded ? 'Not available: money is, or may be, held by Escrow.com.' : 'Only before funding.'}</span>
          </label>
          <label className="flex items-start gap-2">
            <input type="radio" name="outcome" className="mt-1" disabled={!d.funded} checked={outcome === 'refer_to_escrow'} onChange={() => setOutcome('refer_to_escrow')} />
            <span><strong>Refer to Escrow.com.</strong> The deal stays paused until Escrow.com releases or refunds the payment. {d.funded ? '' : 'Nothing is held yet.'}</span>
          </label>
        </fieldset>
        )}
        <label className="block text-sm font-medium text-slate-700">
          Note (sent to both parties)
          <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={4} maxLength={4000} required className={textareaClass} />
        </label>
        <FormError error={resolve.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={resolve.isPending || note.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
            {resolve.isPending ? 'Resolving…' : 'Resolve'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
