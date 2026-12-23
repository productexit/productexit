import { useState, type FormEvent } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { flagReasonLabel, reportReasons, useReportListing } from '../admin/listings-api'
import { useAuth } from '../auth/auth-context'
import { returnTo } from '../auth/return-to'

/** "Report this listing": a flag for staff. Signed-out visitors are sent to sign in. */
export function ReportListing({ listingId }: { listingId: string }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState<(typeof reportReasons)[number]>('misleading')
  const [detail, setDetail] = useState('')
  const report = useReportListing(listingId)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    report.mutate({ reason, detail: detail.trim() })
  }

  return (
    <div className="px-1 text-center">
      <button
        type="button"
        onClick={() => (auth.status === 'authenticated' ? setOpen(true) : void navigate('/login', { state: { from: returnTo(location) } }))}
        className="text-sm text-slate-500 underline underline-offset-2 hover:text-ink"
      >
        Report this listing
      </button>
      {open && (
        <Dialog title="Report this listing" onClose={() => setOpen(false)}>
          {report.isSuccess ? (
            <div>
              <p role="status" className="text-slate-700">Thanks. Our team will take a look.</p>
              <button type="button" onClick={() => setOpen(false)} className="mt-4 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">Close</button>
            </div>
          ) : (
            <form onSubmit={onSubmit} className="space-y-4">
              <label className="block text-sm font-medium text-slate-700">
                What's wrong?
                <select
                  value={reason}
                  onChange={(e) => {
                    const next = reportReasons.find((r) => r === e.target.value)
                    if (next) setReason(next)
                  }}
                  className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"
                >
                  {reportReasons.map((r) => (
                    <option key={r} value={r}>{flagReasonLabel(r)}</option>
                  ))}
                </select>
              </label>
              <label className="block text-sm font-medium text-slate-700">
                Details (optional)
                <textarea value={detail} onChange={(e) => setDetail(e.target.value)} rows={4} maxLength={2000} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
              </label>
              <FormError error={report.error} />
              <div className="flex justify-end gap-2">
                <button type="button" onClick={() => setOpen(false)} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
                <button type="submit" disabled={report.isPending} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
                  {report.isPending ? 'Sending…' : 'Send report'}
                </button>
              </div>
            </form>
          )}
        </Dialog>
      )}
    </div>
  )
}
