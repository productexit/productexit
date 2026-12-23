import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { CheckIcon, FileIcon } from '../components/icons'
import { ApiError, isGone } from '../lib/api'
import { activityTime, longDate, money, percentFromBps, shortDate } from '../lib/format'
import { useDeal, useDealAction } from '../features/deals/api'
import { activityText, agreementLabel, dealStatusLabel } from '../features/deals/labels'
import { FeeSummary } from '../features/deals/fee-summary'
import { usePublicSettings } from '../features/platform/api'
import { LOIPanel } from '../features/deals/loi-panel'
import { EscrowHandoff } from '../features/deals/escrow-handoff'
import { SoldPanel } from '../features/sold/sale-panel'
import { DealDataRoom } from '../features/dataroom/room'
import { DDReviewPanel } from '../features/addons/dd-review-panel'
import { DealStructurePanel } from '../features/deal-structure/panel'
import { DealSignedDocuments } from '../features/signed-documents/list'
import { ReviewPanel } from '../features/reviews/review-panel'
import { SignatureFields } from '../features/deals/signature-field'
import { signingError, useDocumentSigning, type DocumentSigningBody } from '../features/deals/signing'
import { RequirementFailure } from '../features/buyers/requirements'
import { RepoTransferCheck } from '../features/github/repo-transfer'
import { AgreementFieldsPanel, BlanksNote } from '../features/deals/agreement-fields'
import type { AgreementBlank, AgreementKind, Deal, DealStatus, HandoverItem } from '../features/deals/schemas'

function Card({ children, className = '', dark = false }: { children: ReactNode; className?: string; dark?: boolean }) {
  return (
    <section className={`rounded-2xl p-7 ${dark ? 'bg-ink text-white' : 'border border-slate-200 bg-white'} ${className}`}>
      {children}
    </section>
  )
}

type Step = { label: string; detail: string; done: boolean }

function afterLetter(status: DealStatus): boolean {
  switch (status) {
    case 'awaiting_signatures':
    case 'awaiting_funding':
    case 'handover_in_progress':
    case 'inspection':
    case 'completed':
    case 'refunded':
      return true
    case 'loi':
    case 'due_diligence':
    case 'disputed':
    case 'cancelled':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function steps(d: Deal): Step[] {
  const handoverDone = d.inspectionStartedAt !== null || d.completedAt !== null
  const loiSigned = Boolean(d.loi?.buyerSignedAt && d.loi.sellerSignedAt)
  // A dispute or a cancellation doesn't undo due diligence that had ended.
  const afterLOI = afterLetter(d.status) || d.agreementsSignedAt !== null
  const head: Step[] = [
    { label: 'Offer accepted', detail: shortDate(d.createdAt), done: true },
  ]
  if (d.usesLoi) {
    head.push(
      {
        label: 'Letter of intent',
        detail: loiSigned && d.loi ? 'Signed' : 'Draft',
        done: Boolean(loiSigned),
      },
      {
        label: 'Due diligence',
        detail: d.ddEndsAt ? `Ends ${shortDate(d.ddEndsAt)}` : `${d.loi?.ddDays ?? ''} days`,
        done: afterLOI,
      },
    )
  }
  return [
    ...head,
    {
      label: 'Agreement signed',
      detail: d.agreementsSignedAt ? shortDate(d.agreementsSignedAt) : 'Awaiting signatures',
      done: d.agreementsSignedAt !== null,
    },
    { label: 'Funds in escrow', detail: d.fundedAt ? shortDate(d.fundedAt) : 'Awaiting funding', done: d.fundedAt !== null },
    {
      label: 'Asset handover',
      detail: handoverDone ? 'Complete' : d.fundedAt ? 'In progress' : 'After funding',
      done: handoverDone,
    },
    {
      label: 'Inspection',
      detail: d.inspectionEndsAt ? `Ends ${shortDate(d.inspectionEndsAt)}` : `${d.inspectionDays} days`,
      done: d.completedAt !== null,
    },
    { label: 'Funds released', detail: d.completedAt ? shortDate(d.completedAt) : 'After inspection', done: d.completedAt !== null },
  ]
}

function Timeline({ deal }: { deal: Deal }) {
  const all = steps(deal)
  const current = all.findIndex((s) => !s.done)
  return (
    <Card className="!p-0">
      <ol className={`grid gap-px ${all.length > 6 ? 'sm:grid-cols-4 lg:grid-cols-4 xl:grid-cols-8' : 'sm:grid-cols-3 lg:grid-cols-6'}`} aria-label="Deal progress">
        {all.map((s, i) => {
          const state = s.done ? 'done' : i === current ? 'current' : 'upcoming'
          return (
            <li key={s.label} className="px-7 pt-6 pb-6" aria-current={state === 'current' ? 'step' : undefined}>
              <div
                className={`h-1 rounded-full ${state === 'done' ? 'bg-brand-600' : state === 'current' ? (deal.status === 'disputed' ? 'bg-red-600' : 'bg-orange-600') : 'bg-slate-200'}`}
              />
              <p className="mt-4 font-semibold">{s.label}</p>
              <p className="mt-1 text-[15px] text-slate-600">
                {s.detail}
                <span className="sr-only"> ({state})</span>
              </p>
            </li>
          )
        })}
      </ol>
    </Card>
  )
}

function ItemRow({ deal, item }: { deal: Deal; item: HandoverItem }) {
  const action = useDealAction(deal.id)
  const buyer = deal.viewerRole === 'buyer'
  const paused = deal.status === 'disputed'
  const canHandover = deal.status === 'handover_in_progress'
  const canUndo = !paused && (deal.status === 'handover_in_progress' || deal.status === 'inspection')
  const primary = 'rounded-xl px-5 py-3 font-semibold text-white bg-brand-600 hover:bg-brand-700 disabled:bg-slate-200 disabled:text-slate-500'

  let controls: ReactNode
  if (item.confirmedAt) {
    controls = (
      <>
        <span className="flex items-center gap-1.5 font-semibold text-brand-700">
          <CheckIcon className="size-4" /> {buyer ? 'Received' : 'Buyer confirmed'}
        </span>
        {buyer && canUndo && (
          <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'unconfirm', itemId: item.id })}
            className="px-4 text-slate-600 underline hover:text-ink">
            Undo
          </button>
        )}
      </>
    )
  } else if (item.sentAt) {
    controls = (
      <>
        <span className="rounded-full bg-orange-50 px-3 py-1 text-[15px] font-semibold text-orange-700">{buyer ? 'Seller sent' : 'Sent'}</span>
        {buyer ? (
          <>
            {item.kind === 'github_repo' && <RepoTransferCheck dealId={deal.id} itemId={item.id} disabled={!canHandover} />}
            <button type="button" className={primary} disabled={!canHandover || action.isPending}
              onClick={() => action.mutate({ type: 'confirm', itemId: item.id })}>
              Confirm received
            </button>
          </>
        ) : (
          canHandover && (
            <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'unsend', itemId: item.id })}
              className="px-4 text-slate-600 underline hover:text-ink">
              Retract
            </button>
          )
        )}
      </>
    )
  } else {
    controls = (
      <>
        <span className="rounded-full bg-slate-100 px-3 py-1 text-[15px] font-semibold text-slate-700">
          {buyer ? 'Waiting on seller' : 'Not sent'}
        </span>
        {buyer ? (
          item.kind === 'github_repo' ? (
            <RepoTransferCheck dealId={deal.id} itemId={item.id} disabled={!canHandover} />
          ) : (
            <button type="button" className={primary} disabled>Confirm received</button>
          )
        ) : (
          <button type="button" className={primary} disabled={!canHandover || action.isPending}
            onClick={() => action.mutate({ type: 'send', itemId: item.id })}>
            Mark as sent
          </button>
        )}
      </>
    )
  }

  return (
    <li className="py-5">
      <div className="flex flex-wrap items-center gap-4">
        <span className="flex size-12 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-sm font-semibold" aria-hidden="true">
          {item.code}
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-[17px] font-semibold">{item.title}</p>
          <p className="text-[15px] text-slate-600">{item.detail}</p>
          {item.sellerNote && <p className="mt-1 text-sm text-slate-500">Seller note: {item.sellerNote}</p>}
        </div>
        <div className="flex items-center gap-3">{controls}</div>
      </div>
      {action.error && <p role="alert" className="mt-2 text-sm text-red-700">{action.error.message}</p>}
    </li>
  )
}

function Checklist({ deal }: { deal: Deal }) {
  const confirmed = deal.items.filter((i) => i.confirmedAt).length
  const total = deal.items.length
  return (
    <Card>
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="text-3xl font-bold tracking-tight">Handover checklist</h2>
        <p className="font-mono text-lg">{confirmed} of {total} confirmed</p>
      </div>
      <div className="mt-6 h-2.5 rounded-full bg-slate-100" role="progressbar" aria-label="Assets confirmed"
        aria-valuemin={0} aria-valuemax={total} aria-valuenow={confirmed}>
        <div className="h-full rounded-full bg-brand-600" style={{ width: `${total ? (confirmed / total) * 100 : 0}%` }} />
      </div>
      <ul className="mt-6 divide-y divide-slate-200 border-t border-slate-200">
        {deal.items.map((item) => <ItemRow key={item.id} deal={deal} item={item} />)}
      </ul>
      <p className="mt-6 rounded-xl bg-slate-50 p-5 text-[17px] leading-relaxed text-slate-700">
        {deal.status === 'inspection' && deal.inspectionEndsAt
          ? `Every asset is confirmed. Inspection ends ${longDate(deal.inspectionEndsAt)}. If something is wrong, raise an issue here before then and don't accept on Escrow.com.`
          : `Your ${deal.inspectionDays}-day inspection window starts when the last asset is confirmed. If something is wrong, raise an issue here and don't accept on Escrow.com.`}
      </p>
    </Card>
  )
}

function EscrowCard({ deal }: { deal: Deal }) {
  const c = deal.currency
  const rows: [string, string][] = [
    [deal.source === 'auction' ? 'Winning bid' : 'Agreed price', money(deal.amountCents, c)],
    [deal.source === 'auction' ? 'Starting bid' : 'Asking price', money(deal.askingPriceCents, c)],
    ['Platform fee (seller pays)', deal.feeBps === 0 ? 'Waived' : `${percentFromBps(deal.feeBps)} · ${money(deal.feeCents, c)}`],
    ['Inspection window', `${deal.inspectionDays} days`],
    ['Seller support', deal.supportDays > 0 ? `${deal.supportDays} days` : 'None'],
    ['Non-compete', deal.nonCompeteMonths > 0 ? `${deal.nonCompeteMonths} months` : 'None'],
  ]
  return (
    <Card dark>
      <h2 className="text-2xl font-bold tracking-tight">Escrow</h2>
      <p className="mt-6 text-[15px] text-slate-300">{deal.fundedAt ? 'Held for this deal' : 'Not funded yet'}</p>
      <p className="font-display mt-1 text-6xl">{money(deal.fundedAt ? deal.escrowHeldCents : (deal.upfrontCents ?? deal.amountCents), c)}</p>
      <EscrowFunding deal={deal} />
      <dl className="mt-6 space-y-3">
        {rows.map(([k, v]) => (
          <div key={k} className="flex justify-between gap-4 text-[17px]">
            <dt className="text-slate-300">{k}</dt>
            <dd className="font-mono">{v}</dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}

const escrowNote = 'mt-3 rounded-lg bg-white/10 p-3 text-sm leading-relaxed text-slate-200'

/** Escrow.com funding: open the transaction, then follow it on Escrow.com. */
function EscrowFunding({ deal }: { deal: Deal }) {
  const action = useDealAction(deal.id)
  const settings = usePublicSettings()
  const { mutate } = action
  const escrow = deal.escrow
  const live = escrow !== null && (escrow.status === 'pending' || escrow.status === 'funded')
  const buyer = deal.viewerRole === 'buyer'

  // Coming back from Escrow.com: pick up its state without waiting for the webhook.
  const refreshed = useRef<string | null>(null)
  useEffect(() => {
    if (live && refreshed.current !== deal.id) {
      refreshed.current = deal.id
      mutate({ type: 'escrowRefresh' })
    }
  }, [live, deal.id, mutate])

  const error = action.error && <p role="alert" className="mt-2 text-sm text-red-300">{action.error.message}</p>
  const openLink = escrow && (
    <a href={escrow.url} target="_blank" rel="noopener noreferrer"
      className="mt-3 inline-block rounded-xl bg-white px-4 py-2.5 font-semibold text-ink hover:bg-slate-100">
      Open on Escrow.com ↗
    </a>
  )

  if (deal.status === 'awaiting_funding' && (!escrow || escrow.status === 'cancelled')) {
    const restart = escrow?.status === 'cancelled' ? 'The last Escrow.com transaction was cancelled before it was paid. ' : ''
    if (!deal.escrowAvailable) {
      return <p className={escrowNote}>{restart}{buyer ? 'You fund escrow next.' : 'The buyer funds escrow next.'} Online escrow funding isn't available yet.</p>
    }
    if (!buyer) {
      return <p className={escrowNote}>{restart}The buyer funds escrow next, through Escrow.com. You'll get an email from Escrow.com to agree to the terms.</p>
    }
    return (
      <div className={escrowNote}>
        <p>
          {restart}Pay through Escrow.com, a licensed escrow service. It holds the money until you accept the handover.
          Opening the transaction shares your email and the seller's with Escrow.com.
        </p>
        <div className="mt-3"><FeeSummary tone="dark" priceCents={deal.amountCents} currency={deal.currency} feeBps={deal.feeBps} escrowFeePayer={settings.data?.escrowFeePayer} /></div>
        <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'escrow' })}
          className="mt-3 rounded-xl bg-white px-4 py-2.5 font-semibold text-ink hover:bg-slate-100 disabled:opacity-60">
          {action.isPending ? 'Opening…' : 'Fund escrow with Escrow.com'}
        </button>
        {error}
      </div>
    )
  }
  if (!escrow) return null

  switch (escrow.status) {
    case 'pending': {
      const agreed = (who: string, done: boolean) => (
        <li className="flex items-center gap-2">
          <span aria-hidden="true">{done ? '✓' : '○'}</span>
          {who} {done ? 'agreed to the terms' : 'needs to agree to the terms'}
        </li>
      )
      return (
        <div className={escrowNote}>
          <p>
            {buyer
              ? 'Agree to the terms on Escrow.com, then pay there. The handover starts once Escrow.com has the money.'
              : "Agree to the terms on Escrow.com and choose how you'll be paid. The handover starts once the buyer's payment is secured."}
          </p>
          <ul className="mt-2 space-y-1">
            {agreed('Buyer', escrow.buyerAgreed)}
            {agreed('Seller', escrow.sellerAgreed)}
          </ul>
          <div className="flex flex-wrap items-center gap-3">
            {openLink}
            <button type="button" disabled={action.isPending} onClick={() => action.mutate({ type: 'escrowRefresh' })}
              className="mt-3 rounded-xl border border-white/30 px-4 py-2.5 font-semibold hover:bg-white/10 disabled:opacity-60">
              {action.isPending ? 'Checking…' : 'Check status'}
            </button>
          </div>
          <p className="mt-2 text-xs text-slate-400">Escrow.com reference {escrow.reference} · transaction {escrow.transactionId}</p>
          {error}
        </div>
      )
    }
    case 'funded':
      return (
        <div className={escrowNote}>
          <p>
            {buyer
              ? "Escrow.com holds your payment. When every asset is confirmed, mark the transaction received and accept it on Escrow.com to release the money. If you don't, it releases when Escrow.com's inspection period ends."
              : 'Escrow.com holds the payment. Mark the transaction shipped on Escrow.com when the assets are sent. Escrow.com pays you, less the platform fee, once the buyer accepts.'}
          </p>
          {openLink}
          {error}
        </div>
      )
    case 'released':
      return <p className={escrowNote}>Escrow.com released the funds to the seller.</p>
    case 'refunded':
      return <p className={escrowNote}>Escrow.com refunded the buyer.</p>
    case 'cancelled':
      return null
    default: {
      const exhaustive: never = escrow.status
      return exhaustive
    }
  }
}

function AgreementsCard({ deal }: { deal: Deal }) {
  const action = useDealAction(deal.id)
  return (
    <Card>
      <h2 className="text-2xl font-bold tracking-tight">Agreements</h2>
      <AgreementFieldsPanel deal={deal} />
      <ul className="mt-4 divide-y divide-slate-200 border-t border-slate-200">
        {deal.agreements.filter((a) => a.kind !== 'loi').map((a) => (
          <AgreementRow key={a.kind} deal={deal} kind={a.kind} body={a.body} documentHash={a.documentHash} blanks={a.blanks} buyerSignedAt={a.buyerSignedAt}
            sellerSignedAt={a.sellerSignedAt} buyerSignedName={a.buyerSignedName} sellerSignedName={a.sellerSignedName}
            pending={action.isPending}
            onSign={(signing, onError) => action.mutate({ type: 'sign', kind: a.kind, signing }, { onError })} />
        ))}
      </ul>
      <div className="mt-2 empty:hidden"><RequirementFailure error={signingError(action.error)} /></div>
    </Card>
  )
}

function AgreementRow({
  deal, kind, body, documentHash, blanks, buyerSignedAt, sellerSignedAt, buyerSignedName, sellerSignedName, pending, onSign,
}: {
  deal: Deal
  kind: AgreementKind
  body: string
  documentHash: string
  blanks: AgreementBlank[]
  buyerSignedAt: string | null
  sellerSignedAt: string | null
  buyerSignedName: string
  sellerSignedName: string
  pending: boolean
  onSign: (signing: DocumentSigningBody, onError: (error: Error) => void) => void
}) {
  const signing = useDocumentSigning(documentHash)
  const buyer = deal.viewerRole === 'buyer'
  const other = buyer ? deal.seller.displayName : deal.buyer.displayName
  const mine = buyer ? buyerSignedAt : sellerSignedAt
  const theirs = buyer ? sellerSignedAt : buyerSignedAt
  const myName = buyer ? buyerSignedName : sellerSignedName
  const theirName = buyer ? sellerSignedName : buyerSignedName
  const both = mine && theirs
  const you = myName ? `Signed by you as ${myName}` : 'Signed by you'
  const them = theirName ? `${other} signed as ${theirName}` : `${other} signed`
  const status = both
    ? `${you} · ${them} · ${shortDate(mine > theirs ? mine : theirs)}`
    : mine
      ? `${you} · waiting on ${other}`
      : theirs
        ? `${them} · waiting on you`
        : 'Awaiting signatures'
  const label = agreementLabel(kind, deal.supportDays)
  // The server refuses to sign an agreement with no text, so don't offer it.
  const hasText = body.trim() !== ''
  // In production a blank left in the text refuses the signature, so say why instead.
  const blocked = deal.blanksBlockSigning && blanks.length > 0
  const canSign = hasText && !mine && deal.viewerRole !== 'staff' && deal.status === 'awaiting_signatures'
  const draft = deal.status === 'loi' || deal.status === 'due_diligence'
  // Signing removes the form that had focus. Move focus to this row's status
  // ("Signed by you…") so keyboard and screen reader users hear the result.
  const statusRef = useRef<HTMLParagraphElement>(null)
  const signedHere = useRef(false)
  useEffect(() => {
    if (mine && signedHere.current) {
      signedHere.current = false
      statusRef.current?.focus()
    }
  }, [mine])
  return (
    <li className="py-4">
      <div className="flex items-center gap-3">
        <FileIcon className="size-6 shrink-0 text-slate-500" />
        <div className="min-w-0 flex-1">
          <p className="font-medium">{label}</p>
          <p ref={statusRef} tabIndex={-1} className="text-sm text-slate-500 focus:outline-none">{status}</p>
        </div>
      </div>
      <div className="mt-3 space-y-3 pl-9">
        {hasText ? (
          // Focusable so a keyboard user can scroll the whole document.
          // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
          <pre tabIndex={0} role="region" aria-label={`${label} text`}
            className="max-h-56 overflow-y-auto whitespace-pre-wrap rounded-lg bg-slate-50 p-3 font-sans text-sm leading-relaxed text-slate-700">{body}</pre>
        ) : (
          <p className="rounded-lg bg-orange-50 p-3 text-sm text-orange-800">
            {mine || theirs
              ? 'No document text was attached when this was signed. Contact Product Exit before relying on it.'
              : "This agreement has no text yet, so it can't be signed."}
          </p>
        )}
        {draft && hasText && !mine && !theirs && (
          <p className="text-sm text-slate-500">Draft. It is rewritten with the letter of intent's final terms when you proceed.</p>
        )}
        {canSign && blocked && <BlanksNote blanks={blanks} blocking />}
        {canSign && !blocked && (
          <form aria-label={`Sign ${label}`} className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (pending || !signing.ready) return
              signedHere.current = true
              onSign(signing.body, signing.onError)
            }}>
            <BlanksNote blanks={blanks} blocking={false} />
            <SignatureFields signing={signing} />
            {/* aria-disabled while pending: disabling the focused button would drop focus to the page. */}
            <button type="submit" disabled={!signing.ready} aria-disabled={pending || undefined}
              className="rounded-lg bg-ink px-3 py-1.5 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60 aria-disabled:opacity-60">
              Sign agreement
            </button>
          </form>
        )}
      </div>
    </li>
  )
}

function ActivityCard({ deal, inputRef }: { deal: Deal; inputRef: React.RefObject<HTMLInputElement | null> }) {
  const action = useDealAction(deal.id)
  const [body, setBody] = useState('')
  const id = useId()
  const other = deal.viewerRole === 'buyer' ? deal.seller.displayName : deal.buyer.displayName
  const firstName = other.split(' ')[0]

  function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!body.trim()) return
    action.mutate({ type: 'message', body }, { onSuccess: () => setBody('') })
  }

  return (
    <Card>
      <h2 className="text-2xl font-bold tracking-tight">Activity</h2>
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
      <ol tabIndex={0} className="mt-4 max-h-[28rem] space-y-5 overflow-y-auto rounded-md focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none" aria-label="Deal activity, newest first">
        {deal.activity.map((a) => (
          <li key={a.id}>
            <p className="text-sm text-slate-500">
              <span className="font-semibold text-ink">{a.type === 'message' ? a.actorName : 'Product Exit'}</span> · {activityTime(a.createdAt)}
            </p>
            <p className="mt-1 text-[17px] leading-relaxed whitespace-pre-line">{activityText(a, deal.currency, deal.supportDays)}</p>
          </li>
        ))}
        {deal.activity.length === 0 && <li className="text-slate-500">Nothing yet.</li>}
      </ol>
      <form onSubmit={send} className="mt-6">
        <label htmlFor={id} className="text-[15px] text-slate-600">Message {firstName}</label>
        <div className="mt-2 flex gap-2">
          <input ref={inputRef} id={id} value={body} maxLength={4000} onChange={(e) => setBody(e.target.value)}
            placeholder={deal.status === 'loi' || deal.status === 'due_diligence' ? 'Write a message…' : 'Ask about the handover…'}
            className="min-w-0 flex-1 rounded-xl border border-slate-300 px-4 py-3 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none" />
          <button type="submit" disabled={action.isPending || !body.trim()} className="rounded-xl bg-ink px-5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
            Send
          </button>
        </div>
        {action.error && <p role="alert" className="mt-2 text-sm text-red-700">{action.error.message}</p>}
      </form>
    </Card>
  )
}

function IssueForm({ deal, onDone }: { deal: Deal; onDone: () => void }) {
  const action = useDealAction(deal.id)
  const [reason, setReason] = useState('')
  const id = useId()
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        action.mutate({ type: 'issue', reason }, { onSuccess: onDone })
      }}
      className="mt-6 animate-enter rounded-2xl border border-red-200 bg-red-50 p-5"
    >
      <label htmlFor={id} className="font-semibold text-red-900">What's wrong?</label>
      <p className="text-sm text-red-800">
        Raising an issue pauses the deal here until Product Exit support resolves it. It does not pause Escrow.com: if
        Escrow.com holds the payment, don't accept it there and raise the problem with Escrow.com too.{' '}
        <Link to="/guides/disputes" className="font-semibold underline">How disputes work</Link>
      </p>
      <textarea id={id} required rows={3} maxLength={4000} value={reason} onChange={(e) => setReason(e.target.value)}
        className="mt-3 w-full rounded-lg border border-red-200 bg-white p-3 focus:ring-2 focus:ring-red-200 focus:outline-none" />
      {action.error && <p role="alert" className="mt-2 text-sm text-red-700">{action.error.message}</p>}
      <div className="mt-3 flex gap-2">
        <button type="submit" disabled={action.isPending || !reason.trim()} className="rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 disabled:opacity-60">
          Raise issue
        </button>
        <button type="button" onClick={onDone} className="px-4 font-semibold text-red-900">Cancel</button>
      </div>
    </form>
  )
}

function DealRoom({ deal }: { deal: Deal }) {
  const [raising, setRaising] = useState(false)
  const messageRef = useRef<HTMLInputElement>(null)
  const buyer = deal.viewerRole === 'buyer'
  const other = buyer ? deal.seller : deal.buyer
  const closed = deal.status === 'completed' || deal.status === 'cancelled' || deal.status === 'refunded'
  const letter = deal.status === 'loi' || deal.status === 'due_diligence'

  return (
    <div className="mx-auto max-w-7xl px-6 py-10 lg:px-10">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <p className="font-mono text-sm text-slate-600">Deal {deal.reference} · opened {longDate(deal.createdAt)} · {dealStatusLabel(deal.status)}</p>
          <Link to="/guides/deal-room" className="text-sm font-semibold text-brand-700 hover:text-brand-800">How the deal room works</Link>
          <h1 className="font-display mt-2 text-5xl">Deal room: {deal.productName}</h1>
          <p className="mt-2 text-lg text-slate-600">
            You ({deal.viewerRole}) and {other.displayName} ({buyer ? 'seller' : 'buyer'}).{' '}
            {letter
              ? 'The letter of intent is non-binding except for exclusivity and confidentiality.'
              : buyer
                ? 'Confirm each asset as it arrives; escrow releases after inspection.'
                : 'Mark each asset as sent; the buyer confirms it.'}
          </p>
        </div>
        <div className="flex gap-3">
          {!closed && deal.status !== 'disputed' && (
            <button type="button" onClick={() => setRaising(!raising)} className="rounded-xl border border-slate-300 bg-white px-5 py-3 font-semibold hover:bg-slate-50">
              Raise an issue
            </button>
          )}
          <button type="button" onClick={() => messageRef.current?.focus()} className="rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft">
            Message {buyer ? 'seller' : 'buyer'}
          </button>
        </div>
      </div>

      {raising && <IssueForm deal={deal} onDone={() => setRaising(false)} />}
      {deal.openIssue && (
        <div role="status" className="mt-6 rounded-2xl border border-red-200 bg-red-50 p-5 text-red-900">
          <p className="font-semibold">Issue open: the deal is paused</p>
          <p className="mt-1">“{deal.openIssue.reason}” · raised by {deal.openIssue.openedByName} on {shortDate(deal.openIssue.openedAt)}</p>
        </div>
      )}

      <div className="mt-6"><Timeline deal={deal} /></div>

      <div className="mt-6 grid gap-6 lg:grid-cols-[1fr_28rem]">
        <div className="min-w-0 space-y-6">
          {deal.usesLoi && deal.loi && <LOIPanel deal={deal} />}
          {!letter && <Checklist deal={deal} />}
          {deal.status === 'completed' && <ReviewPanel dealId={deal.id} />}
          <SoldPanel deal={deal} />
          <DealStructurePanel assetType={deal.assetType} currency={deal.currency} dealId={deal.id} role={deal.viewerRole === 'buyer' ? 'buyer' : 'seller'} status={deal.status}
            escrowOpen={deal.escrow !== null && deal.escrow.status !== 'cancelled'} />
          <DDReviewPanel dealId={deal.id} role={deal.viewerRole === 'buyer' ? 'buyer' : 'seller'} status={deal.status} />
          <DealSignedDocuments dealId={deal.id} role={deal.viewerRole} />
          <DealDataRoom dealId={deal.id} role={deal.viewerRole} />
        </div>
        <div className="space-y-6">
          {!letter && <EscrowCard deal={deal} />}
          {!letter && <EscrowHandoff status={deal.status} />}
          {!letter && <AgreementsCard deal={deal} />}
          <ActivityCard deal={deal} inputRef={messageRef} />
        </div>
      </div>
    </div>
  )
}

export function DealPage() {
  const { dealId = '' } = useParams()
  const deal = useDeal(dealId)

  if (deal.isPending) return <p className="mx-auto max-w-7xl px-6 py-16 text-slate-500 lg:px-10 animate-loading">Loading deal…</p>
  // A failed poll keeps the room as it was, unless the deal is gone.
  if (deal.isLoadingError || isGone(deal.error)) {
    const notFound = deal.error instanceof ApiError && deal.error.status === 404
    return (
      <div className="mx-auto max-w-2xl px-6 py-24 text-center">
        <h1 className="font-display text-3xl">{notFound ? 'Deal not found' : "We couldn't load this deal"}</h1>
        <p className="mt-3 text-slate-600">{notFound ? "It doesn't exist or you aren't part of it." : deal.error?.message}</p>
        <Link to="/deals" className="mt-6 inline-block font-semibold text-brand-600 hover:text-brand-800">← My deals</Link>
      </div>
    )
  }
  return (
    <div className="bg-slate-50">
      <DealRoom deal={deal.data} />
    </div>
  )
}
