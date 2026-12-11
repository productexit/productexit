import { useId, useState, type FormEvent } from 'react'
import { useCheckDomain, useStartDomainCheck } from './api'
import type { DomainChallenge, DomainMethod, StudioProduct } from './schemas'

const inputClass =
  'w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function hostname(website: string | null): string {
  if (!website) return ''
  try {
    return new URL(website).hostname.replace(/^www\./, '')
  } catch {
    return ''
  }
}

function RecordRow({ label, value }: { label: string; value: string }) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">
        {label}
      </label>
      <input
        id={id}
        readOnly
        value={value}
        onFocus={(e) => e.currentTarget.select()}
        className={`${inputClass} mt-1 font-mono`}
      />
    </div>
  )
}

type MethodCopy = {
  label: string
  detail: string
  instructions: string
  check: string
  checking: string
  finished: string
  /** What the check reads, and where. */
  looksFor: string
  where: (c: DomainChallenge) => string
}

const METHODS: Record<DomainMethod, MethodCopy> = {
  dns: {
    label: 'DNS record',
    detail: 'Add a TXT record where you manage the domain.',
    instructions: 'Add this TXT record at your DNS host, then check it. Changes can take a few minutes.',
    check: 'Check DNS',
    checking: 'Checking DNS…',
    finished: 'DNS lookup finished',
    looksFor: 'TXT records at',
    where: (c) => c.recordHost,
  },
  meta: {
    label: 'Meta tag',
    detail: "Add a tag to your home page's HTML. Use this if you can't change the DNS.",
    instructions:
      "Add this tag inside the <head> of your home page, publish it, then check it. It must be in the page's own HTML: a tag added later by JavaScript or a tag manager won't be found.",
    check: 'Check site',
    checking: 'Checking site…',
    finished: 'Site check finished',
    looksFor: 'the meta tag at',
    where: (c) => `https://${c.domain}/`,
  },
}
const METHOD_ORDER: DomainMethod[] = ['dns', 'meta']

type Lookup = { method: DomainMethod; where: string; domain: string; phase: 'checking' | 'matched' | 'failed' }

/** Ask for a domain, show the TXT record or meta tag, and check it. The lookup result stays on screen. */
export function DomainVerify({
  product,
  onDone,
  onLookupStart,
}: {
  product: StudioProduct
  onDone: () => void
  onLookupStart: () => void
}) {
  const challenge = product.domainChallenge
  const start = useStartDomainCheck(product.id)
  const check = useCheckDomain(product.id)
  const [domain, setDomain] = useState(challenge?.domain ?? hostname(product.websiteUrl))
  const [replacing, setReplacing] = useState(false)
  const [lookup, setLookup] = useState<Lookup | null>(null)
  const [method, setMethod] = useState<DomainMethod>('dns')
  const domainId = useId()
  const methodName = useId()
  const error = start.error ?? check.error

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setLookup(null)
    start.mutate(domain.trim(), { onSuccess: () => setReplacing(false) })
  }

  const checking = lookup?.phase === 'checking' || check.isPending

  function chooseMethod(next: DomainMethod) {
    setMethod(next)
    // The last result was about the other method.
    setLookup(null)
    check.reset()
  }

  function onCheck() {
    if (!challenge) return
    onLookupStart()
    const next = { method, where: METHODS[method].where(challenge), domain: challenge.domain, phase: 'checking' as const }
    setLookup(next)
    check.mutate(method, {
      onSuccess: () => setLookup({ ...next, phase: 'matched' }),
      onError: () => setLookup({ ...next, phase: 'failed' }),
    })
  }

  if (lookup?.phase === 'matched') {
    return (
      <div className="mt-3 space-y-3 rounded-xl border border-brand-200 bg-brand-50 p-4" role="status">
        <p className="font-semibold">{METHODS[lookup.method].finished}</p>
        <p className="text-sm text-slate-700">
          Product Exit looked for {METHODS[lookup.method].looksFor} <span className="font-mono">{lookup.where}</span> and found a match. {lookup.domain} is verified.
        </p>
        <button type="button" onClick={onDone} className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft">
          Close
        </button>
      </div>
    )
  }

  if (!challenge || replacing) {
    if (lookup?.phase === 'checking') {
      return (
        <div className="mt-3 rounded-xl bg-slate-50 p-4" role="status">
          <p className="text-sm text-slate-700">
            Looking for {METHODS[lookup.method].looksFor} <span className="font-mono">{lookup.where}</span>…
          </p>
        </div>
      )
    }
    return (
      <div className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4">
        <form onSubmit={onSubmit} className="space-y-3">
          <p className="text-sm text-slate-600">
            Prove you control the domain. Next, choose between adding a DNS record and adding a tag to your home page.
          </p>
          <div>
            <label htmlFor={domainId} className="text-sm font-medium text-slate-700">
              Domain
            </label>
            <input
              id={domainId}
              required
              value={domain}
              onChange={(e) => setDomain(e.target.value)}
              placeholder="example.com"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
              className={`${inputClass} mt-1`}
            />
          </div>
          {error && (
            <p role="alert" className="text-sm text-red-700">
              {error.message}
            </p>
          )}
          <div className="flex gap-2">
            <button
              type="submit"
              disabled={start.isPending}
              className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
            >
              {start.isPending ? 'Getting code…' : 'Continue'}
            </button>
            <button
              type="button"
              onClick={() => (challenge ? setReplacing(false) : onDone())}
              className="rounded-lg px-4 py-2 text-sm font-semibold text-slate-600 hover:text-ink"
            >
              Cancel
            </button>
          </div>
        </form>
      </div>
    )
  }

  return (
    <div className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4">
      <fieldset disabled={checking}>
        <legend className="text-sm font-medium text-slate-700">How do you want to verify {challenge.domain}?</legend>
        <div className="mt-2 grid gap-2 sm:grid-cols-2">
          {METHOD_ORDER.map((m) => (
            <div key={m} className={`flex gap-3 rounded-lg border bg-white p-3 ${method === m ? 'border-brand-600' : 'border-slate-300'}`}>
              <input
                id={`${methodName}-${m}`}
                type="radio"
                name={methodName}
                value={m}
                checked={method === m}
                onChange={() => chooseMethod(m)}
                className="mt-1"
              />
              <label htmlFor={`${methodName}-${m}`} className="cursor-pointer">
                <span className="block text-sm font-semibold text-ink">{METHODS[m].label}</span>
                <span className="block text-sm text-slate-600">{METHODS[m].detail}</span>
              </label>
            </div>
          ))}
        </div>
      </fieldset>
      <p className="text-sm text-slate-600">{METHODS[method].instructions}</p>
      {method === 'dns' ? (
        <>
          <RecordRow label="Host" value={challenge.recordHost} />
          <RecordRow label="Type" value={challenge.recordType} />
          <RecordRow label="Value" value={challenge.recordValue} />
        </>
      ) : (
        <RecordRow label="Tag" value={challenge.metaTag} />
      )}
      <p className="text-sm text-slate-500">
        Use this value before {new Date(challenge.expiresAt).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}.
      </p>
      {lookup?.phase === 'checking' && (
        <p role="status" className="text-sm text-slate-700">
          Looking for {METHODS[lookup.method].looksFor} <span className="font-mono">{lookup.where}</span>…
        </p>
      )}
      {lookup?.phase === 'failed' && error && (
        <p role="alert" className="text-sm text-red-700">
          <span className="font-semibold">{METHODS[lookup.method].finished}. </span>
          {error.message}
        </p>
      )}
      {lookup?.phase !== 'failed' && error && (
        <p role="alert" className="text-sm text-red-700">
          {error.message}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          disabled={checking}
          onClick={onCheck}
          className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
        >
          {checking ? METHODS[method].checking : METHODS[method].check}
        </button>
        <button
          type="button"
          onClick={() => setReplacing(true)}
          className="rounded-lg px-4 py-2 text-sm font-semibold text-slate-600 hover:text-ink"
        >
          Different domain
        </button>
      </div>
    </div>
  )
}
