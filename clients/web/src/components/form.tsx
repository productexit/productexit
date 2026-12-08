import { Link } from 'react-router'
import { ApiError } from '../lib/api'
import type { InputHTMLAttributes } from 'react'

type FieldProps = InputHTMLAttributes<HTMLInputElement> & { label: string; name: string }

export function Field({ label, name, ...props }: FieldProps) {
  return (
    <label className="block text-sm font-medium text-slate-700">
      {label}
      <input
        name={name}
        className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
        {...props}
      />
    </label>
  )
}

export function FormError({ error }: { error: Error | null }) {
  if (!error) return null
  return (
    <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
      {error.message}
      {error instanceof ApiError && error.code === 'MEMBERSHIP_REQUIRED' && (
        <>
          {' '}
          <Link to="/pricing" className="font-semibold underline">See Pro</Link>
        </>
      )}
    </p>
  )
}

/**
 * While pending the button is aria-disabled, not disabled: disabling the
 * focused button would drop keyboard focus to the page, and a screen reader
 * user would lose their place before the result (or error) arrives.
 */
export function SubmitButton({ pending, disabled = false, children }: { pending: boolean; disabled?: boolean; children: string }) {
  return (
    <button
      type="submit"
      disabled={disabled}
      aria-disabled={pending || undefined}
      onClick={(e) => {
        if (pending) e.preventDefault()
      }}
      className="w-full rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60 aria-disabled:opacity-60"
    >
      {pending ? 'Please wait…' : children}
    </button>
  )
}
