import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { Dialog } from '../components/dialog'
import { IdentityBadge, VerifiedBadge } from '../components/verified-badge'
import { activityTime, initials } from '../lib/format'
import { downloadFile, useDecideNda, useSellerNdas } from '../features/nda/api'
import { ndaStatusLabel, ndaStatusTone } from '../features/nda/labels'
import type { NDASignature } from '../features/nda/schemas'

const views = ['pending', 'decided', 'all'] as const
type View = (typeof views)[number]

function parseView(v: string | null): View {
  return views.find((x) => x === v) ?? 'pending'
}

function viewLabel(v: View): string {
  switch (v) {
    case 'pending':
      return 'To review'
    case 'decided':
      return 'Decided'
    case 'all':
      return 'All'
    default: {
      const exhaustive: never = v
      return exhaustive
    }
  }
}

function inView(n: NDASignature, v: View): boolean {
  switch (v) {
    case 'pending':
      return n.status === 'pending'
    case 'decided':
      return n.status !== 'pending'
    case 'all':
      return true
    default: {
      const exhaustive: never = v
      return exhaustive
    }
  }
}

/** The agreement exactly as the buyer signed it. */
function AgreementDialog({ nda, onClose }: { nda: NDASignature; onClose: () => void }) {
  const [error, setError] = useState('')
  const filename = nda.kind === 'custom' ? nda.documentName : `NDA - ${nda.signedName}.txt`
  return (
    <Dialog title={`NDA signed by ${nda.signedName}`} onClose={onClose} wide>
      <pre className="max-h-[60vh] overflow-auto rounded-lg border border-slate-200 bg-slate-50 p-4 font-sans text-sm whitespace-pre-wrap text-slate-700">
        {nda.agreementText}
      </pre>
      {error && <p role="alert" className="mt-3 text-sm text-red-700">{error}</p>}
      <div className="mt-4 flex justify-end">
        <button
          type="button"
          onClick={() => downloadFile(`/api/v1/studio/ndas/${nda.id}/document`, filename).catch(() => setError('Couldn’t download the NDA.'))}
          className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50"
        >
          {nda.kind === 'custom' ? `Download ${nda.documentName}` : 'Download as text'}
        </button>
      </div>
    </Dialog>
  )
}

function NdaRow({ nda }: { nda: NDASignature }) {
  const decide = useDecideNda()
  const [viewing, setViewing] = useState(false)
  const s = nda.signer
  const busy = decide.isPending

  return (
    <li className="py-6">
      <div className="flex flex-wrap items-start gap-x-6 gap-y-3">
        {s.avatarUrl ? (
          <img src={s.avatarUrl} alt="" className="size-12 shrink-0 rounded-full object-cover" />
        ) : (
          <span className="flex size-12 shrink-0 items-center justify-center rounded-full bg-orange-50 font-semibold text-orange-700" aria-hidden="true">
            {initials(s.displayName)}
          </span>
        )}
        <div className="min-w-0 flex-1 basis-72">
          <div className="flex flex-wrap items-center gap-2">
            <Link to={`/u/${s.id}`} className="inline-flex items-center gap-1.5 text-lg font-semibold hover:text-brand-700">
              {s.displayName}
              {s.identityVerified && <IdentityBadge className="size-4" />}
              {s.backgroundClear && <VerifiedBadge className="size-4" />}
            </Link>
            <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${ndaStatusTone(nda.status)}`}>{ndaStatusLabel(nda.status)}</span>
          </div>
          <p className="mt-0.5 text-sm text-slate-500">
            {[s.headline, `member since ${new Date(s.memberSince).getFullYear()}`, `${s.productsBought} ${s.productsBought === 1 ? 'purchase' : 'purchases'} on Sellbility`]
              .filter(Boolean)
              .join(' · ')}
          </p>
          <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
            <li className={s.identityVerified ? 'text-emerald-700' : 'text-slate-500'}>
              {s.identityVerified ? '✓ Identity verified' : 'Identity not verified'}
            </li>
            <li className={s.backgroundClear ? 'text-emerald-700' : 'text-slate-500'}>
              {s.backgroundClear ? '✓ Background check clear' : 'No background check'}
            </li>
          </ul>
          {s.about && <p className="mt-2 line-clamp-3 max-w-prose text-[15px] text-slate-600">{s.about}</p>}
          {s.expertise.length > 0 && (
            <ul className="mt-2 flex flex-wrap gap-1.5" aria-label="Expertise">
              {s.expertise.map((e) => (
                <li key={e} className="rounded-md border border-slate-200 px-2 py-0.5 text-xs text-slate-600">{e}</li>
              ))}
            </ul>
          )}
          <p className="mt-3 text-sm text-slate-500">
            Signed {nda.kind === 'custom' ? 'your NDA' : 'Sellbility’s NDA'} as “{nda.signedName}” on{' '}
            <Link to={`/studio/listings/${nda.productId}`} className="font-medium text-slate-700 hover:text-brand-700">{nda.productName}</Link>
            {' · '}{activityTime(nda.signedAt)}
            {nda.decidedAt && nda.status !== 'pending' && ` · decided ${activityTime(nda.decidedAt)}`}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => setViewing(true)} className="rounded-lg px-3 py-2 text-sm font-semibold text-slate-600 hover:text-ink">
            View NDA
          </button>
          {nda.status !== 'approved' && (
            <button
              type="button"
              disabled={busy}
              onClick={() => decide.mutate({ id: nda.id, approve: true })}
              className="press rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
            >
              Approve and share details
            </button>
          )}
          {nda.status !== 'declined' && (
            <button
              type="button"
              disabled={busy}
              onClick={() => decide.mutate({ id: nda.id, approve: false })}
              className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
            >
              {nda.status === 'approved' ? 'Revoke access' : 'Decline'}
            </button>
          )}
        </div>
      </div>
      {decide.error && <p role="alert" className="mt-2 text-sm text-red-700">{decide.error.message}</p>}
      {viewing && <AgreementDialog nda={nda} onClose={() => setViewing(false)} />}
    </li>
  )
}

/** Studio → NDAs: buyers who signed an NDA on the seller's listings, and who sees the confidential details. */
export function StudioNdasPage() {
  const ndas = useSellerNdas()
  const [params, setParams] = useSearchParams()
  const view = parseView(params.get('status'))
  const all = ndas.data ?? []
  const shown = all.filter((n) => inView(n, view))

  return (
    <div>
      <h1 className="font-display text-5xl">NDAs</h1>
      <p className="mt-2 text-lg text-slate-600">
        Buyers who signed an NDA on your listings. Review who they are, then approve to show them the details you keep
        confidential. You can take access back later.
      </p>

      {ndas.isPending ? (
        <p className="mt-10 text-slate-500 animate-loading">Loading NDAs…</p>
      ) : ndas.isError ? (
        <p role="alert" className="mt-10 text-red-700">{ndas.error.message}</p>
      ) : (
        <>
          <div role="group" aria-label="Show NDAs" className="mt-8 inline-flex gap-1 rounded-xl border border-slate-200 bg-white p-1">
            {views.map((v) => (
              <button
                key={v}
                type="button"
                aria-pressed={view === v}
                onClick={() => {
                  const next = new URLSearchParams(params)
                  if (v === 'pending') next.delete('status')
                  else next.set('status', v)
                  setParams(next, { replace: true })
                }}
                className={`rounded-lg px-4 py-2 text-[15px] font-semibold ${view === v ? 'bg-ink text-white' : 'text-slate-600 hover:text-ink'}`}
              >
                {viewLabel(v)} <span className="font-mono">{all.filter((n) => inView(n, v)).length}</span>
              </button>
            ))}
          </div>

          <section aria-label={`${viewLabel(view)} NDAs`} className="mt-4 rounded-2xl border border-slate-200 bg-white px-7 py-1">
            {shown.length === 0 ? (
              <p className="py-5 text-slate-600">
                {all.length === 0
                  ? 'No signed NDAs yet. Turn on “NDA” in a listing’s editor to keep parts of it confidential until you approve a buyer.'
                  : view === 'pending'
                    ? 'Nothing to review. You’re all caught up.'
                    : 'Nothing here yet.'}
              </p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {shown.map((n) => <NdaRow key={n.id} nda={n} />)}
              </ul>
            )}
          </section>
        </>
      )}
    </div>
  )
}
