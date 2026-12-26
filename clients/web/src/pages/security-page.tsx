import { useState, type FormEvent } from 'react'
import { Field, FormError, SubmitButton } from '../components/form'
import { BlockedList } from '../features/blocks/blocked-list'
import { useAuth } from '../features/auth/auth-context'
import {
  useConfirmMfaSetup,
  useDisableMfa,
  useMfaStatus,
  useRegenerateRecoveryCodes,
  useStartMfaSetup,
  type MfaSetup,
  type SecondFactor,
} from '../features/security/api'
import { copyText } from '../lib/clipboard'
import { longDateTime } from '../lib/format'

/** Settings → Security: turn two-factor on or off, manage recovery codes, and see who you blocked. */
export function SecurityPage() {
  const status = useMfaStatus()
  const [codes, setCodes] = useState<string[] | null>(null)

  if (status.isPending) return <Shell><p className="text-slate-600">Loading…</p></Shell>
  if (status.error) return <Shell><FormError error={status.error} /></Shell>
  const s = status.data

  return (
    <Shell>
      {s.adminMustEnableMfa && (
        <p role="alert" className="mt-4 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
          Staff accounts must turn on two-factor authentication before they can use the admin portal.
        </p>
      )}
      {codes && <RecoveryCodes codes={codes} onDone={() => setCodes(null)} />}
      {!codes && !s.enabled && <EnableTwoFactor onCodes={setCodes} />}
      {!codes && s.enabled && (
        <section className="mt-8 space-y-6">
          <div className="rounded-xl border border-slate-200 p-5">
            <p className="font-semibold text-ink">Two-factor is on</p>
            <p className="mt-1 text-sm text-slate-600">
              Since {s.enabledAt ? longDateTime(s.enabledAt) : 'setup'}. You have {s.recoveryCodesLeft} recovery{' '}
              {s.recoveryCodesLeft === 1 ? 'code' : 'codes'} left.
            </p>
          </div>
          <RegenerateCodes onCodes={setCodes} />
          <DisableTwoFactor />
        </section>
      )}
    </Shell>
  )
}

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-2xl px-6 py-12">
      <h1 className="text-3xl font-bold">Security</h1>
      <p className="mt-2 text-slate-600">Add a second step to sign-in with an authenticator app.</p>
      {children}
      <BlockedList />
    </div>
  )
}

function EnableTwoFactor({ onCodes }: { onCodes: (codes: string[]) => void }) {
  const start = useStartMfaSetup()
  const confirm = useConfirmMfaSetup()
  const auth = useAuth()
  const emailVerified = auth.status === 'authenticated' && auth.user.emailVerified
  const [setup, setSetup] = useState<MfaSetup | null>(null)

  function onStart(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const password = String(new FormData(e.currentTarget).get('password'))
    start.mutate({ password }, { onSuccess: setSetup })
  }

  if (!emailVerified) {
    return (
      <section className="mt-8 space-y-3">
        <p className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
          Confirm your email before turning on two-factor authentication.
        </p>
        <button type="button" disabled className="rounded-lg bg-ink px-4 py-2 font-semibold text-white opacity-60">
          Turn on two-factor
        </button>
      </section>
    )
  }

  if (!setup) {
    return (
      <form onSubmit={onStart} className="mt-8 max-w-sm space-y-4">
        <Field label="Password" name="password" type="password" autoComplete="current-password" required />
        <FormError error={start.error} />
        <SubmitButton pending={start.isPending}>Turn on two-factor</SubmitButton>
      </form>
    )
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const code = String(new FormData(e.currentTarget).get('code'))
    confirm.mutate({ code }, { onSuccess: (res) => onCodes(res.recoveryCodes) })
  }

  return (
    <section className="mt-8 space-y-5">
      <ol className="list-decimal space-y-2 pl-5 text-sm text-slate-700">
        <li>Scan this code with your authenticator app (Google Authenticator, 1Password, Authy and similar).</li>
        <li>Enter the 6-digit code it shows to confirm.</li>
        <li>Save the recovery codes we show next. They're the only way in if you lose your phone.</li>
      </ol>
      <div className="flex flex-wrap items-start gap-6">
        <img src={`data:image/png;base64,${setup.qrPngBase64}`} alt="QR code for your authenticator app" width={220} height={220} className="rounded-lg border border-slate-200" />
        <div className="min-w-0 flex-1 space-y-2 text-sm">
          <p className="text-slate-600">Can't scan it? Enter this key:</p>
          <p className="break-all rounded bg-slate-100 px-3 py-2 font-mono">{setup.secret}</p>
        </div>
      </div>
      <form onSubmit={onSubmit} className="space-y-4">
        <Field label="Code from your app" name="code" inputMode="numeric" autoComplete="one-time-code" required />
        <FormError error={confirm.error} />
        <SubmitButton pending={confirm.isPending}>Confirm and turn on</SubmitButton>
      </form>
    </section>
  )
}

/** The recovery codes are shown once. Copy or download them before leaving.*/
export function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const [copied, setCopied] = useState<boolean | null>(null)
  const text = codes.join('\n')
  function download() {
    const url = URL.createObjectURL(new Blob([`Product Exit recovery codes\n\n${text}\n`], { type: 'text/plain' }))
    const a = document.createElement('a')
    a.href = url
    a.download = 'productexit-recovery-codes.txt'
    a.click()
    URL.revokeObjectURL(url)
  }
  return (
    <section aria-label="Recovery codes" className="mt-8 space-y-4 rounded-xl border border-amber-300 bg-amber-50 p-5">
      <h2 className="text-lg font-bold text-amber-950">Save your recovery codes</h2>
      <p className="text-sm text-amber-900">
        Each code works once if you lose access to your authenticator app. We won't show them again.
      </p>
      <ul className="grid grid-cols-2 gap-2 font-mono text-sm">
        {codes.map((c) => (
          <li key={c} className="rounded bg-white px-3 py-1.5">
            {c}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-3 text-sm">
        <button
          type="button"
          onClick={() => {
            void copyText(text).then(setCopied)
          }}
          className="rounded-lg border border-amber-400 bg-white px-3 py-1.5 font-semibold hover:bg-amber-100"
        >
          {copied ? 'Copied' : 'Copy'}
        </button>
        <button type="button" onClick={download} className="rounded-lg border border-amber-400 bg-white px-3 py-1.5 font-semibold hover:bg-amber-100">
          Download
        </button>
        <button type="button" onClick={onDone} className="ml-auto rounded-lg bg-ink px-4 py-1.5 font-semibold text-white hover:bg-ink-soft">
          I've saved them
        </button>
      </div>
      {copied === false && <p role="alert" className="text-sm text-red-800">We couldn’t copy the codes. Download them, or select and copy them yourself.</p>}
    </section>
  )
}

/** A code from the app, or a recovery code, for actions that need one. */
function SecondFactorFields() {
  const [useRecovery, setUseRecovery] = useState(false)
  return (
    <>
      <Field label={useRecovery ? 'Recovery code' : 'Code from your app'} name={useRecovery ? 'recoveryCode' : 'code'} autoComplete="one-time-code" required />
      <button type="button" onClick={() => setUseRecovery((v) => !v)} className="text-sm font-medium text-brand-700">
        {useRecovery ? 'Use an authenticator code' : 'Use a recovery code'}
      </button>
    </>
  )
}

function readSecondFactor(form: FormData): SecondFactor {
  const recovery = form.get('recoveryCode')
  return recovery ? { recoveryCode: String(recovery) } : { code: String(form.get('code')) }
}

function RegenerateCodes({ onCodes }: { onCodes: (codes: string[]) => void }) {
  const regen = useRegenerateRecoveryCodes()
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    regen.mutate(readSecondFactor(new FormData(e.currentTarget)), { onSuccess: (r) => onCodes(r.recoveryCodes) })
  }
  return (
    <form onSubmit={onSubmit} className="space-y-3 rounded-xl border border-slate-200 p-5">
      <h2 className="font-semibold">Replace recovery codes</h2>
      <p className="text-sm text-slate-600">This makes new codes and voids the ones you have.</p>
      <SecondFactorFields />
      <FormError error={regen.error} />
      <SubmitButton pending={regen.isPending}>Make new recovery codes</SubmitButton>
    </form>
  )
}

function DisableTwoFactor() {
  const disable = useDisableMfa()
  const [done, setDone] = useState(false)
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    disable.mutate(readSecondFactor(new FormData(e.currentTarget)), { onSuccess: () => setDone(true) })
  }
  if (done) return <p role="status" className="text-sm text-slate-700">Two-factor is off.</p>
  return (
    <form onSubmit={onSubmit} className="space-y-3 rounded-xl border border-red-200 p-5">
      <h2 className="font-semibold text-red-800">Turn off two-factor</h2>
      <p className="text-sm text-slate-600">Sign-in will need only your password again.</p>
      <SecondFactorFields />
      <FormError error={disable.error} />
      <SubmitButton pending={disable.isPending}>Turn off two-factor</SubmitButton>
    </form>
  )
}
