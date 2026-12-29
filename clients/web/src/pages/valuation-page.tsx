import { useEffect, useId, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { categories, categoryLabel } from '../features/marketplace/labels'
import { useTurnstileSiteKey } from '../features/platform/api'
import { Turnstile } from '../features/security/turnstile'
import { useCalculateValuation, useEmailValuationReport } from '../features/valuation/api'
import { savePrefill } from '../features/valuation/prefill'
import type { ValuationInputs, ValuationResult } from '../features/valuation/schemas'
import { moneyTextToCents } from '../lib/format'
import { FactList } from '../components/fact-list'
import { valuationCaveat, valuationExample, valuationFactors, valuationMethod } from '../lib/page-copy'

const inputClass =
  'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

type Draft = {
  ttm: string
  mrr: string
  growth: string
  churn: string
  margin: string
  ageMonths: string
  ownerHours: string
  topCustomer: string
  category: string
  verified: boolean
}

const blank: Draft = {
  ttm: '',
  mrr: '',
  growth: '',
  churn: '',
  margin: '',
  ageMonths: '',
  ownerHours: '',
  topCustomer: '',
  category: '',
  verified: false,
}

/** A percentage that may be negative ("-12.5", "30%") as basis points. */
function signedPercentToBps(text: string): number | null {
  const t = text.replace(/[%\s]/g, '')
  if (!/^-?\d+(\.\d{1,2})?$/.test(t)) return null
  return Math.round(Number(t) * 100)
}

function wholeNumber(text: string): number | null {
  return /^\d{1,6}$/.test(text.trim()) ? Number(text) : null
}

/** Turn what was typed into API inputs, or say which field is wrong. */
function toInputs(d: Draft): { ok: true; inputs: ValuationInputs } | { ok: false; error: string } {
  const mrr = d.mrr.trim() === '' ? 0 : moneyTextToCents(d.mrr)
  const ttm = d.ttm.trim() === '' ? 0 : moneyTextToCents(d.ttm)
  if (mrr === null) return { ok: false, error: 'Monthly recurring revenue isn’t a valid amount.' }
  if (ttm === null) return { ok: false, error: 'Trailing 12-month revenue isn’t a valid amount.' }
  if (mrr === 0 && ttm === 0) return { ok: false, error: 'Enter your monthly recurring revenue or your trailing 12-month revenue.' }
  const growth = d.growth.trim() === '' ? 0 : signedPercentToBps(d.growth)
  const churn = signedPercentToBps(d.churn)
  const margin = signedPercentToBps(d.margin)
  const top = signedPercentToBps(d.topCustomer)
  const age = wholeNumber(d.ageMonths)
  const hours = wholeNumber(d.ownerHours)
  if (growth === null) return { ok: false, error: '12-month growth isn’t a valid percentage.' }
  if (churn === null || churn < 0 || churn > 10_000) return { ok: false, error: 'Monthly churn must be between 0% and 100%.' }
  if (margin === null || margin > 10_000) return { ok: false, error: 'Profit margin must be a percentage of at most 100%.' }
  if (top === null || top < 0 || top > 10_000) return { ok: false, error: 'Largest customer’s share must be between 0% and 100%.' }
  if (age === null || age > 1200) return { ok: false, error: 'Business age must be a number of months.' }
  if (hours === null || hours > 168) return { ok: false, error: 'Owner hours per week must be between 0 and 168.' }
  const category = categories.find((c) => c === d.category) ?? ''
  return {
    ok: true,
    inputs: {
      ttmRevenueCents: ttm,
      mrrCents: mrr,
      growthBps: growth,
      monthlyChurnBps: churn,
      profitMarginBps: margin,
      ageMonths: age,
      ownerHoursPerWeek: hours,
      topCustomerShareBps: top,
      category,
      revenueVerified: d.verified,
    },
  }
}

const usd = (cents: number) =>
  new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(cents / 100))

const multiple = (n: number) => `${n.toFixed(1)}×`

function Field({ label, hint, children }: { label: string; hint?: string; children: (id: string) => ReactNode }) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      {children(id)}
      {hint && <p className="mt-1 text-xs text-slate-500">{hint}</p>}
    </div>
  )
}

function Prefixed({ prefix, suffix, children }: { prefix?: string; suffix?: string; children: ReactNode }) {
  return (
    <div className="relative">
      {prefix && <span className="pointer-events-none absolute inset-y-0 left-3 mt-1 flex items-center text-slate-400">{prefix}</span>}
      {children}
      {suffix && <span className="pointer-events-none absolute inset-y-0 right-3 mt-1 flex items-center text-slate-400">{suffix}</span>}
    </div>
  )
}

function ResultCard({ result, inputs }: { result: ValuationResult; inputs: ValuationInputs }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const report = useEmailValuationReport()
  const [email, setEmail] = useState('')
  const [digest, setDigest] = useState(false)
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const siteKey = useTurnstileSiteKey()
  const emailId = useId()
  const signedIn = auth.status === 'authenticated'

  function sendReport(e: FormEvent) {
    e.preventDefault()
    report.mutate(
      { email: email.trim(), consentMarketing: false, subscribeDigest: digest, inputs, ...(turnstileToken ? { turnstileToken } : {}) },
      {
        onError: () => {
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  function listIt() {
    savePrefill(inputs)
    navigate(signedIn ? '/studio/listings/new' : '/signup?next=%2Fstudio%2Flistings%2Fnew')
  }

  return (
    <section aria-labelledby="valuation-result" className="mt-8 rounded-2xl border border-slate-200 bg-white p-7" data-testid="valuation-result">
      <h2 id="valuation-result" className="text-2xl font-bold tracking-tight">
        Estimated value
      </h2>
      <p className="font-display mt-3 text-5xl">
        {usd(result.lowCents)} <span className="text-slate-400">to</span> {usd(result.highCents)}
      </p>
      <p className="mt-2 text-slate-600">
        Middle estimate <span className="font-mono font-semibold text-ink">{usd(result.midCents)}</span>
      </p>
      <dl className="mt-5 grid gap-4 sm:grid-cols-2">
        <div className="rounded-xl bg-slate-50 p-4">
          <dt className="text-sm text-slate-600">Multiple of annual revenue</dt>
          <dd className="mt-1 font-mono text-2xl font-semibold">{multiple(result.multipleRevenue)}</dd>
        </div>
        <div className="rounded-xl bg-slate-50 p-4">
          <dt className="text-sm text-slate-600">Multiple of annual profit</dt>
          <dd className="mt-1 font-mono text-2xl font-semibold">{result.multipleProfit === null ? 'n/a' : multiple(result.multipleProfit)}</dd>
        </div>
      </dl>

      <h3 className="mt-6 font-semibold">What moved the multiple most</h3>
      {result.factors.length === 0 ? (
        <p className="mt-2 text-slate-600">Nothing stood out: your figures sit at the typical {multiple(result.baseMultiple)} for this kind of business.</p>
      ) : (
        <ul className="mt-2 space-y-1.5">
          {result.factors.map((f) => (
            <li key={f.label} className="flex items-baseline justify-between gap-4 border-b border-slate-100 pb-1.5">
              <span>{f.label}</span>
              <span className={`font-mono font-semibold ${f.delta >= 0 ? 'text-emerald-700' : 'text-red-700'}`}>
                {f.delta >= 0 ? '+' : '−'}
                {Math.abs(f.delta).toFixed(2).replace(/0$/, '')}×
              </span>
            </li>
          ))}
        </ul>
      )}
      <p className="mt-4 text-xs text-slate-500">
        Starting from a typical {multiple(result.baseMultiple)} annual revenue for the category. Model {result.version}.
      </p>

      <div className="mt-8 grid gap-6 border-t border-slate-200 pt-6 md:grid-cols-2">
        <form onSubmit={sendReport} aria-label="Email me the report">
          <h3 className="font-semibold">Get the full report by email</h3>
          {report.isSuccess ? (
            <p role="status" className="mt-3 rounded-lg bg-brand-50 p-3 text-sm text-brand-800">
              Done. The report is on its way to {email.trim()}.
              {digest && ' Unless you already get the digest, open the link in our other email to start it.'}
            </p>
          ) : (
            <>
              <label htmlFor={emailId} className="mt-3 block text-sm font-medium">
                Email
              </label>
              <input id={emailId} type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} className={inputClass} />
              <label className="mt-3 flex items-start gap-2 text-sm text-slate-700">
                <input type="checkbox" className="mt-1 accent-brand-600" checked={digest} onChange={(e) => setDigest(e.target.checked)} />
                <span>Also send me the weekly digest: new listings, recent sales and one guide every Monday. Optional.</span>
              </label>
              <Turnstile key={turnstileKey} action="valuation_report" onToken={setTurnstileToken} />
              {report.error && (
                <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700">
                  {report.error.message}
                </p>
              )}
              <button type="submit" disabled={report.isPending || (siteKey !== '' && turnstileToken === '')} className="mt-4 rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
                {report.isPending ? 'Sending…' : 'Email me the report'}
              </button>
              <p className="mt-2 text-xs text-slate-500">
                We store your figures with your email so we can send it. Calculating without this never stores anything.
              </p>
            </>
          )}
        </form>
        <div>
          <h3 className="font-semibold">Ready to see what buyers would pay?</h3>
          <p className="mt-3 text-slate-600">
            Start a listing with these figures filled in. Connect Stripe to turn them into verified revenue.
          </p>
          <button type="button" onClick={listIt} className="mt-4 rounded-lg bg-brand-600 px-5 py-2.5 font-semibold text-white hover:bg-brand-700">
            List your SaaS
          </button>
        </div>
      </div>
    </section>
  )
}

/** Public valuation calculator. No account needed; nothing is stored unless the visitor asks for the report. */
export function ValuationPage() {
  const calc = useCalculateValuation()
  const [draft, setDraft] = useState<Draft>(blank)
  const [error, setError] = useState('')
  const [shown, setShown] = useState<{ inputs: ValuationInputs; result: ValuationResult } | null>(null)
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const siteKey = useTurnstileSiteKey()
  const set = <K extends keyof Draft>(key: K, value: Draft[K]) => setDraft((prev) => ({ ...prev, [key]: value }))

  useEffect(() => {
    document.title = 'What is my SaaS worth? Free valuation calculator · Product Exit'
  }, [])

  function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    const parsed = toInputs(draft)
    if (!parsed.ok) {
      setError(parsed.error)
      return
    }
    calc.mutate(
      { ...parsed.inputs, ...(turnstileToken ? { turnstileToken } : {}) },
      {
        onSuccess: (result) => {
          setShown({ inputs: parsed.inputs, result })
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
        onError: () => {
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  const money = (id: string, v: string, onChange: (v: string) => void) => (
    <Prefixed prefix="$">
      <input id={id} inputMode="decimal" autoComplete="off" value={v} onChange={(e) => onChange(e.target.value)} className={`${inputClass} pl-7 font-mono`} />
    </Prefixed>
  )
  const percent = (id: string, v: string, onChange: (v: string) => void) => (
    <Prefixed suffix="%">
      <input id={id} inputMode="decimal" autoComplete="off" value={v} onChange={(e) => onChange(e.target.value)} className={`${inputClass} pr-8 font-mono`} />
    </Prefixed>
  )
  const plain = (id: string, v: string, onChange: (v: string) => void) => (
    <input id={id} inputMode="numeric" autoComplete="off" value={v} onChange={(e) => onChange(e.target.value.replace(/[^\d]/g, ''))} className={`${inputClass} font-mono`} />
  )

  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-5xl">What is my SaaS worth?</h1>
      <p className="mt-4 text-lg text-slate-600">
        A free estimate from a few numbers. No sign-up, and nothing is saved unless you ask for the report.
      </p>

      <form onSubmit={submit} className="mt-8 rounded-2xl border border-slate-200 bg-white p-7" aria-label="Valuation inputs">
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label="Monthly recurring revenue (MRR)">{(id) => money(id, draft.mrr, (v) => set('mrr', v))}</Field>
          <Field label="Trailing 12-month revenue" hint="Optional if you entered MRR.">
            {(id) => money(id, draft.ttm, (v) => set('ttm', v))}
          </Field>
          <Field label="12-month MRR growth" hint="Can be negative.">
            {(id) => percent(id, draft.growth, (v) => set('growth', v))}
          </Field>
          <Field label="Monthly churn" hint="Share of MRR lost to cancellations each month.">
            {(id) => percent(id, draft.churn, (v) => set('churn', v))}
          </Field>
          <Field label="Profit margin">{(id) => percent(id, draft.margin, (v) => set('margin', v))}</Field>
          <Field label="Business age (months)">{(id) => plain(id, draft.ageMonths, (v) => set('ageMonths', v))}</Field>
          <Field label="Owner hours per week">{(id) => plain(id, draft.ownerHours, (v) => set('ownerHours', v))}</Field>
          <Field label="Largest customer’s share of revenue">{(id) => percent(id, draft.topCustomer, (v) => set('topCustomer', v))}</Field>
          <Field label="Category">
            {(id) => (
              <select id={id} value={draft.category} onChange={(e) => set('category', e.target.value)} className={inputClass}>
                <option value="">Not sure</option>
                {categories.map((c) => (
                  <option key={c} value={c}>
                    {categoryLabel(c)}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <label className="flex items-center gap-3 self-end pb-2 text-[15px]">
            <input type="checkbox" className="size-[18px] accent-brand-600" checked={draft.verified} onChange={(e) => set('verified', e.target.checked)} />
            My revenue is verified at the source (Stripe)
          </label>
        </div>
        <Turnstile key={turnstileKey} action="valuation" onToken={setTurnstileToken} />
        {(error || calc.error) && (
          <p role="alert" className="mt-5 rounded-lg bg-red-50 p-3 text-sm text-red-700">
            {error || calc.error?.message}
          </p>
        )}
        <button type="submit" disabled={calc.isPending || (siteKey !== '' && turnstileToken === '')} className="mt-6 rounded-xl bg-ink px-6 py-3 text-[17px] font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {calc.isPending ? 'Calculating…' : 'Estimate my value'}
        </button>
      </form>

      {shown && <ResultCard result={shown.result} inputs={shown.inputs} />}

      <section aria-labelledby="valuation-method" className="mt-12">
        <h2 id="valuation-method" className="text-xl font-bold tracking-tight">
          How this works
        </h2>
        <p className="mt-2 leading-relaxed text-slate-600">{valuationMethod}</p>
        <h3 className="mt-6 font-bold">What moves the multiple</h3>
        <FactList facts={valuationFactors} className="mt-2 text-slate-600" />
        <h3 className="mt-6 font-bold">A worked example</h3>
        <p className="mt-2 leading-relaxed text-slate-600">{valuationExample}</p>
        <p className="mt-6 text-sm font-medium text-slate-700">{valuationCaveat}</p>
        <p className="mt-3 text-sm text-slate-600">
          Already know your price? <Link to="/signup" className="font-semibold text-brand-700">Create an account</Link> and list it.
        </p>
      </section>
    </div>
  )
}
