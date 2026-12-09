import { useRef, useState } from 'react'
import { Link } from 'react-router'
import { useAuth } from '../../features/auth/auth-context'
import {
  networkLabel,
  statusLabel,
  useSocialAction,
  useSocialPosts,
  type AdminSocialPost,
  type SocialAdminView,
  type SocialPostStatus,
} from '../../features/social/api'
import { activityTime } from '../../lib/format'

const filters: { value: SocialPostStatus | ''; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'failed', label: 'Failed' },
  { value: 'pending', label: 'Waiting' },
  { value: 'posted', label: 'Posted' },
  { value: 'deleted', label: 'Taken down' },
  { value: 'skipped', label: 'Not posted' },
]

function Setup({ view }: { view: SocialAdminView }) {
  const plans = view.settings.plans.length === 0 ? 'every plan' : view.settings.plans.join(' and ')
  return (
    <div className="mt-4 rounded-xl border border-slate-200 bg-white p-5 text-[15px]">
      <p>
        Auto-posting is <strong>{view.settings.enabled ? 'on' : 'off'}</strong>
        {view.settings.enabled && <> for listings on {plans}</>}. Change it in <code>platform_settings.social_autopost</code>.
      </p>
      <ul className="mt-2 space-y-1">
        {view.networks.map((n) => (
          <li key={n.network}>
            <span className="font-semibold">{networkLabel(n.network)}:</span>{' '}
            {!n.configured ? 'credentials not set (skipped)' : n.enabled ? 'posting' : 'not enabled in the setting'}
          </li>
        ))}
      </ul>
      <p className="mt-2 text-sm text-slate-600">
        Removed and opted-out listings, and listings whose NDA now hides what a post showed, are taken down whether or not posting is on.
      </p>
    </div>
  )
}

function Row({ post, isAdmin }: { post: AdminSocialPost; isAdmin: boolean }) {
  const action = useSocialAction()
  const statusRef = useRef<HTMLTableCellElement>(null)
  const deleteRequested = post.deleteRequestedAt !== null
  const canRetry = post.status === 'failed'
  const canDelete = (post.status === 'posted' && !deleteRequested) || post.status === 'pending' || (post.status === 'failed' && !deleteRequested && !post.url)
  const name = post.listingName || 'Deleted listing'

  function run(kind: 'retry' | 'delete') {
    if (action.isPending) return
    // The button goes away once the row changes, so focus moves to its status.
    action.mutate({ id: post.id, action: kind }, { onSuccess: () => statusRef.current?.focus() })
  }

  return (
    <tr>
      <td className="px-4 py-3">
        {post.listingId ? (
          <Link to={`/admin/listings/${post.listingId}`} className="font-semibold text-brand-700">{name}</Link>
        ) : (
          <span className="font-semibold">{name}</span>
        )}
        {post.listingStatus && <span className="block text-sm text-slate-500">Listing {post.listingStatus.replace('_', ' ')}</span>}
      </td>
      <td className="px-4 py-3">{networkLabel(post.network)}</td>
      <td ref={statusRef} tabIndex={-1} className="px-4 py-3 focus:outline-2 focus:outline-brand-600">
        <span className="font-semibold">{statusLabel(post.status, deleteRequested)}</span>
        {post.url && (
          <a href={post.url} target="_blank" rel="noopener noreferrer" className="block text-sm text-brand-700 underline">
            View post{' '}<span className="sr-only">for {name} on {networkLabel(post.network)}</span>
          </a>
        )}
        {post.inDoubtAt && !post.url && (
          <span className="mt-1 block rounded-md bg-amber-50 px-2 py-1 text-sm text-amber-900">
            <strong>May be live.</strong> The last attempt ended without a clear answer, so it won't be posted again by itself.
            Check {networkLabel(post.network)} before you retry, or delete the row if the post is already there.
          </span>
        )}
        {post.deleteReason && <span className="block text-sm text-slate-600">{post.deleteReason}</span>}
        {post.lastError && (
          <span className="block text-sm text-red-700">
            {post.lastError} ({post.attempts} {post.attempts === 1 ? 'attempt' : 'attempts'})
          </span>
        )}
      </td>
      <td className="px-4 py-3 text-sm">{activityTime(post.postedAt ?? post.createdAt)}</td>
      <td className="px-4 py-3 text-right">
        {isAdmin && (
          <div className="flex justify-end gap-2">
            {canRetry && (
              <button type="button" aria-disabled={action.isPending} onClick={() => run('retry')}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50">
                Retry{' '}<span className="sr-only">{name} on {networkLabel(post.network)}</span>
              </button>
            )}
            {canDelete && (
              <button type="button" aria-disabled={action.isPending} onClick={() => run('delete')}
                className="rounded-lg bg-red-700 px-3 py-1.5 text-sm font-semibold text-white hover:bg-red-800">
                Delete{' '}<span className="sr-only">{name} on {networkLabel(post.network)}</span>
              </button>
            )}
          </div>
        )}
        {action.isError && <p role="alert" className="mt-1 text-sm text-red-700">{action.error.message}</p>}
      </td>
    </tr>
  )
}

/** Staff: posts of new listings on Product Exit's Facebook Page and X account. Admins retry and delete. */
export function AdminSocialPage() {
  const auth = useAuth()
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  const [status, setStatus] = useState<SocialPostStatus | ''>('')
  const posts = useSocialPosts(status)
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Social posts</h2>
      <p className="mt-1 text-slate-600">
        New public listings are posted to Product Exit's own pages, built only from what a visitor without an NDA can see.
      </p>
      {posts.data && <Setup view={posts.data} />}
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Status">
        {filters.map((f) => (
          <button
            key={f.value}
            type="button"
            aria-pressed={status === f.value}
            onClick={() => setStatus(f.value)}
            className={`rounded-full border px-3 py-1 text-sm font-semibold ${status === f.value ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
          >
            {f.label}
          </button>
        ))}
      </div>
      <div className="mt-6" aria-live="polite">
        {posts.isPending ? (
          <p className="text-slate-500">Loading posts…</p>
        ) : posts.isError ? (
          <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{posts.error.message}</p>
        ) : posts.data.posts.length === 0 ? (
          <p className="rounded-2xl border border-slate-200 bg-white p-6 text-slate-600">No posts here.</p>
        ) : (
          <div className="relative overflow-x-auto rounded-xl border border-slate-200 bg-white">
            <table className="w-full text-left text-[15px]">
              <thead className="bg-slate-50 text-sm text-slate-600">
                <tr>
                  <th scope="col" className="px-4 py-3">Listing</th>
                  <th scope="col" className="px-4 py-3">Network</th>
                  <th scope="col" className="px-4 py-3">Status</th>
                  <th scope="col" className="px-4 py-3">When</th>
                  <th scope="col" className="px-4 py-3"><span className="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {posts.data.posts.map((p) => <Row key={p.id} post={p} isAdmin={isAdmin} />)}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  )
}
