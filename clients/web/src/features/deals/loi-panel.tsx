import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { amountHint, centsToText, longDate, money, moneyTextToCents } from '../../lib/format'
import { useNow } from '../../lib/use-now'
import { useDealAction } from './api'
import { SignatureFields } from './signature-field'
import { isDocumentChanged, signingError, useDocumentSigning, useSigning, type DocumentSigningBody } from './signing'
import type { Deal } from './schemas'
import { RequirementFailure } from '../buyers/requirements'

function escapeHtml(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** The letter as a page of its own. There is no script in it, so the site's CSP allows it. */
function letterPage(title: string, text: string) {
  const safeTitle = escapeHtml(title)
  return `<!DOCTYPE html><html><head><title>${safeTitle}</title><style>body{font:16px/1.5 Georgia,serif;max-width:40rem;margin:2rem auto}pre{font:inherit;white-space:pre-wrap;overflow-wrap:anywhere}</style></head><body><h1>${safeTitle}</h1><pre>${escapeHtml(text)}</pre></body></html>`
}

/**
 * Opens a print dialog for the draft or signed letter. The signed PDF is under Signed documents.
 * It prints from a hidden frame, which popup blockers leave alone. The frame stays until the next
 * print or until the panel goes away, because some browsers return from print() before they finish.
 */
function PrintLOI({ title, text }: { title: string; text: string }) {
  const frame = useRef<HTMLIFrameElement | null>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => () => frame.current?.remove(), [])

  function print() {
    setFailed(false)
    frame.current?.remove()
    const el = document.createElement('iframe')
    frame.current = el
    el.title = 'Letter of intent to print'
    el.tabIndex = -1
    el.setAttribute('aria-hidden', 'true')
    // Not display:none: some browsers won't print a frame that has no layout.
    el.style.cssText = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0'
    el.srcdoc = letterPage(title, text)
    el.onload = () => {
      try {
        el.contentWindow!.print()
      } catch {
        setFailed(true)
      }
    }
    document.body.append(el)
  }

  return (
    <div>
      <button type="button" onClick={print}
        className="rounded-xl border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
        Print
      </button>
      {failed && (
        <p role="alert" className="mt-2 text-sm text-red-700">Your browser couldn’t open the print dialog. Try another browser.</p>
      )}
    </div>
  )
}

const fieldClass = 'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** The letter of intent: a draft both parties can edit and sign, then the frozen text. */
export function LOIPanel({ deal }: { deal: Deal }) {
  const action = useDealAction(deal.id)
  const now = useNow(30_000)
  const loi = deal.loi
  if (!loi) return null
  const staff = deal.viewerRole === 'staff'
  const buyer = deal.viewerRole === 'buyer'
  const draft = deal.status === 'loi'
  const diligence = deal.status === 'due_diligence'
  const mine = buyer ? loi.buyerSignedAt : loi.sellerSignedAt
  const theirs = buyer ? loi.sellerSignedAt : loi.buyerSignedAt
  const other = buyer ? deal.seller.displayName : deal.buyer.displayName
  const expired = deal.exclusivityEndsAt !== null && Date.parse(deal.exclusivityEndsAt) <= now.getTime()
  const walkLabel = !buyer && diligence && expired ? 'Relist' : 'Walk away'

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-3xl font-bold tracking-tight">Letter of intent</h2>
          <p className="mt-2 max-w-prose text-[17px] leading-relaxed text-slate-700">
            This letter is non-binding except for exclusivity, confidentiality, costs, ending the letter, governing law and signatures, which are binding.{' '}
            {deal.upfrontCents !== null && deal.upfrontCents < deal.amountCents
              ? `${money(deal.upfrontCents, deal.currency)} is paid in cash at close; the rest is paid under a seller note.`
              : 'Payment is cash at close.'}
          </p>
        </div>
        <PrintLOI title={`Letter of intent · ${deal.reference}`} text={loi.text} />
      </div>

      <dl className="mt-6 grid gap-3 text-[15px] sm:grid-cols-2">
        <div><dt className="text-slate-500">Price</dt><dd className="font-mono text-lg">{money(loi.amountCents, deal.currency)}</dd></div>
        <div><dt className="text-slate-500">Due diligence</dt><dd>{loi.ddDays} days{deal.ddEndsAt ? ` · ends ${longDate(deal.ddEndsAt)}` : ''}</dd></div>
        <div><dt className="text-slate-500">Exclusivity</dt><dd>{loi.exclusivityDays} days{deal.exclusivityEndsAt ? ` · ends ${longDate(deal.exclusivityEndsAt)}` : ''}</dd></div>
        <div><dt className="text-slate-500">Target close</dt><dd>{loi.targetClose || 'Not set'}</dd></div>
        <div><dt className="text-slate-500">Transition support</dt><dd>{loi.supportDays > 0 ? `${loi.supportDays} days` : 'None'}</dd></div>
        <div><dt className="text-slate-500">Governing law</dt><dd>{loi.governingLaw || 'Not set'}</dd></div>
      </dl>

      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
      <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none mt-6 max-h-96 overflow-y-auto whitespace-pre-wrap rounded-xl bg-slate-50 p-4 text-sm leading-relaxed text-slate-700">{loi.text}</pre>

      {draft && !staff && (
        <>
          <LOIEditor deal={deal} />
          <div className="mt-6 border-t border-slate-200 pt-6">
            {mine ? (
              <p className="text-[15px] text-slate-600">You signed{theirs ? `, and so did ${other}` : `. Waiting on ${other}`}.</p>
            ) : (
              <SignButton
                label="Sign letter of intent"
                documentHash={loi.documentHash}
                pending={action.isPending}
                onSign={(signing, onError) => action.mutate({ type: 'loiSign', signing }, { onError })}
              />
            )}
          </div>
        </>
      )}

      {diligence && !staff && (
        <div className="mt-6 space-y-6 border-t border-slate-200 pt-6">
          {expired && (
            <p className="rounded-xl bg-orange-50 p-4 text-[15px] text-orange-800">
              Exclusivity has ended. The seller may relist without the buyer's consent.
            </p>
          )}
          {buyer && !deal.proceedRequestedAt && (
            <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'loiProceed' })}
              className="rounded-xl bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
              Proceed to purchase agreement
            </button>
          )}
          {buyer && deal.proceedRequestedAt && (
            <p className="text-[15px] text-slate-600">You asked to proceed. Waiting on {deal.seller.displayName} to confirm.</p>
          )}
          {!buyer && deal.proceedRequestedAt && (
            <div>
              <p className="text-[15px] text-slate-700">The buyer wants to move these terms into the purchase agreements.</p>
              <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'loiConfirm' })}
                className="mt-3 rounded-xl bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
                Confirm and open agreements
              </button>
            </div>
          )}
          <ExclusivityForm deal={deal} />
        </div>
      )}

      {(draft || diligence) && !staff && <WalkAway dealId={deal.id} label={walkLabel} />}
      {(draft || diligence) && <div className="mt-3 empty:hidden"><RequirementFailure error={signingError(action.error)} /></div>}
    </section>
  )
}

function LOIEditor({ deal }: { deal: Deal }) {
  const loi = deal.loi!
  const action = useDealAction(deal.id)
  const [price, setPrice] = useState(centsToText(loi.amountCents))
  const [priceError, setPriceError] = useState('')
  const [assets, setAssets] = useState(loi.assets)
  const [ddDays, setDdDays] = useState(String(loi.ddDays))
  const [exclusivityDays, setExclusivityDays] = useState(String(loi.exclusivityDays))
  const [targetClose, setTargetClose] = useState(loi.targetClose)
  const [supportDays, setSupportDays] = useState(String(loi.supportDays))
  const [conditions, setConditions] = useState(loi.conditions)
  const [governingLaw, setGoverningLaw] = useState(loi.governingLaw)
  // The version these fields came from. The server refuses to save over a newer one, so nobody undoes a change they haven't seen.
  const [basedOn, setBasedOn] = useState(loi.documentHash)
  const [conflict, setConflict] = useState('')
  const id = useId()
  // An agreed seller note plus the upfront part is the price, and the note is signed.
  const priceFixed = deal.upfrontCents !== null

  function save(e: FormEvent) {
    e.preventDefault()
    const amountCents = priceFixed ? loi.amountCents : moneyTextToCents(price)
    setPriceError(amountCents === null ? amountHint : '')
    const dd = Number(ddDays)
    const exclusivity = Number(exclusivityDays)
    const support = Number(supportDays)
    if (amountCents === null || !Number.isInteger(dd) || !Number.isInteger(exclusivity) || !Number.isInteger(support)) return
    setConflict('')
    const edit = {
      type: 'loiEdit' as const,
      amountCents,
      assets,
      ddDays: dd,
      exclusivityDays: exclusivity,
      targetClose,
      supportDays: support,
      conditions,
      governingLaw,
      documentHash: basedOn,
    }
    action.mutate(edit, {
      onSuccess: (saved) => { if (saved.loi) setBasedOn(saved.loi.documentHash) },
      onError: (error) => { if (isDocumentChanged(error)) setConflict(error.message) },
    })
  }

  // The other side's letter is on screen now, so saving again is a choice to change it.
  if (conflict !== '' && basedOn !== loi.documentHash) setBasedOn(loi.documentHash)

  return (
    <form onSubmit={save} className="mt-6 grid gap-4 border-t border-slate-200 pt-6 sm:grid-cols-2">
      <h3 className="sm:col-span-2 text-xl font-semibold">Edit the draft</h3>
      <p className="sm:col-span-2 text-sm text-slate-600">A change clears both signatures. Agree a seller note{deal.assetType === 'social_channel' ? '' : ' or an earnout'} under Deal structure. Once a seller note is agreed, the price can’t change.</p>
      <label className="text-sm font-medium">Price ({deal.currency})
        <input className={`${fieldClass} read-only:bg-slate-50`} inputMode="decimal" value={priceFixed ? centsToText(loi.amountCents) : price}
          onChange={(e) => setPrice(e.target.value)} readOnly={priceFixed} aria-describedby={priceFixed ? `${id}-price` : undefined} required />
        {priceFixed && (
          <span id={`${id}-price`} className="mt-1 block text-sm font-normal text-slate-600">
            The seller note you agreed fixes the price. To change it, walk away and start again with a new offer.
          </span>
        )}
      </label>
      <label className="text-sm font-medium">Target close
        <input className={fieldClass} type="date" value={targetClose} onChange={(e) => setTargetClose(e.target.value)} required />
      </label>
      <label className="text-sm font-medium">Due diligence (days)
        <input className={fieldClass} inputMode="numeric" min={7} max={60} value={ddDays} onChange={(e) => setDdDays(e.target.value)} required />
      </label>
      <label className="text-sm font-medium">Exclusivity (days)
        <input className={fieldClass} inputMode="numeric" min={1} max={60} value={exclusivityDays} onChange={(e) => setExclusivityDays(e.target.value)} required />
      </label>
      <label className="text-sm font-medium">Transition support (days)
        <input className={fieldClass} inputMode="numeric" min={0} max={365} value={supportDays} onChange={(e) => setSupportDays(e.target.value)} required />
      </label>
      <label className="text-sm font-medium" htmlFor={`${id}-law`}>Governing law
        <input id={`${id}-law`} className={fieldClass} maxLength={200} value={governingLaw} onChange={(e) => setGoverningLaw(e.target.value)} />
      </label>
      <label className="sm:col-span-2 text-sm font-medium">Assets included
        <textarea className={fieldClass} rows={4} maxLength={8000} value={assets} onChange={(e) => setAssets(e.target.value)} />
      </label>
      <label className="sm:col-span-2 text-sm font-medium">Conditions
        <textarea className={fieldClass} rows={3} maxLength={2000} value={conditions} onChange={(e) => setConditions(e.target.value)} />
      </label>
      <div className="sm:col-span-2 empty:hidden"><RequirementFailure error={conflict === '' ? action.error : null} /></div>
      {conflict !== '' && <p role="alert" className="sm:col-span-2 text-sm text-red-700">{conflict} The letter above is the current one. Saving again replaces their changes with yours.</p>}
      {priceError && <p role="alert" className="text-sm text-red-700 sm:col-span-2">{priceError}</p>}
      <div>
        <button type="submit" disabled={action.isPending} className="rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          Save draft
        </button>
      </div>
    </form>
  )
}

function SignButton({ label, documentHash, pending, onSign }: {
  label: string
  /** Names the version of the text shown above. */
  documentHash: string
  pending: boolean
  onSign: (signing: DocumentSigningBody, onError: (error: Error) => void) => void
}) {
  const signing = useDocumentSigning(documentHash)
  return (
    <div className="space-y-3">
      <SignatureFields signing={signing} />
      <button type="button" disabled={!signing.ready} aria-disabled={pending || undefined}
        onClick={() => { if (!pending) onSign(signing.body, signing.onError) }}
        className="rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft disabled:opacity-60 aria-disabled:opacity-60">
        {label}
      </button>
    </div>
  )
}

function ExclusivityForm({ deal }: { deal: Deal }) {
  const action = useDealAction(deal.id)
  const open = deal.openAmendment
  const mine = open?.proposedBy === deal.viewerRole
  const [endsOn, setEndsOn] = useState('')
  const signing = useSigning()

  return (
    <div>
      <h3 className="text-xl font-semibold">Exclusivity</h3>
      {open && (
        <div className="mt-3 rounded-xl bg-slate-50 p-4">
          <p className="text-[15px] text-slate-700">
            {mine ? 'You proposed' : `${open.proposedBy === 'buyer' ? deal.buyer.displayName : deal.seller.displayName} proposed`} an end of {longDate(open.exclusivityEndsAt)}.
          </p>
          {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
          <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none mt-3 max-h-48 overflow-y-auto whitespace-pre-wrap text-sm leading-relaxed text-slate-700">{open.body}</pre>
          {!mine && (
            <div className="mt-3">
              <SignButton label="Sign amendment" documentHash={open.documentHash} pending={action.isPending}
                onSign={(body, onError) => action.mutate({ type: 'exclusivitySign', signing: body }, { onError })} />
            </div>
          )}
        </div>
      )}
      <form
        className="mt-4 space-y-3"
        onSubmit={(e) => {
          e.preventDefault()
          if (!signing.ready) return
          action.mutate({ type: 'exclusivity', endsOn, signing: signing.body })
        }}
      >
        <label className="block text-sm font-medium">New exclusivity end
          <input className={fieldClass} type="date" required value={endsOn} onChange={(e) => setEndsOn(e.target.value)} />
        </label>
        <SignatureFields signing={signing} />
        {signingError(action.error) && <p role="alert" className="text-sm text-red-700">{signingError(action.error)?.message}</p>}
        <button type="submit" disabled={action.isPending || !signing.ready}
          className="rounded-xl border border-slate-300 px-5 py-3 font-semibold hover:bg-slate-50 disabled:opacity-60">
          {open && mine ? 'Replace proposal' : 'Propose an extension'}
        </button>
      </form>
    </div>
  )
}

function WalkAway({ dealId, label }: { dealId: string; label: string }) {
  const action = useDealAction(dealId)
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState('')
  const id = useId()
  if (!open) {
    return (
      <button type="button" onClick={() => setOpen(true)} className="mt-6 text-[15px] font-semibold text-slate-600 underline hover:text-ink">
        {label}
      </button>
    )
  }
  return (
    <form
      className="mt-6 rounded-xl border border-slate-200 p-4"
      onSubmit={(e) => {
        e.preventDefault()
        action.mutate({ type: 'loiWalkAway', reason })
      }}
    >
      <label htmlFor={id} className="text-sm font-medium">Why are you ending the deal?</label>
      <textarea id={id} required rows={3} maxLength={2000} value={reason} onChange={(e) => setReason(e.target.value)} className={fieldClass} />
      {action.error && <p role="alert" className="mt-2 text-sm text-red-700">{action.error.message}</p>}
      <div className="mt-3 flex gap-2">
        <button type="submit" disabled={action.isPending || !reason.trim()} className="rounded-lg bg-ink px-4 py-2 font-semibold text-white disabled:opacity-60">
          {label}
        </button>
        <button type="button" onClick={() => setOpen(false)} className="px-4 font-semibold text-slate-600">Cancel</button>
      </div>
    </form>
  )
}
