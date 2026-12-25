import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { longDate, money, timeAgo } from '../../lib/format'
import { useStripeConnectOffered } from '../platform/api'
import { useConnectApiKeySource, useConnectStripe, useDisconnectApiKeySource, useDisconnectStripe, type ApiKeySourceKind } from './api'
import { activeSource, activeStripe } from './stripe-source'
import type { Source, StudioProduct } from './schemas'

const buttonClass =
  'press inline-flex h-9 shrink-0 items-center justify-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:border-slate-200 disabled:bg-slate-50 disabled:text-slate-400'

function syncText(s: Source): string {
  switch (s.syncStatus) {
    case 'syncing':
      return 'Syncing…'
    case 'error':
      return s.syncNote || 'The last sync failed. It will retry.'
    case 'idle':
    case '':
      return s.lastSyncedAt ? `Last synced ${timeAgo(s.lastSyncedAt)}` : 'Syncing…'
    default: {
      const exhaustive: never = s.syncStatus
      return exhaustive
    }
  }
}

/** Connect button for the checklist: Stripe read-only access, nothing is ever written. Hidden until Stripe is set up on the site. */
export function ConnectStripeButton({ product, label = 'Connect' }: { product: StudioProduct; label?: string }) {
  const connect = useConnectStripe(product.id)
  const offered = useStripeConnectOffered()
  if (!offered || activeStripe(product)) return null
  return (
    <span className="flex shrink-0 flex-col items-end gap-1">
      <button type="button" className={buttonClass} disabled={connect.isPending} onClick={() => connect.mutate()}>
        {connect.isPending ? 'Opening…' : label}
      </button>
      {connect.error && (
        <span role="alert" className="max-w-56 text-right text-xs text-red-700">
          {connect.error.message}
        </span>
      )}
    </span>
  )
}

/** What happened when the seller came back from Stripe (?stripe=…). */
function ConnectOutcome({ productId }: { productId: string }) {
  const [params, setParams] = useSearchParams()
  const outcome = params.get('stripe')
  if (!outcome) return null
  const dismiss = () => {
    const next = new URLSearchParams(params)
    next.delete('stripe')
    setParams(next, { replace: true })
  }
  const messages: Record<string, { text: string; tone: 'ok' | 'bad' }> = {
    connected: { text: 'Stripe is connected. Your first import runs within a few minutes.', tone: 'ok' },
    declined: { text: 'You didn’t approve the connection, so nothing was linked.', tone: 'bad' },
    already_linked: { text: 'That Stripe account is already connected to another product.', tone: 'bad' },
    error: { text: 'We couldn’t finish connecting Stripe. Try again.', tone: 'bad' },
  }
  const m = messages[outcome]
  if (!m) return null
  return (
    <div
      role={m.tone === 'bad' ? 'alert' : 'status'}
      data-product={productId}
      className={`mt-4 flex items-start justify-between gap-3 rounded-lg p-3 text-sm ${m.tone === 'ok' ? 'bg-brand-50 text-brand-800' : 'bg-red-50 text-red-700'}`}
    >
      <p>{m.text}</p>
      <button type="button" onClick={dismiss} className="shrink-0 font-semibold underline">
        Dismiss
      </button>
    </div>
  )
}

/** Stripe's row in "Connected sources": connect, sync state, disconnect, and the MRR warning. */
export function StripeSourceRow({ product }: { product: StudioProduct }) {
  const disconnect = useDisconnectStripe(product.id)
  const connect = useConnectStripe(product.id)
  const offered = useStripeConnectOffered()
  const live = activeStripe(product)
  const past = product.sources.find((s) => s.kind === 'stripe' && s.disconnectedAt !== null)
  const stats = product.stats
  const currency = product.listing?.currency ?? 'USD'
  // Not set up on the site: only a seller who already connected needs the row.
  if (!offered && !live && !past) return null

  return (
    <li>
      <div className="flex items-center gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-sm font-semibold" aria-hidden="true">
          S
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-medium">Stripe</p>
          <p className="truncate text-sm text-slate-500">
            {live ? (live.externalRef.startsWith('acct_') ? `${live.externalRef} · ${syncText(live)}` : live.externalRef) : past?.disconnectedAt ? `Disconnected ${longDate(past.disconnectedAt)}` : 'Read-only access. Nothing is ever written to your account.'}
          </p>
        </div>
        {live ? (
          <button
            type="button"
            className={buttonClass}
            disabled={disconnect.isPending}
            onClick={() => {
              if (window.confirm('Disconnect Stripe? Buyers will no longer see verified revenue. Past months stay on the listing, marked as no longer verified.')) disconnect.mutate()
            }}
          >
            {disconnect.isPending ? 'Disconnecting…' : 'Disconnect'}
          </button>
        ) : offered ? (
          <button type="button" className={buttonClass} disabled={connect.isPending} onClick={() => connect.mutate()}>
            {connect.isPending ? 'Opening…' : past ? 'Reconnect' : 'Connect'}
          </button>
        ) : null}
      </div>
      {live?.syncStatus === 'error' && live.syncNote && (
        <p role="alert" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
          {live.syncNote}
        </p>
      )}
      {live?.syncStatus === 'idle' && live.syncNote && <p className="mt-2 text-sm text-slate-600">{live.syncNote}</p>}
      {live?.promptDisconnect && (
        <p role="note" className="mt-2 rounded-lg bg-brand-50 p-2.5 text-sm text-brand-800">
          This product sold. Disconnect Stripe when the handover is done: the buyer never receives your access, and the connection stays until you remove it.
        </p>
      )}
      {stats.discrepancy && (
        <p role="alert" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
          The MRR you entered ({money(stats.discrepancy.selfReportedMrrCents, currency)}) differs from Stripe’s ({money(stats.discrepancy.connectorMrrCents, currency)}) by{' '}
          {Math.round(stats.discrepancy.diffBps / 100)}%. Buyers see Stripe’s figure, and a large gap can trigger a review.
        </p>
      )}
      {(connect.error ?? disconnect.error) && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {(connect.error ?? disconnect.error)?.message}
        </p>
      )}
      <ConnectOutcome productId={product.id} />
    </li>
  )
}

const apiKeyProviders: Record<ApiKeySourceKind, { name: string; code: string; hint: string }> = {
  paddle: { name: 'Paddle', code: 'PD', hint: 'Paddle > Developer tools > Authentication: create a key with read access only (subscriptions, transactions, adjustments).' },
  lemon_squeezy: { name: 'Lemon Squeezy', code: 'LS', hint: 'Lemon Squeezy > Settings > API: create a key. It is read-only for what we use; we never write.' },
  dodo_payments: {
    name: 'Dodo Payments',
    code: 'DP',
    hint: 'Dodo Payments > Developer > API Keys: create a key with Read access to Subscriptions, Payments, Refunds and Discounts only. We never write.',
  },
}

/** Paddle's, Lemon Squeezy's or Dodo Payments' row in "Connected sources": paste a read-only API key, sync state, disconnect. */
export function ApiKeySourceRow({ product, kind }: { product: StudioProduct; kind: ApiKeySourceKind }) {
  const { name, code, hint } = apiKeyProviders[kind]
  const connect = useConnectApiKeySource(product.id, kind)
  const disconnect = useDisconnectApiKeySource(product.id, kind)
  const [open, setOpen] = useState(false)
  const [key, setKey] = useState('')
  const live = activeSource(product, kind)
  const past = product.sources.find((s) => s.kind === kind && s.disconnectedAt !== null)
  const inputId = `${kind}-api-key`

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    connect.mutate(key.trim(), {
      onSuccess: () => {
        setKey('') // the key is never kept in the page once it has been sent
        setOpen(false)
      },
    })
  }

  return (
    <li>
      <div className="flex items-center gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-sm font-semibold" aria-hidden="true">
          {code}
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-medium">{name}</p>
          <p className="truncate text-sm text-slate-500">
            {live ? `Read-only API key · ${syncText(live)}` : past?.disconnectedAt ? `Disconnected ${longDate(past.disconnectedAt)}` : 'Read-only API key. Nothing is ever written to your account.'}
          </p>
        </div>
        {live ? (
          <button
            type="button"
            className={buttonClass}
            disabled={disconnect.isPending}
            onClick={() => {
              if (window.confirm(`Disconnect ${name}? We delete your key. Buyers will no longer see verified revenue, and past months stay marked as no longer verified. Also delete the key in ${name}.`)) disconnect.mutate(undefined)
            }}
          >
            {disconnect.isPending ? 'Disconnecting…' : 'Disconnect'}
          </button>
        ) : (
          <button type="button" className={buttonClass} aria-expanded={open} onClick={() => setOpen(!open)}>
            {past ? `Reconnect ${name}` : `Connect ${name}`}
          </button>
        )}
      </div>
      {open && !live && (
        <form onSubmit={submit} className="mt-3 space-y-2">
          <label htmlFor={inputId} className="block text-sm font-medium">
            {name} API key
          </label>
          <input
            id={inputId}
            type="password"
            autoComplete="off"
            spellCheck={false}
            required
            value={key}
            onChange={(e) => setKey(e.target.value)}
            className="h-10 w-full rounded-lg border border-slate-300 px-3 text-sm"
          />
          <p className="text-sm text-slate-500">{hint} We encrypt it and only ever read.</p>
          <button type="submit" className={buttonClass} disabled={connect.isPending || key.trim() === ''}>
            {connect.isPending ? 'Checking…' : 'Save key'}
          </button>
        </form>
      )}
      {live?.syncStatus === 'error' && live.syncNote && (
        <p role="alert" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
          {live.syncNote}
        </p>
      )}
      {live?.syncStatus === 'idle' && live.syncNote && <p className="mt-2 text-sm text-slate-600">{live.syncNote}</p>}
      {live?.promptDisconnect && (
        <p role="note" className="mt-2 rounded-lg bg-brand-50 p-2.5 text-sm text-brand-800">
          This product sold. Disconnect {name} when the handover is done: the buyer never receives your key.
        </p>
      )}
      {(connect.error ?? disconnect.error) && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {(connect.error ?? disconnect.error)?.message}
        </p>
      )}
    </li>
  )
}
