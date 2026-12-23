import { useState } from 'react'
import { Link } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { useIsAdmin } from '../../features/auth/use-is-admin'
import { useReportedMessages, useResolveReport, type ReportedMessage } from '../../features/admin/disputes-api'
import { activityTime } from '../../lib/format'

/** Messages users reported, with the thread around them. */
export function AdminReportsPage() {
  const [status, setStatus] = useState<'open' | 'closed'>('open')
  const reports = useReportedMessages(status)
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Message reports</h2>
      <p className="mt-1 text-slate-600">Reported inquiry messages. One decision covers every report on a message.</p>
      <div className="mt-4 flex gap-2" role="group" aria-label="Status">
        {(['open', 'closed'] as const).map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={status === s}
            onClick={() => setStatus(s)}
            className={`rounded-full border px-3 py-1 text-sm font-semibold ${status === s ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
          >
            {s === 'open' ? 'Open' : 'Closed'}
          </button>
        ))}
      </div>
      <div className="mt-6 space-y-4" aria-live="polite">
        {reports.isPending ? (
          <p className="text-slate-500 animate-loading">Loading reports…</p>
        ) : reports.isLoadingError ? (
          <p role="alert" className="text-red-700">{reports.error.message}</p>
        ) : reports.data.length === 0 ? (
          <p className="rounded-2xl border border-slate-200 bg-white p-6 text-slate-600">{status === 'open' ? 'No open reports.' : 'Nothing closed yet.'}</p>
        ) : (
          reports.data.map((r) => <Report key={r.messageId} r={r} />)
        )}
      </div>
    </div>
  )
}

function Report({ r }: { r: ReportedMessage }) {
  const resolve = useResolveReport()
  const isAdmin = useIsAdmin()
  const [suspending, setSuspending] = useState(false)
  return (
    <article className="rounded-2xl border border-slate-200 bg-white p-6" aria-label={`Report on a message from ${r.sender.displayName}`}>
      <p className="text-sm text-slate-500">
        About <strong>{r.listingName}</strong> · sent by <Link to={`/admin/users/${r.sender.id}`} className="font-semibold text-brand-700">{r.sender.displayName}</Link>
        {r.senderSuspended && ' (suspended)'} · {activityTime(r.sentAt)}
      </p>
      <ul className="mt-3 space-y-1 text-[15px]">
        {r.reports.map((x, i) => (
          <li key={i}>
            <strong>{x.reporterName}</strong> reported it as {x.reason}{x.details && `: ${x.details}`}
          </li>
        ))}
      </ul>
      <ol className="mt-4 space-y-2 rounded-xl bg-slate-50 p-4" aria-label="Thread context">
        {r.context.map((c) => (
          <li key={c.id} className={c.reported ? 'rounded-lg border-2 border-red-300 bg-white p-2' : 'p-2 text-slate-600'}>
            <p className="text-xs text-slate-500">{c.senderName} · {activityTime(c.sentAt)}</p>
            <p className="whitespace-pre-wrap text-[15px]">{c.body}</p>
          </li>
        ))}
      </ol>
      {r.removed && <p className="mt-2 text-sm font-semibold text-slate-500">Removed from the thread.</p>}
      {isAdmin && r.status === 'open' && (
        <div className="mt-4 flex flex-wrap gap-2">
          <button type="button" disabled={resolve.isPending} onClick={() => resolve.mutate({ messageId: r.messageId, action: 'dismiss', reason: '' })} className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Dismiss</button>
          <button type="button" disabled={resolve.isPending} onClick={() => resolve.mutate({ messageId: r.messageId, action: 'remove_message', reason: '' })} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">Remove message</button>
          <button type="button" onClick={() => setSuspending(true)} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800">Remove and suspend sender…</button>
        </div>
      )}
      <div className="mt-2"><FormError error={resolve.error} /></div>
      {suspending && <SuspendDialog r={r} onClose={() => setSuspending(false)} />}
    </article>
  )
}

function SuspendDialog({ r, onClose }: { r: ReportedMessage; onClose: () => void }) {
  const resolve = useResolveReport()
  const [reason, setReason] = useState('')
  return (
    <Dialog title={`Suspend ${r.sender.displayName}`} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          resolve.mutate({ messageId: r.messageId, action: 'suspend_sender', reason: reason.trim() }, { onSuccess: onClose })
        }}
        className="space-y-4"
      >
        <label className="block text-sm font-medium text-slate-700">
          Reason (the sender sees this word for word)
          <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={4} maxLength={1000} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <FormError error={resolve.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={resolve.isPending || reason.trim() === ''} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 disabled:opacity-60">
            Remove and suspend
          </button>
        </div>
      </form>
    </Dialog>
  )
}
