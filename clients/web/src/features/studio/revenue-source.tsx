import { useId, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { longDate, money, timeAgo } from '../../lib/format'
import { useStripeConnectOffered } from '../platform/api'
import { useConnectApiKeySource, useConnectStripe, useDisconnectApiKeySource, useDisconnectStripe, type ApiKeySourceKind } from './api'
import { activeSource, activeStripe } from './stripe-source'
import type { Source, SourceKind, StudioProduct } from './schemas'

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

/** Connect button for the checklist: approve read-only access on Stripe's page. Only while Connect OAuth is set up on the site. */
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

/** Shown when the seller's own MRR is far from what their provider reports. */
function MrrDiscrepancy({ product, name }: { product: StudioProduct; name: string }) {
  const { discrepancy } = product.stats
  const currency = product.listing?.currency ?? 'USD'
  if (!discrepancy) return null
  return (
    <p role="alert" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
      The MRR you entered ({money(discrepancy.selfReportedMrrCents, currency)}) differs from {name}’s ({money(discrepancy.connectorMrrCents, currency)}) by{' '}
      {Math.round(discrepancy.diffBps / 100)}%. Buyers see {name}’s figure, and a large gap can trigger a review.
    </p>
  )
}

/** Stripe's row: a pasted read-only key, or Stripe's own consent page while Connect OAuth is set up on the site. */
export function StripeSourceRow({ product }: { product: StudioProduct }) {
  return useStripeConnectOffered() ? <StripeOAuthRow product={product} /> : <ApiKeySourceRow product={product} kind="stripe" />
}

/** Every payment provider a seller can link, except the kinds in `without`. */
export function RevenueSourceRows({ product, without }: { product: StudioProduct; without?: ReadonlySet<SourceKind> }) {
  return (
    <>
      {!without?.has('stripe') && <StripeSourceRow product={product} />}
      {!without?.has('paddle') && <ApiKeySourceRow product={product} kind="paddle" />}
      {!without?.has('lemon_squeezy') && <ApiKeySourceRow product={product} kind="lemon_squeezy" />}
      {!without?.has('dodo_payments') && <ApiKeySourceRow product={product} kind="dodo_payments" />}
    </>
  )
}

function StripeOAuthRow({ product }: { product: StudioProduct }) {
  const disconnect = useDisconnectStripe(product.id)
  const connect = useConnectStripe(product.id)
  const live = activeStripe(product)
  const past = product.sources.find((s) => s.kind === 'stripe' && s.disconnectedAt !== null)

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
        ) : (
          <button type="button" className={buttonClass} disabled={connect.isPending} onClick={() => connect.mutate()}>
            {connect.isPending ? 'Opening…' : past ? 'Reconnect' : 'Connect'}
          </button>
        )}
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
      <MrrDiscrepancy product={product} name="Stripe" />
      {(connect.error ?? disconnect.error) && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {(connect.error ?? disconnect.error)?.message}
        </p>
      )}
      <ConnectOutcome productId={product.id} />
    </li>
  )
}

// Stripe's own "create key" form, filled in with only the reads an import needs.
const stripeKeyUrl = `https://dashboard.stripe.com/apikeys/create?${new URLSearchParams([
  ['name', 'Product Exit (read only)'],
  ['permissions[]', 'rak_subscription_read'],
  ['permissions[]', 'rak_invoice_read'],
  ['permissions[]', 'rak_charge_read'],
]).toString()}`

const apiKeyProviders: Record<ApiKeySourceKind, { name: string; code: string; hint: ReactNode }> = {
  stripe: {
    name: 'Stripe',
    code: 'S',
    hint: (
      <>
        <a href={stripeKeyUrl} target="_blank" rel="noreferrer" className="font-semibold text-brand-700 underline">
          Create a read-only key in Stripe
        </a>
        : the name and permissions are filled in (Read on Subscriptions, Invoices, and Charges and Refunds). Click Create key, then paste it here. It starts with rk_live_.
      </>
    ),
  },
  paddle: { name: 'Paddle', code: 'PD', hint: 'Paddle > Developer tools > Authentication: create a key with read access only (subscriptions, transactions, adjustments).' },
  lemon_squeezy: { name: 'Lemon Squeezy', code: 'LS', hint: 'Lemon Squeezy > Settings > API: create a key. It is read-only for what we use; we never write.' },
  dodo_payments: {
    name: 'Dodo Payments',
    code: 'DP',
    hint: 'Dodo Payments > Developer > API Keys: create a key with Read access to Subscriptions, Payments, Refunds and Discounts only. We never write.',
  },
}

/** Stripe's, Paddle's, Lemon Squeezy's or Dodo Payments' row in "Connected sources": paste a read-only API key, sync state, disconnect. */
export function ApiKeySourceRow({ product, kind }: { product: StudioProduct; kind: ApiKeySourceKind }) {
  const { name, code, hint } = apiKeyProviders[kind]
  const connect = useConnectApiKeySource(product.id, kind)
  const disconnect = useDisconnectApiKeySource(product.id, kind)
  const [open, setOpen] = useState(false)
  const [key, setKey] = useState('')
  const live = activeSource(product, kind)
  const past = product.sources.find((s) => s.kind === kind && s.disconnectedAt !== null)
  const inputId = useId() // the checklist and Connected sources can both be open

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
      {live && <MrrDiscrepancy product={product} name={name} />}
      {(connect.error ?? disconnect.error) && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {(connect.error ?? disconnect.error)?.message}
        </p>
      )}
    </li>
  )
}
