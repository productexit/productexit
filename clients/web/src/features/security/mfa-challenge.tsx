import { useState, type FormEvent } from 'react'
import { Field, FormError, SubmitButton } from '../../components/form'
import { useCompleteMfaLogin, type MfaChallenge } from './api'

/** The second step of a login: a code from the authenticator app, or a recovery code. */
export function MfaChallengeForm({ challenge, onDone }: { challenge: MfaChallenge; onDone: () => void }) {
  const complete = useCompleteMfaLogin()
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
    </form>
  )
}
