import { useId, useState, type FormEvent } from 'react'
import { useCheckDomain, useStartDomainCheck } from './api'
import type { StudioProduct } from './schemas'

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

type Lookup = { host: string; domain: string; phase: 'checking' | 'matched' | 'failed' }

/** Ask for a domain, show the TXT record, and check it. The lookup result stays on screen. */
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
  const domainId = useId()
  const error = start.error ?? check.error

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setLookup(null)
    start.mutate(domain.trim(), { onSuccess: () => setReplacing(false) })
  }

  function onCheck() {
    if (!challenge) return
    onLookupStart()
    const next = { host: challenge.recordHost, domain: challenge.domain, phase: 'checking' as const }
    setLookup(next)
    check.mutate(undefined, {
      onSuccess: () => setLookup({ ...next, phase: 'matched' }),
      onError: () => setLookup({ ...next, phase: 'failed' }),
    })
  }

  if (lookup?.phase === 'matched') {
    return (
      <div className="mt-3 space-y-3 rounded-xl border border-brand-200 bg-brand-50 p-4" role="status">
        <p className="font-semibold">DNS lookup finished</p>
        <p className="text-sm text-slate-700">
          Product Exit asked DNS for TXT records at <span className="font-mono">{lookup.host}</span> and found a match. {lookup.domain} is verified.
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
            Looking up TXT records at <span className="font-mono">{lookup.host}</span>…
          </p>
        </div>
      )
    }
    return (
      <div className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4">
        <form onSubmit={onSubmit} className="space-y-3">
          <p className="text-sm text-slate-600">
            Prove you control the domain. Next you get a TXT record to add at your DNS host.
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
              {start.isPending ? 'Getting record…' : 'Get TXT record'}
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
      <p className="text-sm text-slate-600">
        Add this TXT record at your DNS host, then check it. Changes can take a few minutes.
      </p>
      <RecordRow label="Host" value={challenge.recordHost} />
      <RecordRow label="Type" value={challenge.recordType} />
      <RecordRow label="Value" value={challenge.recordValue} />
      <p className="text-sm text-slate-500">
        Use this value before {new Date(challenge.expiresAt).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}.
      </p>
      {lookup?.phase === 'checking' && (
        <p role="status" className="text-sm text-slate-700">
          Looking up TXT records at <span className="font-mono">{lookup.host}</span>…
        </p>
      )}
      {lookup?.phase === 'failed' && error && (
        <p role="alert" className="text-sm text-red-700">
          <span className="font-semibold">DNS lookup finished. </span>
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
          disabled={lookup?.phase === 'checking' || check.isPending}
          onClick={onCheck}
          className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
        >
          {lookup?.phase === 'checking' || check.isPending ? 'Checking DNS…' : 'Check DNS'}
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
