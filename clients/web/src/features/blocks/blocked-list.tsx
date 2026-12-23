import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { longDateTime } from '../../lib/format'
import { useBlocks, type BlockedPerson } from './api'
import { BlockDialog } from './block-button'

/** Security → Blocked people: who you have blocked, each with Unblock. */
export function BlockedList() {
  const blocks = useBlocks()
  const [unblocking, setUnblocking] = useState<BlockedPerson | null>(null)
  const [unblocked, setUnblocked] = useState<BlockedPerson | null>(null)
  const result = useRef<HTMLParagraphElement>(null)

  // The row that had focus is gone, so the result takes it.
  useEffect(() => {
    if (unblocked) result.current?.focus()
  }, [unblocked])

  return (
    <section aria-labelledby="blocked-people" className="mt-12 border-t border-slate-200 pt-8">
      <h2 id="blocked-people" className="text-lg font-bold">Blocked people</h2>
      <p className="mt-1 text-sm text-slate-600">
        You and anyone you block can't start new contact with each other. Block someone from their profile or a conversation.
      </p>
      {unblocked && (
        <p ref={result} role="status" tabIndex={-1} className="mt-4 text-sm text-slate-700">
          {unblocked.displayName} is unblocked.
        </p>
      )}
      {blocks.isLoadingError ? (
        <div className="mt-4"><FormError error={blocks.error} /></div>
      ) : blocks.isPending ? (
        <p className="mt-4 text-slate-600">Loading…</p>
      ) : blocks.data.length === 0 ? (
        <p className="mt-4 text-slate-600">You haven't blocked anyone.</p>
      ) : (
        <ul aria-labelledby="blocked-people" className="mt-4 divide-y divide-slate-100 rounded-xl border border-slate-200">
          {blocks.data.map((person) => (
            <li key={person.userId} className="flex items-center justify-between gap-4 px-4 py-3">
              <div className="min-w-0">
                <Link to={`/u/${person.userId}`} className="block truncate font-medium hover:underline">{person.displayName}</Link>
                <p className="text-sm text-slate-500">Blocked {longDateTime(person.createdAt)}</p>
              </div>
              <button
                type="button"
                aria-label={`Unblock ${person.displayName}`}
                onClick={() => setUnblocking(person)}
                className="shrink-0 rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50"
              >
                Unblock
              </button>
            </li>
          ))}
        </ul>
      )}
      {unblocking && (
        <BlockDialog
          person={{ id: unblocking.userId, name: unblocking.displayName }}
          block={false}
          onClose={() => setUnblocking(null)}
          onDone={() => {
            setUnblocked(unblocking)
            setUnblocking(null)
          }}
        />
      )}
    </section>
  )
}
