import { useState } from 'react'
import { longDate, timeAgo } from '../../lib/format'
import { useConnectPlausible, useDisconnectPlausible } from './api'
import { activeSource } from './stripe-source'
import type { Source, StudioProduct } from './schemas'

const buttonClass =
  'press inline-flex h-9 shrink-0 items-center justify-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:border-slate-200 disabled:bg-slate-50 disabled:text-slate-400'

function syncText(s: Source): string {
  switch (s.syncStatus) {
    case 'syncing':
      return 'Syncing…'
    case 'error':
      return 'The last sync failed. It will retry.'
    case 'idle':
    case '':
      return s.lastSyncedAt ? `Last synced ${timeAgo(s.lastSyncedAt)}` : 'Syncing…'
    default: {
      const exhaustive: never = s.syncStatus
      return exhaustive
    }
  }
}

/** Plausible's row in "Connected sources": verified traffic for a site on the verified domain. */
export function PlausibleSourceRow({ product }: { product: StudioProduct }) {
  const connect = useConnectPlausible(product.id)
  const disconnect = useDisconnectPlausible(product.id)
  const domain = activeSource(product, 'domain')?.externalRef ?? ''
  const live = activeSource(product, 'plausible')
  const past = product.sources.find((s) => s.kind === 'plausible' && s.disconnectedAt !== null)
  const [open, setOpen] = useState(false)
  const [key, setKey] = useState('')
  const [site, setSite] = useState(domain)

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    connect.mutate(
      { apiKey: key.trim(), siteId: site.trim() },
      {
        onSuccess: () => {
          setKey('') // the key is never kept in the page once it has been sent
          setOpen(false)
        },
      },
    )
  }

  const status = live
    ? `${live.externalRef} · ${syncText(live)}`
    : past?.disconnectedAt
      ? `Disconnected ${longDate(past.disconnectedAt)}`
      : domain
        ? 'Verified traffic from a read-only Stats API key.'
        : 'Verify your domain first. Traffic counts only for a site on it.'

  return (
    <li>
      <div className="flex items-center gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-sm font-semibold" aria-hidden="true">
          PL
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-medium">Plausible</p>
          <p className="truncate text-sm text-slate-500">{status}</p>
        </div>
        {live ? (
          <button
            type="button"
            className={buttonClass}
            disabled={disconnect.isPending}
            onClick={() => {
              if (window.confirm('Disconnect Plausible? We delete your key. Buyers will no longer see verified traffic, and past months stay marked as no longer verified. Also delete the key in Plausible.'))
                disconnect.mutate(undefined)
            }}
          >
            {disconnect.isPending ? 'Disconnecting…' : 'Disconnect'}
          </button>
        ) : (
          <button
            type="button"
            className={buttonClass}
            disabled={!domain}
            title={domain ? undefined : 'Verify domain ownership in the checklist'}
            aria-expanded={open}
            onClick={() => {
              if (!open && !site) setSite(domain)
              setOpen(!open)
            }}
          >
            {past ? 'Reconnect Plausible' : 'Connect Plausible'}
          </button>
        )}
      </div>
      {open && !live && domain && (
        <form onSubmit={submit} className="mt-3 space-y-2">
          <label htmlFor="plausible-site" className="block text-sm font-medium">
            Site domain in Plausible
          </label>
          <input
            id="plausible-site"
            type="text"
            autoComplete="off"
            spellCheck={false}
            required
            value={site}
            onChange={(e) => setSite(e.target.value)}
            className="h-10 w-full rounded-lg border border-slate-300 px-3 text-sm"
          />
          <label htmlFor="plausible-api-key" className="block text-sm font-medium">
            Plausible Stats API key
          </label>
          <input
            id="plausible-api-key"
            type="password"
            autoComplete="off"
            spellCheck={false}
            required
            value={key}
            onChange={(e) => setKey(e.target.value)}
            className="h-10 w-full rounded-lg border border-slate-300 px-3 text-sm"
          />
          <p className="text-sm text-slate-500">
            Plausible &gt; Account settings &gt; API keys: create a Stats API key. The site must be {domain} or one of its subdomains. We encrypt the key and only ever read.
          </p>
          <button type="submit" className={buttonClass} disabled={connect.isPending || key.trim() === '' || site.trim() === ''}>
            {connect.isPending ? 'Checking…' : 'Save key'}
          </button>
        </form>
      )}
      {(live ?? past)?.syncStatus === 'error' && (live ?? past)?.syncNote && (
        <p role="alert" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
          {(live ?? past)?.syncNote}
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
