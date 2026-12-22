import { useState } from 'react'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { useSetBlocked } from './api'

type Person = { id: string; name: string }

/** Says what blocking or unblocking does, and does it once confirmed. */
export function BlockDialog({ person, block, onClose, onDone }: { person: Person; block: boolean; onClose: () => void; onDone: () => void }) {
  const set = useSetBlocked()
  const verb = block ? 'Block' : 'Unblock'

  return (
    <Dialog title={`${verb} ${person.name}?`} onClose={onClose}>
      <div className="space-y-3 text-[15px] text-slate-600">
        {block ? (
          <>
            <p>
              Neither of you will be able to message the other, make or counter an offer, bid on the other's listing, sign
              the other's NDA, ask questions on the other's listing, or be invited to it.
            </p>
            <p>
              Open and completed deals between you go on, and pending offers can still be accepted, declined or withdrawn.
              Old conversations stay readable.
            </p>
            <p>We won't tell them. Blocking isn't a report: to report someone, choose Report on one of their messages.</p>
          </>
        ) : (
          <p>You'll be able to contact each other again, unless they have blocked you. We won't tell them.</p>
        )}
        <FormError error={set.error} />
      </div>
      <div className="mt-5 flex justify-end gap-2">
        <button type="button" onClick={onClose} className="rounded-xl border border-slate-300 px-4 py-2.5 font-semibold hover:bg-slate-50">
          Cancel
        </button>
        <button
          type="button"
          aria-disabled={set.isPending || undefined}
          onClick={() => {
            if (!set.isPending) set.mutate({ userId: person.id, blocked: block }, { onSuccess: onDone })
          }}
          className={`rounded-xl px-4 py-2.5 font-semibold text-white aria-disabled:opacity-60 ${block ? 'bg-red-600 hover:bg-red-700' : 'bg-ink hover:bg-ink-soft'}`}
        >
          {set.isPending ? 'Please wait…' : verb}
        </button>
      </div>
    </Dialog>
  )
}

/** Block, or Unblock when the signed-in user has already blocked this person. */
export function BlockButton({ person, blocked }: { person: Person; blocked: boolean }) {
  // What the open dialog asks, fixed when it opens: the page can refresh while
  // it saves, and `blocked` then already shows the result.
  const [asking, setAsking] = useState<'block' | 'unblock' | null>(null)
  const close = () => setAsking(null)
  const verb = blocked ? 'Unblock' : 'Block'

  return (
    <>
      <button
        type="button"
        aria-label={`${verb} ${person.name}`}
        onClick={() => setAsking(blocked ? 'unblock' : 'block')}
        className="shrink-0 rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50"
      >
        {verb}
      </button>
      {asking && <BlockDialog person={person} block={asking === 'block'} onClose={close} onDone={close} />}
    </>
  )
}
