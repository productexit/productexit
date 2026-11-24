import { useEffect, useState } from 'react'
import { Dialog } from '../../components/dialog'
import { onEmailNotVerified } from '../../lib/api'
import { useAuth } from './auth-context'
import { useResendVerification } from './api'

/** Resend button plus its result, shared by the banner and the dialog. */
function ResendButton({ className }: { className?: string }) {
  const resend = useResendVerification()
  if (resend.isSuccess) {
    return (
      <span role="status" className="font-medium">
        Sent. Check your inbox.
      </span>
    )
  }
  return (
    <>
      <button type="button" onClick={() => resend.mutate()} disabled={resend.isPending} className={className}>
        {resend.isPending ? 'Sending…' : 'Resend'}
      </button>
      {resend.error && (
        <span role="alert" className="text-red-700">
          {resend.error.message}
        </span>
      )}
    </>
  )
}

/** Shown to a signed-in user until their email is confirmed. Dismissible for this visit. */
export function VerifyEmailBanner() {
  const auth = useAuth()
  const [dismissed, setDismissed] = useState(false)
  if (auth.status !== 'authenticated' || auth.user.emailVerified || dismissed) return null
  return (
    <div role="region" aria-label="Confirm your email" className="border-b border-amber-200 bg-amber-50 text-sm text-amber-900">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-1 px-6 py-2.5 lg:px-10">
        <p>
          Confirm your email to make offers, bid, message and sign NDAs. We sent a link to <strong>{auth.user.email}</strong>.
        </p>
        <ResendButton className="font-semibold underline underline-offset-2 hover:text-amber-950" />
        <button
          type="button"
          onClick={() => setDismissed(true)}
          className="ml-auto rounded px-2 py-0.5 font-medium hover:bg-amber-100"
        >
          Dismiss
        </button>
      </div>
    </div>
  )
}

/** Opens when the API answers EMAIL_NOT_VERIFIED, so a gated button never fails silently. */
export function EmailNotVerifiedDialogHost() {
  const [open, setOpen] = useState(false)
  const auth = useAuth()
  useEffect(() => onEmailNotVerified(() => setOpen(true)), [])
  if (!open) return null
  return (
    <Dialog title="Confirm your email first" onClose={() => setOpen(false)}>
      <p className="text-slate-700">
        To keep sellers safe from spam, you need a confirmed email before you can make offers, bid, message, sign NDAs or
        list a product.
        {auth.user && (
          <>
            {' '}
            We sent a link to <strong>{auth.user.email}</strong>.
          </>
        )}
      </p>
      <div className="mt-5 flex items-center gap-4 text-sm">
        <ResendButton className="rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60" />
        <button type="button" onClick={() => setOpen(false)} className="font-medium text-slate-600 hover:text-ink">
          Close
        </button>
      </div>
    </Dialog>
  )
}
