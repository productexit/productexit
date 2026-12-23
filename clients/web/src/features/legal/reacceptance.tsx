import { useEffect, useRef } from 'react'
import { Link, useLocation } from 'react-router'
import { onTermsReacceptance } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { legalSlug, useAcceptLegal, usePendingLegal, useRefreshPendingLegal } from './api'
import { longDate } from '../../lib/format'
import { useFocusTrap } from '../../components/use-focus-trap'

/**
 * A blocking notice when updated Terms or Privacy Policy need accepting. It
 * appears on the next visit, and when the API answers TERMS_REACCEPTANCE_REQUIRED.
 */
export function ReacceptanceHost() {
  const auth = useAuth()
  const pending = usePendingLegal()
  const accept = useAcceptLegal()
  const refresh = useRefreshPendingLegal()
  useEffect(() => onTermsReacceptance(refresh), [refresh])
  const panel = useRef<HTMLDivElement>(null)
  // The documents themselves stay readable, or nobody could read what they are asked to accept.
  const reading = useLocation().pathname.startsWith('/legal/')
  const open = !reading && auth.status === 'authenticated' && !!pending.data && pending.data.length > 0
  useFocusTrap(panel, open)

  if (reading || auth.status !== 'authenticated' || !pending.data || pending.data.length === 0) return null
  const docs = pending.data
  return (
    <div role="presentation" className="fixed inset-0 z-[60] flex items-center justify-center bg-ink/70 p-4">
      <div ref={panel} tabIndex={-1} role="alertdialog" aria-modal="true" aria-labelledby="reaccept-title" aria-describedby="reaccept-body" className="w-full max-w-lg rounded-2xl bg-white p-6 shadow-xl focus:outline-none">
        <h2 id="reaccept-title" className="text-xl font-bold tracking-tight">We've updated our terms</h2>
        <div id="reaccept-body" className="mt-3 text-slate-700">
          <p>Review and accept the updated documents to keep making offers, bidding and messaging.</p>
          <ul className="mt-3 space-y-1">
            {docs.map((d) => (
              <li key={d.id}>
                <Link to={`/legal/${legalSlug(d.kind)}/v/${d.version}`} target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">
                  {d.title} (version {d.version})
                </Link>{' '}
                <span className="text-sm text-slate-500">in force since {longDate(d.effectiveAt)}</span>
              </li>
            ))}
          </ul>
        </div>
        {accept.error && <p role="alert" className="mt-3 text-sm text-red-700">{accept.error.message}</p>}
        <div className="mt-5 flex flex-wrap items-center gap-3">
          <button
            type="button"
            disabled={accept.isPending}
            onClick={() => accept.mutate(docs.map((d) => d.id))}
            className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
          >
            {accept.isPending ? 'Saving…' : 'I agree'}
          </button>
          <button type="button" onClick={() => void auth.logout()} className="font-medium text-slate-600 hover:text-ink">
            Sign out
          </button>
        </div>
      </div>
    </div>
  )
}
