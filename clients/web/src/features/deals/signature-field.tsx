import { useId } from 'react'
import type { SigningState } from './signing'

/** The consent to electronic records, then the typed name recorded as a signature. */
export function SignatureFields({ signing, label = 'Type your full name to sign' }: { signing: SigningState; label?: string }) {
  const nameId = useId()
  const consentId = useId()
  const { consent } = signing
  return (
    <div className="space-y-3">
      {consent.isError ? (
        <p role="alert" className="text-sm text-red-700">
          Couldn’t load the electronic signature consent, so you can’t sign yet.{' '}
          <button type="button" onClick={() => void consent.refetch()} className="font-semibold underline">Try again</button>
        </p>
      ) : consent.data ? (
        <div className="flex items-start gap-3">
          <input id={consentId} type="checkbox" required checked={signing.consented}
            onChange={(e) => signing.setConsented(e.target.checked)} className="mt-1 size-4 shrink-0 accent-brand-600" />
          <label htmlFor={consentId} className="text-sm text-slate-700">{consent.data.text}</label>
        </div>
      ) : (
        <p className="text-sm text-slate-500 animate-loading">Loading the consent…</p>
      )}
      <div>
        <label htmlFor={nameId} className="text-sm font-medium text-slate-700">{label}</label>
        <input
          id={nameId}
          value={signing.name}
          required
          maxLength={120}
          autoComplete="name"
          onChange={(e) => signing.setName(e.target.value)}
          className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
        />
      </div>
    </div>
  )
}
