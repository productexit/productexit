import { ApiError } from '../../lib/api'
import { useCheckRepoTransfer, useMyGitHub, useStartGitHubLink } from './api'

export const githubReturnKey = 'pe.github.return'

const primary =
  'rounded-xl px-5 py-3 font-semibold text-white bg-brand-600 hover:bg-brand-700 disabled:bg-slate-200 disabled:text-slate-500'

/** The buyer's "Check transfer" button for a GitHub repository handover item. */
export function RepoTransferCheck({ dealId, itemId, disabled }: { dealId: string; itemId: string; disabled: boolean }) {
  const me = useMyGitHub()
  const check = useCheckRepoTransfer(dealId)
  const link = useStartGitHubLink()

  if (!me.data?.configured) return null
  const linked = me.data.identity

  function startLink() {
    sessionStorage.setItem(githubReturnKey, `/deals/${dealId}`)
    link.mutate(undefined, { onSuccess: (url) => window.location.assign(url) })
  }

  if (!linked) {
    return (
      <div className="flex flex-col items-end gap-1">
        <button type="button" className={primary} disabled={disabled || link.isPending} onClick={startLink}>
          Link GitHub to check
        </button>
        {link.error && <p role="alert" className="text-sm text-red-700">{link.error.message}</p>}
      </div>
    )
  }
  return (
    <div className="flex flex-col items-end gap-1">
      <button
        type="button"
        className={primary}
        disabled={disabled || check.isPending}
        onClick={() => check.mutate(itemId)}
      >
        {check.isPending ? 'Checking…' : 'Check transfer'}
      </button>
      <p className="text-xs text-slate-500">Signed in to GitHub as @{linked.login}</p>
      {check.error && (
        <p role="alert" className="max-w-xs text-right text-sm text-red-700">
          {check.error instanceof ApiError ? check.error.message : 'Could not reach GitHub.'}
        </p>
      )}
    </div>
  )
}
