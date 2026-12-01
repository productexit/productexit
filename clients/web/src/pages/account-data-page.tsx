import { useEffect, useState, type FormEvent } from 'react'
import { Field, FormError, SubmitButton } from '../components/form'
import { ApiError } from '../lib/api'
import { fetchExport, useDeleteAccount, useRequestExport } from '../features/account/api'
import { longDateTime } from '../lib/format'
import { MySignedDocuments } from '../features/signed-documents/list'

/** Settings → Your data: export a copy of it, or delete the account. */
export function AccountDataPage() {
  return (
    <div className="mx-auto max-w-2xl space-y-12 px-6 py-12">
      <header>
        <h1 className="text-3xl font-bold">Your data</h1>
        <p className="mt-2 text-slate-600">Get a copy of what we hold about you, or close your account.</p>
      </header>
      <MySignedDocuments />
      <ExportSection />
      <DeleteSection />
    </div>
  )
}

function ExportSection() {
  const request = useRequestExport()
  const [exportId, setExportId] = useState<string | null>(null)
  const [status, setStatus] = useState<string | null>(null)
  const [downloadUrl, setDownloadUrl] = useState<string | null>(null)
  const [error, setError] = useState<Error | null>(null)

  useEffect(() => {
    if (!exportId || downloadUrl) return
    let cancelled = false
    const check = async () => {
      try {
        const outcome = await fetchExport(exportId)
        if (cancelled) return
        if (outcome.kind === 'ready') {
          setDownloadUrl(URL.createObjectURL(outcome.blob))
          setStatus('ready')
        } else {
          setStatus(outcome.status)
          window.setTimeout(check, 4000)
        }
      } catch (err) {
        if (!cancelled) setError(err as Error)
      }
    }
    void check()
    return () => {
      cancelled = true
    }
  }, [exportId, downloadUrl])

  useEffect(() => () => {
    if (downloadUrl) URL.revokeObjectURL(downloadUrl)
  }, [downloadUrl])

  function ask() {
    setError(null)
    request.mutate(undefined, {
      onSuccess: (res) => {
        setExportId(res.id)
        setStatus(res.status)
      },
      onError: setError,
    })
  }

  const limited = error instanceof ApiError && error.code === 'RATE_LIMITED'

  return (
    <section aria-labelledby="export-heading" className="space-y-4">
      <h2 id="export-heading" className="text-xl font-bold">Download a copy</h2>
      <p className="text-sm text-slate-600">
        A ZIP of JSON files: your profile and settings, your products and listings, offers, bids, deals on your side, your
        conversations, NDA signatures, reviews, notifications and purchases, plus the files you uploaded. Other people's email
        addresses are never included. You can ask once a day.
      </p>
      {!exportId && (
        <button type="button" onClick={ask} disabled={request.isPending} className="rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {request.isPending ? 'Asking…' : 'Request my data'}
        </button>
      )}
      {exportId && status !== 'ready' && (
        <p role="status" className="text-sm text-slate-700">
          Building your copy. This usually takes a few minutes. The page updates when it's ready.
        </p>
      )}
      {downloadUrl && (
        <a href={downloadUrl} download="productexit-export.zip" className="inline-block rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">
          Download the ZIP
        </a>
      )}
      {limited && (
        <p role="alert" className="text-sm text-amber-800">
          You asked for a copy recently. You can request another in {Math.ceil((error.retryAfter ?? 3600) / 3600)} hour(s).
        </p>
      )}
      {error && !limited && <FormError error={error} />}
    </section>
  )
}

function DeleteSection() {
  const remove = useDeleteAccount()
  const [scheduled, setScheduled] = useState<string | null>(null)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    remove.mutate(
      { password: String(form.get('password')), confirm: String(form.get('confirm')) },
      { onSuccess: (res) => setScheduled(res.scheduledFor) },
    )
  }

  const blocked = remove.error instanceof ApiError && remove.error.code === 'ACCOUNT_DELETE_BLOCKED'

  if (scheduled) {
    return (
      <section aria-labelledby="delete-heading" className="space-y-3 rounded-xl border border-slate-200 p-5">
        <h2 id="delete-heading" className="text-xl font-bold">Deletion scheduled</h2>
        <p className="text-sm text-slate-700">
          Your account will be deleted on {longDateTime(scheduled)}. We've signed you out. Log in before then to cancel it.
        </p>
      </section>
    )
  }

  return (
    <section aria-labelledby="delete-heading" className="space-y-4 rounded-xl border border-red-200 p-5">
      <h2 id="delete-heading" className="text-xl font-bold text-red-800">Delete my account</h2>
      <p className="text-sm text-slate-600">
        We wait 14 days before deleting, so you can change your mind by logging in. Then your details are removed. Deals, signed
        agreements and payment records are kept for seven years, as the law requires, with your personal details removed where
        the law allows.
      </p>
      <form onSubmit={onSubmit} className="space-y-4">
        <Field label="Password" name="password" type="password" autoComplete="current-password" required />
        <Field label='Type DELETE to confirm' name="confirm" autoComplete="off" required />
        {blocked && (
          <p role="alert" className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
            {remove.error?.message}
          </p>
        )}
        {!blocked && <FormError error={remove.error} />}
        <SubmitButton pending={remove.isPending}>Schedule deletion</SubmitButton>
      </form>
    </section>
  )
}
