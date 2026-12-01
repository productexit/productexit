import type { ReactNode } from 'react'
import { formatCount, timeAgo } from '../../lib/format'
import { useUpdateProduct } from '../studio/api'
import type { StudioProduct } from '../studio/schemas'
import {
  useGitHubInstallUrl,
  useGitHubSettings,
  useLinkRepo,
  useShowRepoName,
  useSyncGitHub,
  useUnlinkRepo,
} from './api'
import type { GitHubRepo } from './schemas'

const button =
  'press inline-flex h-9 shrink-0 items-center justify-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:border-slate-200 disabled:bg-slate-50 disabled:text-slate-400'

function Stat({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className="font-mono text-[15px]">{value}</dd>
    </div>
  )
}

function RepoRow({ repo, productId, editable }: { repo: GitHubRepo; productId: string; editable: boolean }) {
  const unlink = useUnlinkRepo(productId)
  const show = useShowRepoName(productId)
  const error = unlink.error ?? show.error
  return (
    <li className="py-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-0 flex-1">
          <p className="truncate font-medium">{repo.fullName}</p>
          <p className="text-sm text-slate-500">
            {repo.private ? 'Private' : 'Public'}
            {repo.syncedAt ? ` · synced ${timeAgo(repo.syncedAt)}` : ' · waiting for the first sync'}
          </p>
        </div>
        <button type="button" className={button} disabled={!editable || unlink.isPending} onClick={() => unlink.mutate(repo.repoId)}>
          Unlink
        </button>
      </div>
      {repo.syncedAt && (
        <dl className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Stat label="Commits, 30 days" value={repo.commits30d !== null ? formatCount(repo.commits30d) : '—'} />
          <Stat label="Commits, 90 days" value={repo.commits90d !== null ? formatCount(repo.commits90d) : '—'} />
          <Stat label="Contributors" value={repo.contributors !== null ? formatCount(repo.contributors) : '—'} />
          <Stat label="CI configured" value={repo.ciConfigured === null ? '—' : repo.ciConfigured ? 'Yes' : 'No'} />
        </dl>
      )}
      {repo.syncError && <p className="mt-2 text-sm text-amber-700">{repo.syncError}</p>}
      <label className="mt-3 flex items-center gap-2 text-sm text-slate-700">
        <input
          type="checkbox"
          checked={repo.showName}
          disabled={!editable || show.isPending}
          onChange={(e) => show.mutate({ repoId: repo.repoId, showName: e.target.checked })}
        />
        Show this repository&apos;s name on the listing (hidden by default, and always hidden behind an NDA)
      </label>
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error.message}</p>}
    </li>
  )
}

/** Link repositories through the GitHub App so buyers see verified code activity. */
export function GitHubCard({ product }: { product: StudioProduct }) {
  const settings = useGitHubSettings(product.id)
  const install = useGitHubInstallUrl(product.id)
  const link = useLinkRepo(product.id)
  const sync = useSyncGitHub(product.id)
  const update = useUpdateProduct(product.id)
  const data = settings.data

  function startInstall() {
    install.mutate(undefined, { onSuccess: (url) => window.location.assign(url) })
  }

  if (settings.isPending) return null
  if (!data) {
    return (
      <section id="github" className="rounded-2xl border border-slate-200 bg-white p-7">
        <h2 className="text-2xl font-bold tracking-tight">GitHub</h2>
        <p role="alert" className="mt-3 text-sm text-red-700">{settings.error?.message ?? 'Could not load GitHub.'}</p>
      </section>
    )
  }
  // Without app credentials there is nothing to offer (the admin portal holds them).
  if (!data.configured && data.repos.length === 0) return null
  const editable = product.contentEditable
  const missing = data.suggestedTechStack.filter((t) => !product.techStack.some((x) => x.toLowerCase() === t.toLowerCase()))
  const free = data.available.filter((r) => !r.linked)

  return (
    <section id="github" className="rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="github-heading">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id="github-heading" className="text-2xl font-bold tracking-tight">GitHub</h2>
          <p className="mt-1 max-w-xl text-[15px] text-slate-600">
            Prove the code exists and is maintained without sharing it. Product Exit gets read-only access to statistics
            (languages, commit counts, contributors) and never serves your source.
          </p>
        </div>
        {data.configured ? (
          <button type="button" className={button} disabled={install.isPending || !editable} onClick={startInstall}>
            {data.installations.length > 0 ? 'Add repositories on GitHub' : 'Connect GitHub'}
          </button>
        ) : (
          <span className="rounded-full bg-slate-100 px-3 py-1 text-sm font-semibold text-slate-600">Not set up on this server</span>
        )}
      </div>
      {!editable && <p className="mt-3 text-sm text-slate-600">This listing can&apos;t be edited right now.</p>}
      {install.error && <p role="alert" className="mt-3 text-sm text-red-700">{install.error.message}</p>}

      {data.repos.length > 0 && (
        <>
          <ul className="mt-5 divide-y divide-slate-200 border-t border-slate-200" aria-label="Linked repositories">
            {data.repos.map((r) => (
              <RepoRow key={r.repoId} repo={r} productId={product.id} editable={editable} />
            ))}
          </ul>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <button type="button" className={button} disabled={sync.isPending} onClick={() => sync.mutate(undefined)}>
              {sync.isPending ? 'Refreshing…' : 'Refresh stats'}
            </button>
            {sync.error && <p role="alert" className="text-sm text-red-700">{sync.error.message}</p>}
          </div>
        </>
      )}

      {missing.length > 0 && (
        <div className="mt-5 rounded-xl bg-brand-50 p-4 text-[15px]">
          <p>
            Your code is mostly <strong>{missing.join(', ')}</strong>. Add {missing.length === 1 ? 'it' : 'them'} to your tech stack?
          </p>
          <button
            type="button"
            className={`${button} mt-3`}
            disabled={update.isPending || !editable}
            onClick={() => update.mutate({ techStack: [...product.techStack, ...missing] })}
          >
            Add to tech stack
          </button>
          {update.error && <p role="alert" className="mt-2 text-sm text-red-700">{update.error.message}</p>}
        </div>
      )}

      {free.length > 0 && (
        <div className="mt-5">
          <h3 className="text-[15px] font-semibold">Repositories you can link</h3>
          <ul className="mt-2 divide-y divide-slate-200 border-t border-slate-200">
            {free.map((r) => (
              <li key={r.repoId} className="flex items-center gap-3 py-3">
                <span className="min-w-0 flex-1 truncate">{r.fullName}</span>
                <button
                  type="button"
                  className={button}
                  disabled={link.isPending || !editable}
                  aria-label={`Link ${r.fullName}`}
                  onClick={() => link.mutate({ installationId: r.installationId, repoId: r.repoId })}
                >
                  Link
                </button>
              </li>
            ))}
          </ul>
          {link.error && <p role="alert" className="mt-2 text-sm text-red-700">{link.error.message}</p>}
          <p className="mt-2 text-sm text-slate-500">A repository can belong to one product at a time.</p>
        </div>
      )}
    </section>
  )
}
