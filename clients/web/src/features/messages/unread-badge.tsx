import { useUnreadCount } from './api'

/** Number of conversations with something new. Renders nothing at zero. */
export function UnreadBadge({ className = '' }: { className?: string }) {
  const { data } = useUnreadCount()
  if (!data) return null
  return (
    <span className={`rounded-full bg-orange-700 px-2 text-sm font-semibold text-white ${className}`}>
      {data > 99 ? '99+' : data}
      <span className="sr-only"> unread {data === 1 ? 'conversation' : 'conversations'}</span>
    </span>
  )
}
