import { useEffect, useState, type FormEvent } from 'react'
import { Dialog } from '../../components/dialog'
import { Field, FormError, SubmitButton } from '../../components/form'
import { setStepUpHandler } from '../../lib/api'
import { useVerifyStepUp, type SecondFactor } from './api'

/**
 * Opens when a sensitive action needs a fresh second factor. Resolves the
 * pending request once the code is accepted, so the action goes through.
 */
export function StepUpHost() {
  const [pending, setPending] = useState<{ resolve: (ok: boolean) => void } | null>(null)

  useEffect(() => {
    setStepUpHandler(() => new Promise<boolean>((resolve) => setPending({ resolve })))
    return () => setStepUpHandler(null)
  }, [])

  if (!pending) return null
  return (
    <StepUpDialog
      onDone={(ok) => {
        pending.resolve(ok)
        setPending(null)
      }}
    />
  )
}

function StepUpDialog({ onDone }: { onDone: (ok: boolean) => void }) {
  const verify = useVerifyStepUp()
  const [useRecovery, setUseRecovery] = useState(false)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const input: SecondFactor = useRecovery
      ? { recoveryCode: String(form.get('code')) }
      : { code: String(form.get('code')) }
    verify.mutate(input, { onSuccess: () => onDone(true) })
  }

  return (
    <Dialog title="Confirm it's you" onClose={() => onDone(false)}>
      <form onSubmit={onSubmit} className="space-y-4">
        <p className="text-sm text-slate-700">
          {useRecovery
            ? 'Enter one of your recovery codes. It works once.'
            : 'Enter the 6-digit code from your authenticator app to continue.'}
        </p>
        <Field label={useRecovery ? 'Recovery code' : 'Code'} name="code" inputMode={useRecovery ? 'text' : 'numeric'} autoComplete="one-time-code" required />
        <FormError error={verify.error} />
        <div className="flex items-center justify-between gap-4">
          <button type="button" onClick={() => setUseRecovery((v) => !v)} className="text-sm font-medium text-brand-700">
            {useRecovery ? 'Use an authenticator code' : 'Use a recovery code'}
          </button>
          <SubmitButton pending={verify.isPending}>Confirm</SubmitButton>
        </div>
      </form>
    </Dialog>
  )
}
