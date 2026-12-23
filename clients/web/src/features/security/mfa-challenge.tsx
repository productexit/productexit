import { useState, type FormEvent } from 'react'
import { Field, FormError, SubmitButton } from '../../components/form'
import { useCompleteMfaLogin, useResetIdentity, type MfaChallenge } from './api'

/** The second step of a login: a code from the authenticator app, or a recovery code. */
export function MfaChallengeForm({ challenge, onDone, onReset }: { challenge: MfaChallenge; onDone: () => void; onReset: () => void }) {
  const complete = useCompleteMfaLogin()
  const reset = useResetIdentity()
  const [useRecovery, setUseRecovery] = useState(false)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const value = String(form.get('code'))
    complete.mutate(
      { mfaToken: challenge.mfaToken, ...(useRecovery ? { recoveryCode: value } : { code: value }) },
      { onSuccess: onDone },
    )
  }

  function verifyIdentity() {
    if (reset.isPending) return
    reset.mutate(challenge.mfaToken, {
      onSuccess: ({ url, done }) => {
        if (done) onReset()
        else if (url) window.location.assign(url)
      },
    })
  }

  return (
    <form onSubmit={onSubmit} className="mt-8 space-y-4">
      <p className="text-sm text-slate-700">
        {useRecovery
          ? 'Enter one of your recovery codes. Each one works once.'
          : 'Enter the 6-digit code from your authenticator app.'}
      </p>
      <Field label={useRecovery ? 'Recovery code' : 'Authenticator code'} name="code" inputMode={useRecovery ? 'text' : 'numeric'} autoComplete="one-time-code" required />
      <FormError error={complete.error} />
      <div className="flex items-center justify-between gap-4">
        <button type="button" onClick={() => setUseRecovery((v) => !v)} className="text-sm font-medium text-brand-700">
          {useRecovery ? 'Use an authenticator code' : 'Use a recovery code'}
        </button>
        <SubmitButton pending={complete.isPending}>Verify and log in</SubmitButton>
      </div>
      {challenge.mfaResetPending && (
        <div className="rounded-xl border border-slate-200 p-4 text-sm text-slate-700">
          <p>Support asked for your two-factor to be reset. Check your ID with Stripe to turn it off, then log in with your password.</p>
          <button type="button" aria-disabled={reset.isPending} onClick={verifyIdentity} className="mt-2 font-semibold text-brand-700 aria-disabled:opacity-60">
            Verify your identity instead
          </button>
          {reset.data && !reset.data.done && !reset.data.url && (
            <p role="status" className="mt-2">Stripe is still checking your ID. Try again in a few minutes.</p>
          )}
          <FormError error={reset.error} />
        </div>
      )}
    </form>
  )
}
