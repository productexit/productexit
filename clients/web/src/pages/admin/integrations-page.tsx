import { useState, type FormEvent } from 'react'
import { FormError } from '../../components/form'
import { useIntegrations, useSaveIntegrations, type IntegrationList, type IntegrationSetting } from '../../features/admin/api'
import { useMetaAdsConnection } from '../../features/boosts/api'
import { longDateTime, money } from '../../lib/format'

function sourceLabel(s: IntegrationSetting): string {
  switch (s.source) {
    case 'database':
      return 'Saved here'
    case 'environment':
      return 'From environment'
    case 'unset':
      return 'Not set'
    default: {
      const exhaustive: never = s.source
      return exhaustive
    }
  }
}

/** Third-party credentials. A value saved here overrides the environment variable of the same name. */
export function AdminIntegrationsPage() {
  const query = useIntegrations()
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Integrations</h2>
      <p className="mt-1 max-w-2xl text-slate-600">
        Values saved here override the environment variable of the same name and apply within seconds, with no restart.
        Secrets are encrypted and never shown again.
      </p>
      {query.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading settings…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{query.error.message}</p>
      ) : (
        <Groups list={query.data} />
      )}
    </div>
  )
}

function Groups({ list }: { list: IntegrationList }) {
  return (
    <div className="mt-6 space-y-6">
      {!list.storageKeyDedicated && (
        <p role="note" className="rounded-xl bg-amber-50 px-4 py-3 text-amber-900">
          Saved credentials are encrypted with <code>JWT_SECRET</code>. Set <code>SETTINGS_ENCRYPTION_KEY</code> so
          rotating the login secret doesn't lose them.
        </p>
      )}
      {list.groups.map((g) => (
        <GroupCard key={g.id} group={g} />
      ))}
    </div>
  )
}

function GroupCard({ group }: { group: IntegrationList['groups'][number] }) {
  const save = useSaveIntegrations()
  const [edits, setEdits] = useState<Record<string, string>>({})
  const [cleared, setCleared] = useState<Set<string>>(new Set())
  const [saved, setSaved] = useState(false)
  const dirty = Object.keys(edits).length > 0 || cleared.size > 0

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const values: Record<string, string> = { ...edits }
    for (const key of cleared) values[key] = ''
    save.mutate(values, {
      onSuccess: () => {
        setEdits({})
        setCleared(new Set())
        setSaved(true)
      },
    })
  }

  return (
    <form onSubmit={onSubmit} className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby={`g-${group.id}`}>
      <h3 id={`g-${group.id}`} className="text-xl font-bold">{group.label}</h3>
      <p className="text-slate-600">{group.help}</p>
      {group.id === 'meta_ads' && <MetaAdsStatus />}
      <div className="mt-4 space-y-4">
        {group.settings.map((s) => {
          const id = `s-${s.key}`
          const willClear = cleared.has(s.key)
          return (
            <div key={s.key}>
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <label htmlFor={id} className="text-sm font-medium text-slate-700">
                  {s.label} <span className="font-mono text-xs text-slate-500">{s.key}</span>
                </label>
                <span className={`text-sm ${s.set ? 'text-slate-600' : 'text-slate-500'}`}>
                  {willClear ? 'Will be removed' : sourceLabel(s)}
                  {s.secret && s.set && !willClear ? ` · ${s.hint}` : ''}
                </span>
              </div>
              <div className="mt-1 flex gap-2">
                <input
                  id={id}
                  type={s.secret ? 'password' : 'text'}
                  autoComplete="off"
                  spellCheck={false}
                  disabled={willClear}
                  value={edits[s.key] ?? (s.secret ? '' : s.value)}
                  placeholder={s.secret ? (s.set ? 'Enter a new value to replace it' : '') : ''}
                  onChange={(e) => {
                    setSaved(false)
                    const value = e.target.value
                    // Back to how it was is no edit. An emptied secret field above all: '' would delete the
                    // stored one, which only Remove may do.
                    const untouched = value === (s.secret ? '' : s.value)
                    setEdits((cur) => {
                      const rest = Object.fromEntries(Object.entries(cur).filter(([k]) => k !== s.key))
                      return untouched ? rest : { ...rest, [s.key]: value }
                    })
                  }}
                  className="block w-full rounded-md border border-slate-300 px-3 py-2 font-mono text-sm shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none disabled:bg-slate-50"
                />
                {s.source === 'database' && (
                  <button
                    type="button"
                    onClick={() => {
                      setSaved(false)
                      setEdits((cur) => Object.fromEntries(Object.entries(cur).filter(([k]) => k !== s.key)))
                      setCleared((cur) => {
                        const next = new Set(cur)
                        if (next.has(s.key)) next.delete(s.key)
                        else next.add(s.key)
                        return next
                      })
                    }}
                    className="shrink-0 rounded-md px-3 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-100"
                  >
                    {willClear ? 'Keep' : 'Remove'}
                  </button>
                )}
              </div>
              {s.help && <p className="mt-1 text-sm text-slate-500">{s.help}</p>}
            </div>
          )
        })}
      </div>
      <div className="mt-5 flex items-center gap-3">
        <button
          type="submit"
          disabled={!dirty || save.isPending}
          className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-50"
        >
          {save.isPending ? 'Saving…' : `Save ${group.label}`}
        </button>
        {saved && !dirty && <span role="status" className="text-green-700">Saved</span>}
      </div>
      <div className="mt-3"><FormError error={save.error} /></div>
    </form>
  )
}

/** The Marketing API connection for boosts: token, ad account status and the spending limit left (cached five minutes). */
function MetaAdsStatus() {
  const query = useMetaAdsConnection()
  if (query.isPending) return <p className="mt-3 text-sm text-slate-500 animate-loading">Checking the Meta connection…</p>
  if (query.isLoadingError) return <p role="alert" className="mt-3 text-sm text-red-700">{query.error.message}</p>
  const c = query.data
  let tone = 'bg-slate-100 text-slate-800'
  let headline = 'Not connected: boosts are run by hand in Ads Manager.'
  if (c.configured && !c.ok) {
    tone = 'bg-red-50 text-red-900'
    headline = 'Connection failing: boosts are not launched or synced.'
  } else if (c.configured && !c.active) {
    tone = 'bg-red-50 text-red-900'
    headline = `Ad account ${c.accountStatus}: boosts can't run.`
  } else if (c.configured) {
    tone = 'bg-green-50 text-green-900'
    headline = 'Connected: approved boosts are launched and synced through the Marketing API.'
  }
  return (
    <div role="status" className={`mt-3 rounded-lg px-4 py-3 text-sm ${tone}`}>
      <p className="font-semibold">{headline}</p>
      {!c.configured && c.missing.length > 0 && <p className="mt-1">Missing: {c.missing.join(', ')}</p>}
      {c.error && <p className="mt-1">{c.error}</p>}
      {c.ok && (
        <ul className="mt-1 space-y-0.5">
          <li>Ad account {c.accountId} · {c.accountStatus} · {c.currency}</li>
          <li>Spent so far {money(c.amountSpentCents, c.currency)}</li>
          <li>
            {c.spendCapCents === null || c.remainingCents === null
              ? 'No account spending limit is set. Set one in Business Manager.'
              : `Spending limit ${money(c.spendCapCents, c.currency)}, ${money(c.remainingCents, c.currency)} left`}
          </li>
        </ul>
      )}
      {c.throttledUntil && <p className="mt-1">Meta is rate limiting calls until {longDateTime(c.throttledUntil)}.</p>}
      {c.checkedAt && <p className="mt-1 text-xs opacity-80">Checked {longDateTime(c.checkedAt)}</p>}
    </div>
  )
}
