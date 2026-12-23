import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { BellIcon } from '../../components/icons'
import { timeAgo } from '../../lib/format'
import { useAuth } from '../auth/auth-context'
import {
  useMarkNotificationsRead,
  useRecentNotifications,
  useUnreadNotifications,
  type AppNotification,
} from './api'

/** Header bell: unread count and a dropdown of the latest notifications. Signed-in users only. */
export function NotificationBell() {
  const { status } = useAuth()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const unread = useUnreadNotifications().data ?? 0
  const recent = useRecentNotifications(open)
  const markRead = useMarkNotificationsRead()

  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === 'Escape' : !ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', close)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', close)
    }
  }, [open])

  if (status !== 'authenticated') return null

  const label = unread > 0 ? `Notifications, ${unread} unread` : 'Notifications'

  function visit(n: AppNotification) {
    setOpen(false)
    if (!n.readAt) markRead.mutate({ ids: [n.id] })
  }

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="relative flex size-10 cursor-pointer items-center justify-center rounded-lg text-slate-700 hover:bg-slate-100"
      >
        <BellIcon className="size-6" />
        {unread > 0 && (
          <span
            aria-hidden="true"
            className="absolute top-0.5 right-0.5 min-w-5 rounded-full bg-orange-700 px-1.5 text-center text-xs leading-5 font-semibold text-white"
          >
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </button>
      {open && (
        <div
          role="dialog"
          aria-label="Notifications"
          className="absolute right-0 z-30 mt-2 w-[min(24rem,calc(100vw-2rem))] origin-top-right animate-pop rounded-xl border border-slate-200 bg-white shadow-lg shadow-slate-900/5"
        >
          <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3">
            <h2 className="font-bold">Notifications</h2>
            <button
              type="button"
              disabled={unread === 0 || markRead.isPending}
              onClick={() => markRead.mutate({ all: true })}
              className="text-sm font-semibold text-brand-600 hover:text-brand-800 disabled:text-slate-400"
            >
              Mark all as read
            </button>
          </div>
          <div className="max-h-96 overflow-y-auto">
            {recent.isPending ? (
              <p className="px-4 py-6 text-slate-500 animate-loading">Loading…</p>
            ) : recent.isLoadingError ? (
              <p role="alert" className="px-4 py-6 text-red-700">Couldn't load your notifications.</p>
            ) : recent.data.length === 0 ? (
              <p className="px-4 py-6 text-slate-600">Nothing yet. Offers, bids, deals and messages show up here.</p>
            ) : (
              <ul className="divide-y divide-slate-100">
                {recent.data.map((n) => (
                  <li key={n.id}>
                    <NotificationRow notification={n} onVisit={() => visit(n)} />
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

function NotificationRow({ notification: n, onVisit }: { notification: AppNotification; onVisit: () => void }) {
  const unread = n.readAt === null
  const content = (
    <>
      <span
        aria-hidden="true"
        className={`mt-2 size-2 shrink-0 rounded-full ${unread ? 'bg-orange-600' : 'bg-transparent'}`}
      />
      <span className="min-w-0 flex-1">
        <span className={`block ${unread ? 'font-semibold' : ''}`}>
          {unread && <span className="sr-only">Unread: </span>}
          {n.title}
        </span>
        {n.body && <span className="block truncate text-sm text-slate-600">{n.body}</span>}
        <span className="block text-xs text-slate-500">{timeAgo(n.createdAt)}</span>
      </span>
    </>
  )
  const cls = 'flex gap-3 px-4 py-3 hover:bg-slate-50'
  return n.link.startsWith('/') ? (
    <Link to={n.link} onClick={onVisit} className={cls}>
      {content}
    </Link>
  ) : (
    <div className={cls}>{content}</div>
  )
}
