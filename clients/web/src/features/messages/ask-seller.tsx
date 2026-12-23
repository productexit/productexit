import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { Dialog } from '../../components/dialog'
import { MessageIcon } from '../../components/icons'
import { useAuth } from '../auth/auth-context'
import { useInquire } from './api'
import { Composer } from './composer'
import { returnTo } from '../auth/return-to'

/** "Message the seller": asks a question about one listing. Signed-out visitors are sent to sign in first. */
export function AskSeller({ listingId, listingName, sellerName }: { listingId: string; listingName: string; sellerName: string }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [open, setOpen] = useState(false)
  const inquire = useInquire(listingId)

  function start() {
    if (auth.status !== 'authenticated') {
      navigate('/login', { state: { from: returnTo(location) } })
      return
    }
    inquire.reset()
    setOpen(true)
  }

  return (
    <>
      <button
        type="button"
        onClick={start}
        className="mt-3 flex w-full items-center justify-center gap-2 rounded-xl border border-slate-300 py-3 font-semibold hover:bg-slate-50"
      >
        <MessageIcon className="size-5" /> Message the seller
      </button>
      {open && (
        <Dialog title={`Ask about ${listingName}`} onClose={() => setOpen(false)}>
          <p className="mb-4 text-[15px] text-slate-600">
            Your message goes to {sellerName}. You'll be notified when they reply, and the conversation lives in{' '}
            <span className="font-medium">Messages</span>.
          </p>
          <Composer
            label="Your question"
            placeholder="What would you like to know?"
            submitLabel="Send message"
            pending={inquire.isPending}
            error={inquire.error?.message}
            focusOnMount
            onSend={async (draft) => {
              const sent = await inquire.mutateAsync(draft)
              setOpen(false)
              navigate(`/messages/${sent.conversationId}`)
            }}
          />
        </Dialog>
      )}
    </>
  )
}
