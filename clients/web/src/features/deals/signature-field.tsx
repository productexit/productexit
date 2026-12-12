import { useId, useLayoutEffect, useRef } from 'react'
import type { SigningState } from './signing'

/** The consent to electronic records, then the typed name recorded as a signature. */
export function SignatureFields({ signing, label = 'Type your full name to sign' }: { signing: SigningState; label?: string }) {
  const nameId = useId()
  const consentId = useId()
  const { consent, changed = false, refused = false } = signing
  // The change clears the consent, which disables the sign button. Move focus
  // here after a refused signature, or when that button had it; someone typing
  // or reading elsewhere keeps their place.
  const noticeRef = useRef<HTMLParagraphElement>(null)
  useLayoutEffect(() => {
    const focused = document.activeElement
    if (refused || (changed && focused instanceof HTMLButtonElement && focused.disabled)) noticeRef.current?.focus()
  }, [changed, refused])
  return (
    <div className="space-y-3">
      {changed && (
        <p ref={noticeRef} tabIndex={-1} role={refused ? 'alert' : 'status'} className="rounded-lg bg-orange-50 p-3 text-sm text-orange-900">
          This document changed since you opened it. Review it again before you sign.
        </p>
      )}
      {consent.isError ? (
        <p role="alert" className="text-sm text-red-700">
          Couldn’t load the electronic signature consent, so you can’t sign yet.{' '}
          <button type="button" onClick={() => void consent.refetch()} className="font-semibold underline">Try again</button>
        </p>
      ) : consent.data ? (
        <div className="space-y-2">
          {/* The full ESIGN disclosure runs to several paragraphs, so it scrolls in its own box. */}
          {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
          <div role="region" aria-label="Consent to electronic records and signatures" tabIndex={0}
            className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-48 overflow-y-auto whitespace-pre-line rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm leading-relaxed text-slate-700">
            {consent.data.text}
          </div>
          <div className="flex items-start gap-3">
            <input id={consentId} type="checkbox" required checked={signing.consented}
              onChange={(e) => signing.setConsented(e.target.checked)} className="mt-1 size-4 shrink-0 accent-brand-600" />
            <label htmlFor={consentId} className="text-sm text-slate-700">
              I have read the consent to electronic records and signatures above, and I agree to sign electronically.
            </label>
          </div>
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
