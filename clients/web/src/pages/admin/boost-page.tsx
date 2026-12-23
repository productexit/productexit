import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Link, useParams } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError, SubmitButton } from '../../components/form'
import { useAuth } from '../../features/auth/auth-context'
import { AdPreviews } from '../../features/boosts/ad-preview'
import { useAdminBoost, useAdminBoostAction, type AdminBoostAction, type BoostStatsDay } from '../../features/boosts/api'
import { BoostCopyForm } from '../../features/boosts/copy-editor'
import { boostStatusLabel, boostTabLabel, endReasonText, taskKindLabel } from '../../features/boosts/labels'
import { BoostResults } from '../../features/boosts/results'
import type { AdminBoostDetail, BoostMetaView } from '../../features/boosts/schemas'
import { useCompleteTask } from '../../features/promotions/api'
import { activityTime, longDate, longDateTime, money, moneyTextToCents } from '../../lib/format'

const card = 'mt-6 rounded-2xl border border-slate-200 bg-white p-6'
const button = 'rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-semibold hover:bg-slate-50 aria-disabled:opacity-60'
const dangerButton = 'rounded-lg bg-red-700 px-3 py-1.5 text-sm font-semibold text-white hover:bg-red-800 aria-disabled:opacity-60'
const input = 'mt-1 block w-full rounded-md border border-slate-300 px-3 py-1.5 text-[15px]'

type Run = (a: AdminBoostAction, done?: () => void) => void

/** One boost for staff: the ad, the targeting to paste into Ads Manager, results, tasks and history. Admins act. */
export function AdminBoostPage() {
  const { boostId = '' } = useParams()
  const boost = useAdminBoost(boostId)
  const action = useAdminBoostAction(boostId)
  const statusRef = useRef<HTMLParagraphElement>(null)
  const [moves, setMoves] = useState(0)
  useEffect(() => {
    // The control that was used is often gone after an action: focus the new status instead.
    if (moves > 0) statusRef.current?.focus()
  }, [moves])

  if (boost.isPending) return <p className="text-slate-500 animate-loading">Loading…</p>
  if (boost.isLoadingError) return <p role="alert" className="text-red-700">{boost.error.message}</p>
  const b = boost.data

  const run: Run = (a, done) => {
    if (action.isPending) return
    action.mutate(a, {
      onSuccess: () => {
        done?.()
        setMoves((n) => n + 1)
      },
    })
  }

  return (
    <div>
      <Link to={`/admin/boosts?tab=${b.tab}`} className="text-[15px] font-semibold text-slate-600 hover:text-ink">
        {boostTabLabel(b.tab)}
      </Link>
      <h2 className="mt-2 text-3xl font-bold tracking-tight">Boost for {b.listingName || 'a deleted listing'}</h2>
      <p ref={statusRef} tabIndex={-1} className="mt-1 text-lg font-semibold focus:outline-2 focus:outline-offset-2 focus:outline-brand-600">
        {boostStatusLabel(b.status)}
        {b.pauseReason && ` (${b.pauseReason.replaceAll('_', ' ')})`}
      </p>
      <Summary b={b} />
      {b.meta && <MetaSection b={b} meta={b.meta} />}
      {b.canAct ? (
        <Actions b={b} run={run} pending={action.isPending} error={action.error} />
      ) : (
        <p className="mt-4 rounded-lg bg-slate-100 px-3 py-2 text-sm text-slate-700">Read-only: only admins can act on boosts.</p>
      )}
      <Section title="The ad">
        <p className="text-sm text-slate-600">
          Built only from what a visitor without an NDA sees. {b.creative.editedBy === 'seller' && 'The seller edited the text.'}
          {b.creative.editedBy === 'staff' && 'Staff edited the text.'}
        </p>
        {b.copyWarnings.length > 0 && (
          <ul className="mt-2 list-disc rounded-lg bg-amber-50 py-2 pr-3 pl-7 text-sm text-amber-900">
            {b.copyWarnings.map((w) => <li key={w}>{w}</li>)}
          </ul>
        )}
        <CopyTable b={b} />
        <AdPreviews previewUrls={b.previewUrls} copy={b.creative.copy} />
      </Section>
      <Targeting b={b} />
      {b.startsAt && (
        <Section title="Results">
          <BoostResults boost={b} />
        </Section>
      )}
      <Refund b={b} />
      <Tasks b={b} />
      <History b={b} />
    </div>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className={card}>
      <h3 className="text-xl font-bold">{title}</h3>
      <div className="mt-3">{children}</div>
    </section>
  )
}

function Summary({ b }: { b: AdminBoostDetail }) {
  const auth = useAuth()
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  const currency = b.currency.toUpperCase()
  const campaignId = typeof b.external.meta_campaign_id === 'string' ? b.external.meta_campaign_id : ''
  const rows: [string, ReactNode][] = [
    ['Listing', (
      <>
        <Link to={`/admin/listings/${b.listingId}`} className="font-semibold text-brand-700">{b.listingName || 'Deleted listing'}</Link>
        {' '}({b.listingStatus.replaceAll('_', ' ')}) ·{' '}
        <a href={b.listingPath} target="_blank" rel="noopener noreferrer" className="text-brand-700 underline">Public page</a>
      </>
    )],
    ['Seller', isAdmin ? <Link to={`/admin/users/${b.sellerId}`} className="text-brand-700 underline">{b.sellerName}</Link> : b.sellerName],
    ['Package', `${b.packageName} · ${b.durationDays} days · at least ${b.minReach.toLocaleString('en-US')} people`],
    ['Price', `${money(b.priceCents, currency)} (media budget ${money(b.mediaBudgetCents, currency)})`],
    ['Seller approval', b.sellerApprovedAt ? longDateTime(b.sellerApprovedAt) : 'Not yet'],
    ['Staff approval', b.staffApprovedAt ? `${longDateTime(b.staffApprovedAt)}${b.staffApprover ? ` by ${b.staffApprover}` : ''}` : 'Not yet'],
    ['Runs', b.startsAt ? `${longDate(b.startsAt)} to ${b.endsAt ? longDate(b.endsAt) : '…'}` : 'Not launched'],
    ['Fulfilment', b.fulfilment === 'meta_api' ? 'Meta Marketing API' : 'By hand in Ads Manager'],
    ['Meta campaign id', campaignId || '—'],
  ]
  if (b.endReason) rows.push(['Ended', `${b.endedAt ? `${longDate(b.endedAt)}: ` : ''}${endReasonText(b.endReason)}`])
  if (b.reviewNote) rows.push(['Review note', b.reviewNote])
  if (b.boostAgain) rows.push(['Would boost again', b.boostAgain === 'yes' ? 'Yes' : 'No'])
  return (
    <dl className="mt-4 grid gap-x-8 rounded-2xl border border-slate-200 bg-white p-6 text-[15px] sm:grid-cols-2">
      {rows.map(([label, value]) => (
        <div key={label} className="border-b border-slate-100 py-1.5">
          <dt className="text-sm text-slate-500">{label}</dt>
          <dd className="whitespace-pre-wrap">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

function CopyTable({ b }: { b: AdminBoostDetail }) {
  const { copy, generated } = b.creative
  const rows: [string, string, string][] = [
    ['Headline', copy.headline, generated.headline],
    ['Primary text', copy.primaryText, generated.primaryText],
    ['Description', copy.description, generated.description],
  ]
  return (
    <dl className="mt-3 space-y-2 text-[15px]">
      {rows.map(([label, value, original]) => (
        <div key={label}>
          <dt className="flex items-center gap-2 text-sm text-slate-500">
            {label} <CopyButton value={value} label={label} />
          </dt>
          <dd className="font-medium">{value || '—'}</dd>
          {original !== value && <dd className="text-sm text-slate-500">Generated: {original || '—'}</dd>}
        </div>
      ))}
    </dl>
  )
}

/** Copies a value for pasting into Ads Manager, and says so. */
function CopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState<'' | 'yes' | 'failed'>('')
  if (!value) return null
  return (
    <>
      <button
        type="button"
        onClick={() => {
          navigator.clipboard.writeText(value).then(
            () => setCopied('yes'),
            () => setCopied('failed'),
          )
        }}
        className="rounded border border-slate-300 bg-white px-2 py-0.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
      >
        Copy{' '}<span className="sr-only">{label}</span>
      </button>
      <span role="status" className="text-xs text-emerald-700">
        {copied === 'yes' ? 'Copied' : copied === 'failed' ? "Couldn't copy: select the text instead" : ''}
      </span>
    </>
  )
}

function metaStatusText(s: BoostMetaView['desiredStatus']): string {
  switch (s) {
    case '':
      return 'Not set'
    case 'active':
      return 'Active'
    case 'paused':
      return 'Paused'
    case 'stopped':
      return 'Stopped'
    default: {
      const exhaustive: never = s
      return exhaustive
    }
  }
}

/** Phase C: the boost's objects in Meta, with links into Ads Manager, and the sync state. */
function MetaSection({ b, meta }: { b: AdminBoostDetail; meta: BoostMetaView }) {
  const ids: [string, string, string][] = [
    ['Campaign', meta.campaignId, meta.campaignUrl],
    ['Ad set', meta.adSetId, meta.adSetUrl],
    ['Ad', meta.adId, meta.adUrl],
    ['Creative', meta.creativeId, ''],
  ]
  const pending = meta.desiredStatus !== '' && meta.desiredStatus !== meta.appliedStatus
  return (
    <Section title="Meta Marketing API">
      {!meta.configured && (
        <p role="note" className="mb-3 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-900">
          The Meta credentials are not set, so nothing is synced. Set them at Admin, Integrations.
        </p>
      )}
      {b.status === 'approved' && !meta.gaveUpAt && (
        <p className="mb-3 text-[15px] text-slate-700">
          The launcher builds and starts this campaign within a minute of approval
          {meta.nextAttemptAt ? `; next attempt ${longDateTime(meta.nextAttemptAt)}` : ''}.
        </p>
      )}
      {meta.gaveUpAt && (
        <p role="alert" className="mb-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800">
          The launcher gave up after {meta.attempts} failed attempts ({longDateTime(meta.gaveUpAt)}). Fix the cause, then Retry.
        </p>
      )}
      <dl className="grid gap-x-8 text-[15px] sm:grid-cols-2">
        {ids.map(([label, id, url]) => (
          <div key={label} className="border-b border-slate-100 py-1.5">
            <dt className="text-sm text-slate-500">{label}</dt>
            <dd className="font-mono text-sm break-all">
              {id ? (
                url ? (
                  <a href={url} target="_blank" rel="noopener noreferrer" className="text-brand-700 underline">
                    {id}<span className="sr-only"> (opens Ads Manager)</span>
                  </a>
                ) : id
              ) : '—'}
            </dd>
          </div>
        ))}
        <div className="border-b border-slate-100 py-1.5">
          <dt className="text-sm text-slate-500">Wanted status</dt>
          <dd>{metaStatusText(meta.desiredStatus)}{pending && ' (being applied)'}</dd>
        </div>
        <div className="border-b border-slate-100 py-1.5">
          <dt className="text-sm text-slate-500">Status set in Meta</dt>
          <dd>{metaStatusText(meta.appliedStatus)}</dd>
        </div>
        <div className="border-b border-slate-100 py-1.5">
          <dt className="text-sm text-slate-500">Meta reports</dt>
          <dd>{meta.effectiveStatus ? meta.effectiveStatus.replaceAll('_', ' ').toLowerCase() : '—'}</dd>
        </div>
        <div className="border-b border-slate-100 py-1.5">
          <dt className="text-sm text-slate-500">Last sync</dt>
          <dd>{b.lastSyncedAt ? longDateTime(b.lastSyncedAt) : 'Never'}{meta.statsFrozenAt && ' · figures final'}</dd>
        </div>
      </dl>
      {meta.reviewFeedback && (
        <div className="mt-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-900">
          <p className="font-semibold">Meta's review feedback</p>
          <p className="whitespace-pre-wrap">{meta.reviewFeedback}</p>
          {meta.canRetry && <p className="mt-1">Edit the copy to meet the policy, then Retry (once).</p>}
        </div>
      )}
      {meta.lastError && <p className="mt-3 text-sm text-red-800">Last error: {meta.lastError}</p>}
    </Section>
  )
}

function Targeting({ b }: { b: AdminBoostDetail }) {
  const t = b.targeting
  const rows: [string, string][] = [
    ['Campaign, ad set and ad name', t.campaignName],
    ['Lifetime budget', t.lifetimeBudgetText],
    ['Website URL', t.landingUrl],
    ['Countries', t.countries.join(', ')],
    ['Minimum age', String(t.ageMin)],
    ['Interests', t.interests.join(', ')],
    ['Special ad category', t.specialAdCategory ?? 'None'],
  ]
  return (
    <Section title="Targeting for Ads Manager">
      <p className="text-sm text-slate-600">
        Objective Traffic, optimised for link clicks, placements automatic, call to action Learn More. Paste these exactly; the website URL
        carries the tags that count visits as paid.
      </p>
      <dl className="mt-3 space-y-2 text-[15px]">
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt className="flex items-center gap-2 text-sm text-slate-500">
              {label} <CopyButton value={value} label={label} />
            </dt>
            <dd className="font-mono text-sm break-all">{value || '—'}</dd>
          </div>
        ))}
      </dl>
      {t.removedCountries.length > 0 && (
        <p className="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-900">
          Left out because they are sanctioned: {t.removedCountries.join(', ')}. Never add them in Ads Manager.
        </p>
      )}
    </Section>
  )
}

function Refund({ b }: { b: AdminBoostDetail }) {
  if (!b.refundFlaggedAt && !b.refundIssuedAt) return null
  const currency = b.currency.toUpperCase()
  return (
    <Section title="Refund">
      <dl className="space-y-1 text-[15px]">
        <div><dt className="inline text-slate-500">Flagged: </dt><dd className="inline">{b.refundFlaggedAt ? `${money(b.refundCents, currency)} on ${longDate(b.refundFlaggedAt)}` : '—'}</dd></div>
        {b.refundReason && <div><dt className="inline text-slate-500">Reason: </dt><dd className="inline">{b.refundReason.replaceAll('_', ' ')}</dd></div>}
        <div>
          <dt className="inline text-slate-500">Issued: </dt>
          <dd className="inline">{b.refundIssuedAt ? `${money(b.refundIssuedCents, currency)} on ${longDate(b.refundIssuedAt)}` : 'Not yet. Refund it in Stripe; the webhook records it here.'}</dd>
        </div>
      </dl>
    </Section>
  )
}

function Tasks({ b }: { b: AdminBoostDetail }) {
  if (b.tasks.length === 0) return null
  return (
    <Section title="Staff tasks">
      <ul className="divide-y divide-slate-100">
        {b.tasks.map((t) => <TaskRow key={t.id} task={t} canAct={b.canAct} />)}
      </ul>
    </Section>
  )
}

function TaskRow({ task, canAct }: { task: AdminBoostDetail['tasks'][number]; canAct: boolean }) {
  const complete = useCompleteTask()
  const [note, setNote] = useState('')
  return (
    <li className="py-3">
      <p><span className="font-semibold">{taskKindLabel(task.kind)}</span> · opened {longDate(task.createdAt)}</p>
      {task.detail && <p className="text-sm text-slate-700">{task.detail}</p>}
      {task.status === 'done' ? (
        <p className="text-sm text-slate-500">Done{task.completedAt && ` ${longDate(task.completedAt)}`}{task.note && `: ${task.note}`}</p>
      ) : canAct ? (
        <form
          className="mt-2 flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (!complete.isPending) complete.mutate({ id: task.id, note })
          }}
        >
          <input
            aria-label={`Note for ${taskKindLabel(task.kind)}`}
            placeholder="Note (optional)"
            value={note}
            maxLength={2000}
            onChange={(e) => setNote(e.target.value)}
            className="min-w-0 flex-1 rounded-md border border-slate-300 px-3 py-1.5 text-sm"
          />
          <button type="submit" aria-disabled={complete.isPending || undefined} className={button}>Mark done</button>
        </form>
      ) : (
        <p className="text-sm text-slate-500">Open</p>
      )}
      <FormError error={complete.error} />
    </li>
  )
}

function History({ b }: { b: AdminBoostDetail }) {
  return (
    <Section title="History">
      {b.history.length === 0 ? (
        <p className="text-slate-600">Nothing yet.</p>
      ) : (
        <ol className="space-y-2 text-[15px]">
          {b.history.map((e, i) => (
            <li key={`${e.at}-${i}`}>
              <span className="font-mono text-sm">{e.action}</span> · {e.actorName || 'System'} · {activityTime(e.at)}
              {e.data && typeof e.data.note === 'string' && e.data.note && <span className="block text-sm text-slate-600">{e.data.note}</span>}
              {e.data && typeof e.data.reason === 'string' && e.data.reason && <span className="block text-sm text-slate-600">{e.data.reason}</span>}
            </li>
          ))}
        </ol>
      )}
    </Section>
  )
}

// --- Actions ---

type Panel = '' | 'changes' | 'copy' | 'reject' | 'launch' | 'stats' | 'pause' | 'end'

function Actions({ b, run, pending, error }: { b: AdminBoostDetail; run: Run; pending: boolean; error: Error | null }) {
  const [panel, setPanel] = useState<Panel>('')
  // Paused for a new ad (the NDA mask changed): it waits for both approvals.
  const maskPause = b.status === 'paused' && (b.staffApprovedAt === null || b.sellerApprovedAt === null)
  const [openedAt] = useState(() => Date.now())
  const started = b.startsAt !== null && new Date(b.startsAt).getTime() <= openedAt
  const reviewing = b.status === 'pending_approval' || b.status === 'changes_requested'
  // Phase C: the Marketing API launches and syncs; staff build by hand only when it gave up.
  const metaRetry = b.status === 'rejected' && (b.meta?.canRetry ?? false)
  const can = {
    approve: (b.status === 'pending_approval' || maskPause) && !b.staffApprovedAt && b.creative.contentHash !== '',
    changes: b.status === 'pending_approval',
    copy: reviewing || maskPause || metaRetry,
    // Only before it runs; a started boost is ended with End early.
    reject: reviewing || b.status === 'approved' || ((b.status === 'scheduled' || b.status === 'paused') && !started),
    launch: b.status === 'approved' && (b.meta === null || b.meta.gaveUpAt !== null),
    stats: b.startsAt !== null && b.fulfilment === 'manual',
    sync: b.meta?.canForceSync ?? false,
    retry: b.meta?.canRetry ?? false,
    pause: b.status === 'running' || b.status === 'scheduled',
    resume: b.status === 'paused',
    end: b.status === 'approved' || b.status === 'scheduled' || b.status === 'running' || b.status === 'paused',
  }
  const close = () => setPanel('')
  const open = (p: Panel) => () => setPanel(panel === p ? '' : p)
  const any = Object.values(can).some(Boolean)
  // Cancel returns focus to the button that opened the panel (a saved form
  // moves it to the status instead, in AdminBoostPage).
  const section = useRef<HTMLElement>(null)
  const cancel = () => {
    const from = panel
    flushSync(() => setPanel(''))
    section.current?.querySelector<HTMLButtonElement>(`button[data-panel="${from}"]`)?.focus()
  }

  return (
    <section ref={section} className={card} aria-labelledby="boost-actions-heading">
      <h3 id="boost-actions-heading" className="text-xl font-bold">Actions</h3>
      {!any && <p className="mt-2 text-slate-600">Nothing to do on a finished boost.</p>}
      <div className="mt-3 flex flex-wrap gap-2">
        {can.approve && (
          <button type="button" aria-disabled={pending || undefined} onClick={() => run({ kind: 'approve', creativeVersion: b.creative.version })} className={button}>
            Approve the ad
          </button>
        )}
        {can.changes && <button type="button" data-panel="changes" aria-expanded={panel === 'changes'} onClick={open('changes')} className={button}>Request changes</button>}
        {can.copy && <button type="button" data-panel="copy" aria-expanded={panel === 'copy'} onClick={open('copy')} className={button}>Edit copy</button>}
        {can.launch && <button type="button" data-panel="launch" aria-expanded={panel === 'launch'} onClick={open('launch')} className={button}>Mark launched</button>}
        {can.stats && <button type="button" data-panel="stats" aria-expanded={panel === 'stats'} onClick={open('stats')} className={button}>Enter daily stats</button>}
        {can.pause && <button type="button" data-panel="pause" aria-expanded={panel === 'pause'} onClick={open('pause')} className={button}>Pause</button>}
        {can.resume && (
          <button type="button" aria-disabled={pending || undefined} onClick={() => run({ kind: 'resume' })} className={button}>Resume</button>
        )}
        {can.sync && (
          <button type="button" aria-disabled={pending || undefined} onClick={() => run({ kind: 'sync' })} className={button}>Force sync</button>
        )}
        {can.retry && (
          <button type="button" aria-disabled={pending || undefined} onClick={() => run({ kind: 'retry' })} className={button}>
            {b.status === 'rejected' ? 'Retry with Meta' : 'Retry the launch'}
          </button>
        )}
        {can.end && <button type="button" data-panel="end" onClick={() => setPanel('end')} className={dangerButton}>End early</button>}
        {can.reject && <button type="button" data-panel="reject" onClick={() => setPanel('reject')} className={dangerButton}>Reject</button>}
      </div>
      {panel === '' && <div className="mt-3"><FormError error={error} /></div>}
      {panel === 'changes' && (
        <NoteForm
          label="What the seller should change"
          submit="Send to the seller"
          max={2000}
          pending={pending}
          error={error}
          onCancel={cancel}
          onSubmit={(note) => run({ kind: 'request-changes', note }, close)}
        />
      )}
      {panel === 'copy' && (
        <BoostCopyForm
          copy={b.creative.copy}
          pending={pending}
          error={error}
          submitLabel="Save copy"
          onCancel={cancel}
          onSubmit={(input) => run({ kind: 'copy', ...input }, close)}
        />
      )}
      {panel === 'launch' && <LaunchForm onDone={close} pending={pending} error={error} onCancel={cancel} run={run} />}
      {panel === 'stats' && <StatsForm onDone={close} b={b} pending={pending} error={error} onCancel={cancel} run={run} />}
      {panel === 'pause' && <PauseForm onDone={close} pending={pending} error={error} onCancel={cancel} run={run} />}
      {panel === 'reject' && (
        <Dialog title="Reject this boost?" onClose={close}>
          <p className="text-[15px] text-slate-700">
            The ad won't run, a full refund of {money(b.priceCents, b.currency.toUpperCase())} is flagged for you to issue in Stripe, and the
            seller is emailed your reason.
          </p>
          <NoteForm label="Reason (sent to the seller)" submit="Reject the boost" max={2000} pending={pending} error={error} onCancel={cancel} inDialog
            onSubmit={(reason) => run({ kind: 'reject', reason }, close)} />
        </Dialog>
      )}
      {panel === 'end' && (
        <Dialog title="End this boost early?" onClose={close}>
          <p className="text-[15px] text-slate-700">
            {b.status === 'approved'
              ? 'It never ran, so it is cancelled and a full refund is flagged.'
              : b.fulfilment === 'meta_api'
                ? 'It stops now and the unspent media budget is flagged for refund. The campaign is paused in Meta within a minute.'
                : 'It stops now and the unspent media budget is flagged for refund. Stop the campaign in Ads Manager too.'}
          </p>
          <NoteForm label="Note" submit="End the boost" max={500} pending={pending} error={error} onCancel={cancel} inDialog
            onSubmit={(note) => run({ kind: 'end', note }, close)} />
        </Dialog>
      )}
    </section>
  )
}

/** Moves focus to the first field of a form that just opened. */
function useFocusFirstField(enabled = true) {
  const ref = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (enabled) ref.current?.querySelector<HTMLElement>('input, textarea, select')?.focus()
  }, [enabled])
  return ref
}

function NoteForm({ label, submit, max, pending, error, onCancel, onSubmit, inDialog = false }: {
  label: string
  submit: string
  max: number
  pending: boolean
  error: Error | null
  onCancel: () => void
  onSubmit: (note: string) => void
  /** A Dialog moves focus in and back itself. */
  inDialog?: boolean
}) {
  const id = useId()
  const [note, setNote] = useState('')
  const formRef = useFocusFirstField(!inDialog)
  return (
    <form
      ref={formRef}
      className="mt-4 space-y-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (!pending) onSubmit(note.trim())
      }}
    >
      <div>
        <label htmlFor={id} className="block text-sm font-medium text-slate-700">{label}</label>
        <textarea id={id} required rows={3} maxLength={max} value={note} onChange={(e) => setNote(e.target.value)} className={input} />
      </div>
      <FormError error={error} />
      <div className="flex gap-2">
        <div className="flex-1"><SubmitButton pending={pending}>{submit}</SubmitButton></div>
        <button type="button" onClick={onCancel} className={button}>Cancel</button>
      </div>
    </form>
  )
}

function FormShell({ children, onSubmit, submit, pending, error, onCancel }: {
  children: ReactNode
  onSubmit: () => void
  submit: string
  pending: boolean
  error: Error | null
  onCancel: () => void
}) {
  const formRef = useFocusFirstField()
  return (
    <form
      ref={formRef}
      className="mt-4 space-y-3 rounded-xl border border-slate-200 bg-slate-50 p-4"
      onSubmit={(e: FormEvent) => {
        e.preventDefault()
        if (!pending) onSubmit()
      }}
    >
      {children}
      <FormError error={error} />
      <div className="flex gap-2">
        <div className="flex-1"><SubmitButton pending={pending}>{submit}</SubmitButton></div>
        <button type="button" onClick={onCancel} className={button}>Cancel</button>
      </div>
    </form>
  )
}

const today = () => {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function LaunchForm({ pending, error, onCancel, onDone, run }: { pending: boolean; error: Error | null; onCancel: () => void; onDone: () => void; run: Run }) {
  const [start, setStart] = useState(today())
  const [campaignId, setCampaignId] = useState('')
  return (
    <FormShell
      submit="Record the launch"
      pending={pending}
      error={error}
      onCancel={onCancel}
      onSubmit={() =>
        // Today starts it now; a later day schedules it for that day's start, in your time zone.
        run({ kind: 'launch', startsAt: start === today() ? null : new Date(`${start}T00:00:00`).toISOString(), metaCampaignId: campaignId.trim() }, onDone)}
    >
      <p className="text-sm text-slate-600">Only once the ad is Active in Ads Manager. A start today or earlier runs it and emails the seller.</p>
      <label className="block text-sm font-medium text-slate-700">
        Start date
        <input type="date" required value={start} onChange={(e) => setStart(e.target.value)} className={input} />
      </label>
      <label className="block text-sm font-medium text-slate-700">
        Meta campaign id
        <input required inputMode="numeric" value={campaignId} onChange={(e) => setCampaignId(e.target.value)} className={`${input} font-mono`} />
      </label>
    </FormShell>
  )
}

function PauseForm({ pending, error, onCancel, onDone, run }: { pending: boolean; error: Error | null; onCancel: () => void; onDone: () => void; run: Run }) {
  const [reason, setReason] = useState<'staff' | 'platform_rejected'>('staff')
  const [note, setNote] = useState('')
  return (
    <FormShell submit="Pause the boost" pending={pending} error={error} onCancel={onCancel}
      onSubmit={() => run({ kind: 'pause', reason, note: note.trim() }, onDone)}>
      <fieldset>
        <legend className="text-sm font-medium text-slate-700">Why</legend>
        <label className="mt-1 flex items-center gap-2 text-[15px]">
          <input type="radio" name="pause-reason" checked={reason === 'staff'} onChange={() => setReason('staff')} />
          Product Exit paused it (the note is emailed to the seller)
        </label>
        <label className="mt-1 flex items-center gap-2 text-[15px]">
          <input type="radio" name="pause-reason" checked={reason === 'platform_rejected'} onChange={() => setReason('platform_rejected')} />
          Meta stopped the ad (the seller gets a standard message)
        </label>
      </fieldset>
      <label className="block text-sm font-medium text-slate-700">
        Note
        <textarea required rows={2} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} className={input} />
      </label>
      <p className="text-sm text-slate-600">Pause the campaign in Ads Manager too.</p>
    </FormShell>
  )
}

type DayRow = { day: string; impressions: string; reach: string; clicks: string; spend: string }
const emptyRow = (day = ''): DayRow => ({ day, impressions: '', reach: '', clicks: '', spend: '' })
const whole = (s: string) => (/^\d+$/.test(s.replace(/[,\s]/g, '')) ? Number(s.replace(/[,\s]/g, '')) : null)

function StatsForm({ b, pending, error, onCancel, onDone, run }: { b: AdminBoostDetail; pending: boolean; error: Error | null; onCancel: () => void; onDone: () => void; run: Run }) {
  const [mode, setMode] = useState<'rows' | 'csv'>('rows')
  const [rows, setRows] = useState<DayRow[]>(() => [emptyRow(today())])
  const [csv, setCsv] = useState('')
  const [lifetimeReach, setLifetimeReach] = useState(b.reach > 0 ? String(b.reach) : '')
  const [invalid, setInvalid] = useState('')
  const reach = lifetimeReach.trim() === '' ? null : whole(lifetimeReach)

  function submit() {
    if (lifetimeReach.trim() !== '' && reach === null) {
      setInvalid('Lifetime reach must be a whole number.')
      return
    }
    if (mode === 'csv') {
      setInvalid('')
      run({ kind: 'stats-csv', csv, lifetimeReach: reach }, onDone)
      return
    }
    const days: BoostStatsDay[] = []
    for (const r of rows) {
      const parsed = { impressions: whole(r.impressions), reach: whole(r.reach), clicks: whole(r.clicks), spendCents: moneyTextToCents(r.spend) }
      if (!r.day || parsed.impressions === null || parsed.reach === null || parsed.clicks === null || parsed.spendCents === null) {
        setInvalid(`Fill in every column for ${r.day || 'each day'}: whole numbers, and the spend in dollars.`)
        return
      }
      days.push({ day: r.day, impressions: parsed.impressions, reach: parsed.reach, clicks: parsed.clicks, spendCents: parsed.spendCents })
    }
    setInvalid('')
    run({ kind: 'stats', days, lifetimeReach: reach }, onDone)
  }

  const update = (i: number, patch: Partial<DayRow>) => setRows(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))
  const cell = 'w-full rounded-md border border-slate-300 px-2 py-1 text-sm'

  return (
    <FormShell submit="Save stats" pending={pending} error={error} onCancel={onCancel} onSubmit={submit}>
      <div className="flex gap-2" role="group" aria-label="How to enter stats">
        <button type="button" aria-pressed={mode === 'rows'} onClick={() => setMode('rows')} className={`${button} aria-pressed:bg-ink aria-pressed:text-white`}>Type each day</button>
        <button type="button" aria-pressed={mode === 'csv'} onClick={() => setMode('csv')} className={`${button} aria-pressed:bg-ink aria-pressed:text-white`}>Paste CSV</button>
      </div>
      {mode === 'rows' ? (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <caption className="sr-only">Daily stats from Ads Manager</caption>
            <thead className="text-slate-500">
              <tr>
                {['Day', 'Impressions', 'Reach', 'Link clicks', 'Spend ($)'].map((h) => <th key={h} scope="col" className="pr-2 font-medium">{h}</th>)}
                <th scope="col"><span className="sr-only">Remove</span></th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={i}>
                  <td className="py-1 pr-2"><input aria-label={`Day, row ${i + 1}`} type="date" value={r.day} onChange={(e) => update(i, { day: e.target.value })} className={cell} /></td>
                  <td className="py-1 pr-2"><input aria-label={`Impressions, row ${i + 1}`} inputMode="numeric" value={r.impressions} onChange={(e) => update(i, { impressions: e.target.value })} className={cell} /></td>
                  <td className="py-1 pr-2"><input aria-label={`Reach, row ${i + 1}`} inputMode="numeric" value={r.reach} onChange={(e) => update(i, { reach: e.target.value })} className={cell} /></td>
                  <td className="py-1 pr-2"><input aria-label={`Link clicks, row ${i + 1}`} inputMode="numeric" value={r.clicks} onChange={(e) => update(i, { clicks: e.target.value })} className={cell} /></td>
                  <td className="py-1 pr-2"><input aria-label={`Spend in dollars, row ${i + 1}`} inputMode="decimal" value={r.spend} onChange={(e) => update(i, { spend: e.target.value })} className={cell} /></td>
                  <td className="py-1">
                    {rows.length > 1 && (
                      <button type="button" onClick={() => setRows(rows.filter((_, j) => j !== i))} className="text-sm text-red-700 underline">
                        Remove{' '}<span className="sr-only">row {i + 1}</span>
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <button type="button" onClick={() => setRows([...rows, emptyRow()])} className={`${button} mt-2`}>Add a day</button>
        </div>
      ) : (
        <label className="block text-sm font-medium text-slate-700">
          CSV exported from Ads Manager (by day: Reach, Impressions, Link clicks, Amount spent)
          <textarea required rows={6} value={csv} onChange={(e) => setCsv(e.target.value)} className={`${input} font-mono text-sm`} />
        </label>
      )}
      <label className="block text-sm font-medium text-slate-700">
        Lifetime reach (from the campaign's total; reach doesn't add up across days)
        <input inputMode="numeric" value={lifetimeReach} onChange={(e) => setLifetimeReach(e.target.value)} className={input} />
      </label>
      {invalid && <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">{invalid}</p>}
      <p className="text-sm text-slate-600">Re-entering a day replaces it.</p>
    </FormShell>
  )
}
