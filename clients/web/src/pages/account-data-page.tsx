import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { ApiError } from '../lib/api'
import { fetchExport, useDeleteAccount, useRequestExport } from '../features/account/api'
import { useAuth } from '../features/auth/auth-context'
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
  // The "your copy is ready" email links here with the export's id.
  const [params] = useSearchParams()
  const [exportId, setExportId] = useState<string | null>(params.get('export'))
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

  function ask(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(null)
    request.mutate(
      { password: String(new FormData(e.currentTarget).get('password')) },
      {
        onSuccess: (res) => {
          setExportId(res.id)
          setStatus(res.status)
        },
        onError: setError,
      },
    )
  }

  const limited = error instanceof ApiError && error.code === 'RATE_LIMITED'

  return (
    <section aria-labelledby="export-heading" className="space-y-4">
      <h2 id="export-heading" className="text-xl font-bold">Download a copy</h2>
      <p className="text-sm text-slate-600">
        A ZIP of JSON files: your profile and settings, your products and listings, offers, bids, deals on your side, your
        conversations, NDA signatures, reviews, notifications and purchases, plus the files you uploaded. Other people's email
        addresses are never included. You can ask once a day, and we email you when somebody does.
      </p>
      {!exportId && (
        <form onSubmit={ask} aria-labelledby="export-heading" className="max-w-sm space-y-4">
          <Field label="Password" name="password" type="password" autoComplete="current-password" required />
          <SubmitButton pending={request.isPending}>Request my data</SubmitButton>
        </form>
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
  const { setSession } = useAuth()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const scheduled = useRef(false)

  // The server has ended every session. This tab signs out as the page goes away, once the login page,
  // which says when the account goes, has taken its place: any sooner and RequireAuth would redirect instead.
  useLayoutEffect(() => () => {
    if (!scheduled.current) return
    setSession(null)
    queryClient.clear()
  }, [queryClient, setSession])

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    remove.mutate(
      { password: String(form.get('password')), confirm: String(form.get('confirm')) },
      {
        onSuccess: (res) => {
          scheduled.current = true
          void navigate('/login', { replace: true, state: { deletionScheduledFor: res.scheduledFor } })
        },
      },
    )
  }

  const blocked = remove.error instanceof ApiError && remove.error.code === 'ACCOUNT_DELETE_BLOCKED'

  return (
    <section aria-labelledby="delete-heading" className="space-y-4 rounded-xl border border-red-200 p-5">
      <h2 id="delete-heading" className="text-xl font-bold text-red-800">Delete my account</h2>
      <p className="text-sm text-slate-600">
        We wait 14 days before deleting, so you can change your mind by logging in. Then your details are removed. Deals, signed
        agreements and payment records are kept for seven years, as the law requires, with your personal details removed where
        the law allows.
      </p>
      <form onSubmit={onSubmit} aria-labelledby="delete-heading" className="space-y-4">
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
