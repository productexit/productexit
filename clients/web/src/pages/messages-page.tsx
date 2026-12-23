import { useEffect, useRef } from 'react'
import { Link, useParams } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { BlockButton } from '../features/blocks/block-button'
import { useConversation, useInbox, useMarkRead, useReply } from '../features/messages/api'
import { Composer } from '../features/messages/composer'
import { MessageItem } from '../features/messages/message-item'
import { plainPreview } from '../features/messages/preview'
import type { ConversationSummary } from '../features/messages/schemas'
import { BuyerCard } from '../features/buyers/buyer-card'
import { isGone } from '../lib/api'
import { activityTime, initials } from '../lib/format'

function Avatar({ name, url }: { name: string; url: string }) {
  return url ? (
    <img src={url} alt="" className="size-10 shrink-0 rounded-full object-cover" />
  ) : (
    <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-brand-50 text-sm font-semibold text-brand-700" aria-hidden="true">
      {initials(name)}
    </span>
  )
}

function InboxRow({ c, base, selected }: { c: ConversationSummary; base: string; selected: boolean }) {
  return (
    <li>
      <Link
        to={`${base}/${c.id}`}
        aria-current={selected ? 'page' : undefined}
        className={`flex gap-3 border-b border-slate-100 px-4 py-3.5 hover:bg-slate-50 ${selected ? 'bg-brand-50' : ''}`}
      >
        <Avatar name={c.other.displayName} url={c.other.avatarUrl} />
        <span className="min-w-0 flex-1">
          <span className="flex items-baseline justify-between gap-2">
            <span className={`truncate ${c.unreadCount ? 'font-bold' : 'font-medium'}`}>{c.other.displayName}</span>
            <span className="shrink-0 text-xs text-slate-500">{activityTime(c.lastMessageAt)}</span>
          </span>
          <span className="block truncate text-sm text-slate-500">{c.listingName}</span>
          <span className={`flex items-center gap-2 text-sm ${c.unreadCount ? 'font-semibold text-ink' : 'text-slate-600'}`}>
            <span className="truncate">{plainPreview(c.lastMessage) || 'Sent a file'}</span>
            {c.unreadCount > 0 && (
              <span className="ml-auto shrink-0 rounded-full bg-orange-700 px-2 text-xs font-semibold text-white">
                {c.unreadCount}
                <span className="sr-only"> unread</span>
              </span>
            )}
          </span>
        </span>
      </Link>
    </li>
  )
}

function Thread({ id, base }: { id: string; base: string }) {
  const auth = useAuth()
  const conversation = useConversation(id)
  const reply = useReply(id)
  const markRead = useMarkRead()
  const bottom = useRef<HTMLDivElement>(null)
  const data = conversation.data
  const unread = data?.unreadCount ?? 0
  const count = data?.messages.length ?? 0

  useEffect(() => {
    if (unread > 0) markRead.mutate(id)
    // markRead is stable enough; re-running on its identity would loop.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, unread, count])

  useEffect(() => {
    bottom.current?.scrollIntoView?.({ block: 'end' })
  }, [id, count])

  if (conversation.isPending) return <p className="animate-loading p-6 text-slate-500">Loading…</p>
  if (conversation.isLoadingError && !isGone(conversation.error)) {
    return <p role="alert" className="p-6 text-red-700">{conversation.error.message}</p>
  }
  // A failed refresh keeps what was loaded, unless the conversation is gone.
  if (conversation.isLoadingError || isGone(conversation.error) || auth.status !== 'authenticated') {
    return (
      <p role="alert" className="p-6 text-slate-700">
        This conversation doesn't exist, or it isn't yours. <Link to={base} className="font-semibold text-brand-600">Back to messages</Link>
      </p>
    )
  }
  const c = conversation.data
  const me = auth.user.id

  return (
    <div className="flex h-full min-h-0 flex-col">
      <header className="flex items-center gap-3 border-b border-slate-200 px-5 py-3.5">
        <Link to={base} className="text-sm font-semibold text-brand-600 lg:hidden">← Inbox</Link>
        <Avatar name={c.other.displayName} url={c.other.avatarUrl} />
        <div className="min-w-0 flex-1">
          <h2 className="truncate font-bold">{c.other.displayName}</h2>
          <p className="truncate text-sm text-slate-500">
            About <Link to={`/listings/${c.listingId}`} className="font-medium text-brand-700 hover:underline">{c.listingName}</Link>
            {' · '}{c.role === 'buyer' ? 'you are the buyer' : 'you are the seller'}
          </p>
        </div>
        <BlockButton person={{ id: c.other.id, name: c.other.displayName }} blocked={c.blockedByMe} />
      </header>
      {c.role === 'seller' && c.buyer && (
        <div className="border-b border-slate-200 px-5 py-3">
          <BuyerCard buyer={c.buyer} />
        </div>
      )}
      <ul aria-label="Messages" className="flex-1 space-y-4 overflow-y-auto px-5 py-5">
        {c.messages.map((m) => (
          <MessageItem key={m.id} message={m} mine={m.senderId === me} senderName={c.other.displayName} conversationId={c.id} />
        ))}
        <div ref={bottom} />
      </ul>
      <div className="border-t border-slate-200 p-4">
        {c.blockedByMe ? (
          <p className="text-[15px] text-slate-600">
            You blocked {c.other.displayName}, so neither of you can send messages here. Unblock them to reply.
          </p>
        ) : (
          <Composer
            label="Reply"
            placeholder="Write a reply…"
            submitLabel="Send"
            pending={reply.isPending}
            error={reply.error?.message}
            onSend={(draft) => reply.mutateAsync(draft)}
          />
        )}
      </div>
    </div>
  )
}

/** Inbox and conversation. `base` is where this page is mounted (/messages or inside Studio). */
export function MessagesPage({ base = '/messages' }: { base?: string }) {
  const { conversationId } = useParams()
  const inbox = useInbox()

  return (
    <div className="bg-slate-50">
      <div className="mx-auto max-w-6xl px-6 py-8 lg:px-10">
        <h1 className="font-display text-4xl">Messages</h1>
        <div className="mt-6 grid h-[calc(100vh-14rem)] min-h-[28rem] overflow-hidden rounded-2xl border border-slate-200 bg-white lg:grid-cols-[22rem_1fr]">
          <nav aria-label="Conversations" className={`overflow-y-auto border-slate-200 lg:block lg:border-r ${conversationId ? 'hidden' : ''}`}>
            {inbox.isPending ? (
              <p className="animate-loading p-5 text-slate-500">Loading…</p>
            ) : inbox.isLoadingError ? (
              <p role="alert" className="p-5 text-red-700">{inbox.error.message}</p>
            ) : inbox.data.length === 0 ? (
              <p className="p-5 text-slate-600">
                No conversations yet. Open a listing and choose <span className="font-medium">Message the seller</span> to ask a question.
              </p>
            ) : (
              <ul>
                {inbox.data.map((c) => (
                  <InboxRow key={c.id} c={c} base={base} selected={c.id === conversationId} />
                ))}
              </ul>
            )}
          </nav>
          <section aria-label="Conversation" className={`min-h-0 lg:block ${conversationId ? '' : 'hidden'}`}>
            {conversationId ? (
              <Thread key={conversationId} id={conversationId} base={base} />
            ) : (
              <p className="p-8 text-slate-500">Select a conversation.</p>
            )}
          </section>
        </div>
      </div>
    </div>
  )
}
