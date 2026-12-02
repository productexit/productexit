import { useState, type FormEvent } from 'react'
import { FormError } from '../../components/form'
import { useApiKeys, useCreateApiKey, useRevokeApiKey, type ApiKey } from '../../features/apikeys/api'
import { longDate } from '../../lib/format'

const fieldClass =
  'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function IssueForm() {
  const create = useCreateApiKey()
  const [name, setName] = useState('')
  const [owner, setOwner] = useState('')
  const [rateLimit, setRateLimit] = useState('600')

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    create.mutate(
      { name: name.trim(), owner: owner.trim(), rateLimit: Number(rateLimit) },
      {
        onSuccess: () => {
          setName('')
          setOwner('')
        },
      },
    )
  }

  return (
    <form onSubmit={onSubmit} className="mt-6 rounded-xl border border-slate-200 bg-white p-5">
      <h3 className="text-lg font-bold">Issue a key</h3>
      <div className="mt-3 grid gap-4 sm:grid-cols-3">
        <label className="text-sm font-medium">
          Name
          <input required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} className={fieldClass} />
        </label>
        <label className="text-sm font-medium">
          Owner or contact
          <input required maxLength={200} value={owner} onChange={(e) => setOwner(e.target.value)} className={fieldClass} />
        </label>
        <label className="text-sm font-medium">
          Requests per hour
          <input required type="number" min={1} max={100000} value={rateLimit} onChange={(e) => setRateLimit(e.target.value)} className={fieldClass} />
        </label>
      </div>
      <div className="mt-3"><FormError error={create.error} /></div>
      <button type="submit" disabled={create.isPending} className="mt-3 rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
        {create.isPending ? 'Issuing…' : 'Issue key'}
      </button>
      {create.data && (
        <div role="status" className="mt-4 rounded-lg bg-amber-50 p-4 text-sm text-amber-900">
          <p className="font-semibold">Copy the key for {create.data.key.name} now. It won’t be shown again.</p>
          <code className="mt-2 block break-all rounded bg-white px-3 py-2 font-mono text-ink">{create.data.secret}</code>
        </div>
      )}
    </form>
  )
}

function Row({ item }: { item: ApiKey }) {
  const revoke = useRevokeApiKey()
  const [confirming, setConfirming] = useState(false)
  return (
    <tr className={item.revokedAt ? 'text-slate-500' : ''}>
      <td className="px-4 py-3">
        <span className="font-semibold">{item.name}</span>
        <span className="block text-sm">{item.owner}</span>
      </td>
      <td className="px-4 py-3 font-mono text-sm">{item.prefix}…</td>
      <td className="px-4 py-3 font-mono">{item.rateLimit}/h</td>
      <td className="px-4 py-3">{item.lastUsedAt ? longDate(item.lastUsedAt) : 'Never'}</td>
      <td className="px-4 py-3 text-right">
        {item.revokedAt ? (
          `Revoked ${longDate(item.revokedAt)}`
        ) : confirming ? (
          <button type="button" disabled={revoke.isPending} onClick={() => revoke.mutate(item.id)} className="rounded-lg bg-red-600 px-3 py-1.5 text-sm font-semibold text-white">
            Confirm revoke
          </button>
        ) : (
          <button type="button" onClick={() => setConfirming(true)} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold">
            Revoke<span className="sr-only"> {item.name}</span>
          </button>
        )}
        {revoke.isError && <p role="alert" className="mt-1 text-sm text-red-700">{revoke.error.message}</p>}
      </td>
    </tr>
  )
}

/** Admin: keys for the read-only partner API. */
export function AdminApiKeysPage() {
  const keys = useApiKeys()
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">API keys</h2>
      <p className="mt-1 text-slate-600">
        Partners read published listings, as a signed-out visitor sees them. The contract is at{' '}
        <a href="/public-api/v1/openapi.yaml" className="font-semibold text-brand-700">/public-api/v1/openapi.yaml</a>.
      </p>
      <IssueForm />
      {keys.isPending && <p className="mt-6 text-slate-500">Loading…</p>}
      {keys.isError && <p role="alert" className="mt-6 rounded-lg bg-red-50 p-3 text-sm text-red-700">{keys.error.message}</p>}
      {keys.data && keys.data.length === 0 && <p className="mt-6 text-slate-600">No keys yet.</p>}
      {keys.data && keys.data.length > 0 && (
        <div className="relative mt-6 overflow-x-auto rounded-xl border border-slate-200 bg-white">
          <table className="w-full text-left text-[15px]">
            <thead className="bg-slate-50 text-sm text-slate-600">
              <tr>
                <th scope="col" className="px-4 py-3">Name</th>
                <th scope="col" className="px-4 py-3">Key</th>
                <th scope="col" className="px-4 py-3">Limit</th>
                <th scope="col" className="px-4 py-3">Last used</th>
                <th scope="col" className="px-4 py-3"><span className="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {keys.data.map((item) => <Row key={item.id} item={item} />)}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
