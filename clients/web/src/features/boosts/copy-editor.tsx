import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../../components/form'
import type { BoostCopyInput } from './api'
import { HEADLINE_MAX, PRIMARY_TEXT_MAX, type BoostCopy } from './schemas'

/** Characters as the server counts them (code points, not UTF-16 units). */
const charCount = (s: string) => [...s].length

function CountedField({
  label,
  value,
  max,
  multiline,
  onChange,
}: {
  label: string
  value: string
  max: number
  multiline: boolean
  onChange: (v: string) => void
}) {
  const id = useId()
  const n = charCount(value)
  const over = n > max
  const common = {
    id,
    value,
    required: true,
    'aria-describedby': `${id}-count`,
    'aria-invalid': over || undefined,
    onChange: (e: { target: { value: string } }) => onChange(e.target.value),
    className: `mt-1 block w-full rounded-md border px-3 py-2 text-slate-900 shadow-sm focus:ring-2 focus:ring-brand-100 focus:outline-none ${over ? 'border-red-500' : 'border-slate-300 focus:border-brand-600'}`,
  }
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-medium text-slate-700">{label}</label>
      {multiline ? <textarea rows={3} {...common} /> : <input type="text" {...common} />}
      <p id={`${id}-count`} className={`mt-1 text-right text-xs ${over ? 'font-semibold text-red-700' : 'text-slate-500'}`}>
        {n} of {max} characters{over && `, ${n - max} too many`}
      </p>
    </div>
  )
}

/**
 * The headline and primary text of an ad, with live counters. Plain text only:
 * the server refuses links, email addresses and phone numbers and says so.
 */
export function BoostCopyForm({
  copy,
  pending,
  error,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  copy: BoostCopy
  pending: boolean
  error: Error | null
  submitLabel: string
  onSubmit: (input: BoostCopyInput) => void
  onCancel: () => void
}) {
  const [headline, setHeadline] = useState(copy.headline)
  const [primaryText, setPrimaryText] = useState(copy.primaryText)
  const tooLong = charCount(headline) > HEADLINE_MAX || charCount(primaryText) > PRIMARY_TEXT_MAX
  const formRef = useRef<HTMLFormElement>(null)
  // The button that opened the form is gone or far away: start in the first field.
  useEffect(() => {
    formRef.current?.querySelector<HTMLElement>('input, textarea')?.focus()
  }, [])

  function submit(e: FormEvent) {
    e.preventDefault()
    if (pending || tooLong) return
    onSubmit({ headline, primaryText })
  }

  return (
    <form ref={formRef} onSubmit={submit} className="mt-4 space-y-3 rounded-xl border border-slate-200 bg-slate-50 p-4">
      <CountedField label="Headline" value={headline} max={HEADLINE_MAX} multiline={false} onChange={setHeadline} />
      <CountedField label="Primary text" value={primaryText} max={PRIMARY_TEXT_MAX} multiline onChange={setPrimaryText} />
      <p className="text-sm text-slate-600">
        Plain text only. No links, email addresses or phone numbers: the ad already links to your listing.
      </p>
      <FormError error={error} />
      <div className="flex gap-2">
        <div className="flex-1"><SubmitButton pending={pending} disabled={tooLong}>{submitLabel}</SubmitButton></div>
        <button type="button" onClick={onCancel} className="rounded-md border border-slate-300 bg-white px-4 py-2 font-semibold text-slate-700 hover:bg-slate-50">
          Cancel
        </button>
      </div>
    </form>
  )
}
