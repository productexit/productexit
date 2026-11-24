import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useSignup } from '../features/auth/api'
import { useLegalList } from '../features/legal/api'

export function SignupPage() {
  const signup = useSignup()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  // After signup, go where the visitor was headed: only a path on this site.
  const next = params.get('next')
  const after = next && next.startsWith('/') && !next.startsWith('//') ? next : '/profile'
  const legal = useLegalList()
  const [agreed, setAgreed] = useState(false)
  const terms = legal.data?.find((d) => d.kind === 'terms')
  const privacy = legal.data?.find((d) => d.kind === 'privacy')

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!terms || !privacy) return
    const form = new FormData(e.currentTarget)
    signup.mutate(
      {
        displayName: String(form.get('displayName')),
        email: String(form.get('email')),
        password: String(form.get('password')),
        acceptedTermsVersion: terms.version,
        acceptedPrivacyVersion: privacy.version,
      },
      { onSuccess: () => navigate(after, { replace: true }) },
    )
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Create your account</h1>
      <p className="mt-2 text-slate-600">One account for buying and selling.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Display name" name="displayName" autoComplete="nickname" maxLength={80} required />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field label="Password" name="password" type="password" autoComplete="new-password" minLength={12} required />
        <label className="flex items-start gap-2 text-sm text-slate-700">
          <input type="checkbox" className="mt-1" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} required />
          <span>
            I agree to the{' '}
            <Link to="/legal/terms" target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">Terms</Link> and{' '}
            <Link to="/legal/privacy" target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">Privacy Policy</Link>
          </span>
        </label>
        <FormError error={signup.error} />
        <SubmitButton pending={signup.isPending || !terms || !privacy}>Create account</SubmitButton>
      </form>
      <p className="mt-6 text-sm text-slate-600">
        Already have an account?{' '}
        <Link to="/login" className="font-semibold text-brand-700">
          Log in
        </Link>
      </p>
    </div>
  )
}
