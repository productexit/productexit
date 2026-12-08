import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Field, FormError, SubmitButton } from '../components/form'
import { ApiError } from '../lib/api'
import { useSignup } from '../features/auth/api'
import { residenceCountries } from '../features/auth/countries'
import { useLegalList } from '../features/legal/api'
import { captureReferralCode, clearReferralCode, referralParam } from '../features/referrals/referral-code'
import { useTurnstileSiteKey } from '../features/platform/api'
import { Turnstile } from '../features/security/turnstile'

export function SignupPage() {
  const signup = useSignup()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  // A referral link lands here as ?referral=<code>. Keep it for this tab (a
  // detour through /login comes back without the query) and send it with signup.
  const [referralCode] = useState(() => captureReferralCode(params))
  // After signup, go where the visitor was headed: only a path on this site.
  const next = params.get('next')
  const after = next && next.startsWith('/') && !next.startsWith('//') ? next : '/profile'
  const legal = useLegalList()
  const [agreed, setAgreed] = useState(false)
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const siteKey = useTurnstileSiteKey()
  const terms = legal.data?.find((d) => d.kind === 'terms')

  useEffect(() => {
    if (!params.has(referralParam)) return
    const rest = new URLSearchParams(params)
    rest.delete(referralParam)
    setParams(rest, { replace: true })
  }, [params, setParams])
  const privacy = legal.data?.find((d) => d.kind === 'privacy')

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!terms || !privacy) return
    const form = new FormData(e.currentTarget)
    const country = String(form.get('country') ?? '')
    const eligibilityAttested = form.get('eligibility') === 'on'
    if (!country || !eligibilityAttested) return
    signup.mutate(
      {
        displayName: String(form.get('displayName')),
        email: String(form.get('email')),
        password: String(form.get('password')),
        acceptedTermsVersion: terms.version,
        acceptedPrivacyVersion: privacy.version,
        country,
        eligibilityAttested,
        ...(turnstileToken ? { turnstileToken } : {}),
        ...(referralCode ? { referralCode } : {}),
      },
      {
        onSuccess: () => {
          clearReferralCode()
          navigate(after, { replace: true })
        },
        onError: (err) => {
          // New terms took effect while the form was open: load the versions
          // now in force and ask for agreement again.
          if (err instanceof ApiError && err.code === 'TERMS_NOT_ACCEPTED') {
            setAgreed(false)
            void queryClient.invalidateQueries({ queryKey: ['legal', 'list'] })
          }
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Create your account</h1>
      <p className="mt-2 text-slate-600">One account for buying and selling.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Display name" name="displayName" autoComplete="nickname" maxLength={80} required />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <div>
          <Field label="Password" name="password" type="password" autoComplete="new-password" minLength={12} required aria-describedby="signup-password-hint" />
          <p id="signup-password-hint" className="mt-1 text-sm text-slate-500">At least 12 characters.</p>
        </div>
        <label className="block text-sm font-medium text-slate-700">
          Country of residence
          <select
            name="country"
            required
            defaultValue=""
            autoComplete="country"
            className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          >
            <option value="" disabled>Select a country</option>
            {residenceCountries.map((c) => (
              <option key={c.code} value={c.code}>{c.name}</option>
            ))}
          </select>
        </label>
        <label className="flex items-start gap-2 text-sm text-slate-700">
          <input type="checkbox" name="eligibility" className="mt-1" required />
          <span>I confirm that I am at least 18 years old and eligible to use Product Exit.</span>
        </label>
        <label className="flex items-start gap-2 text-sm text-slate-700">
          <input type="checkbox" className="mt-1" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} required />
          <span>
            I agree to the{' '}
            <Link to="/legal/terms" target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">Terms</Link> and{' '}
            <Link to="/legal/privacy" target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">Privacy Policy</Link>
          </span>
        </label>
        <Turnstile key={turnstileKey} action="signup" onToken={setTurnstileToken} />
        <FormError error={signup.error} />
        <SubmitButton pending={signup.isPending || !terms || !privacy} disabled={siteKey !== '' && turnstileToken === ''}>Create account</SubmitButton>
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
