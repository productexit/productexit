import { useId, useState, type FormEvent } from 'react'
import { Dialog } from '../../components/dialog'
import { FlagIcon, HeartIcon } from '../../components/icons'
import { activityTime } from '../../lib/format'
import { useLikeMessage, useReportMessage } from './api'
import { AttachmentList } from './attachments'
import { MarkdownView } from './markdown-view'
import { reportReasonSchema, type ChatMessage, type ReportReason } from './schemas'

const REASONS: Record<ReportReason, string> = {
  spam: 'Spam or promotion',
  harassment: 'Harassment or abuse',
  scam: 'Scam or fraud',
  inappropriate: 'Inappropriate content',
  other: 'Something else',
}

function ReportDialog({ conversationId, message, onClose }: { conversationId: string; message: ChatMessage; onClose: () => void }) {
  const report = useReportMessage(conversationId)
  const reasonId = useId()
  const detailsId = useId()

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const reason = reportReasonSchema.safeParse(form.get('reason'))
    if (!reason.success) return
    report.mutate({ messageId: message.id, reason: reason.data, details: String(form.get('details') ?? '') }, { onSuccess: onClose })
  }

  return (
    <Dialog title="Report this message" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <p className="text-[15px] text-slate-600">
          Our team will review it. The other person isn't told who reported them.
        </p>
        <div>
          <label htmlFor={reasonId} className="text-sm font-medium">Reason</label>
          <select id={reasonId} name="reason" required defaultValue="" className="mt-1 w-full rounded-lg border border-slate-300 p-2.5">
            <option value="" disabled>Choose a reason</option>
            {reportReasonSchema.options.map((r) => (
              <option key={r} value={r}>{REASONS[r]}</option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor={detailsId} className="text-sm font-medium">Details (optional)</label>
          <textarea id={detailsId} name="details" rows={3} maxLength={500} className="mt-1 w-full rounded-lg border border-slate-300 p-2.5 text-[15px]" />
        </div>
        {report.error && <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{report.error.message}</p>}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-xl border border-slate-300 px-4 py-2.5 font-semibold hover:bg-slate-50">Cancel</button>
          <button type="submit" disabled={report.isPending} className="rounded-xl bg-red-600 px-4 py-2.5 font-semibold text-white hover:bg-red-700 disabled:opacity-60">
            {report.isPending ? 'Reporting…' : 'Report message'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

/** One message: rendered markdown, files, a like button, and (on others' messages) report. */
export function MessageItem({ message, mine, senderName, conversationId }: { message: ChatMessage; mine: boolean; senderName: string; conversationId: string }) {
  const like = useLikeMessage(conversationId)
  const [reporting, setReporting] = useState(false)

  return (
    <li className={`flex ${mine ? 'justify-end' : 'justify-start'}`}>
      <article
        aria-label={`Message from ${mine ? 'you' : senderName}`}
        className={`max-w-[85%] rounded-2xl px-4 py-3 ${mine ? 'rounded-br-md bg-brand-50' : 'rounded-bl-md border border-slate-200 bg-white'}`}
      >
        <p className="mb-1 text-xs font-semibold text-slate-500">{mine ? 'You' : senderName}</p>
        {message.removed ? (
          <p className="text-[15px] text-slate-500 italic">{message.body}</p>
        ) : (
          message.body && <MarkdownView source={message.body} />
        )}
        <AttachmentList attachments={message.attachments} />
        <div className="mt-2 flex items-center gap-3 text-xs text-slate-500">
          <time dateTime={message.createdAt}>{activityTime(message.createdAt)}</time>
          {mine ? (
            message.likeCount > 0 && (
              <span className="flex items-center gap-1">
                <HeartIcon filled className="size-3.5 text-rose-500" /> {message.likeCount}
                <span className="sr-only">{message.likeCount === 1 ? 'like' : 'likes'}</span>
              </span>
            )
          ) : message.removed ? null : (
            <>
              <button
                type="button"
                aria-pressed={message.likedByMe}
                aria-label={message.likedByMe ? 'Unlike message' : 'Like message'}
                disabled={like.isPending}
                onClick={() => like.mutate({ messageId: message.id, liked: !message.likedByMe })}
                className={`flex items-center gap-1 rounded-md px-1.5 py-1 hover:bg-slate-100 ${message.likedByMe ? 'text-rose-600' : ''}`}
              >
                <HeartIcon filled={message.likedByMe} className="size-3.5" />
                {message.likeCount > 0 && <span>{message.likeCount}</span>}
              </button>
              {message.reportedByMe ? (
                <span>Reported</span>
              ) : (
                <button
                  type="button"
                  onClick={() => setReporting(true)}
                  className="flex items-center gap-1 rounded-md px-1.5 py-1 hover:bg-slate-100"
                >
                  <FlagIcon className="size-3.5" /> Report
                </button>
              )}
            </>
          )}
        </div>
        {like.error && <p role="alert" className="mt-1 text-xs text-red-700">{like.error.message}</p>}
      </article>
      {reporting && <ReportDialog conversationId={conversationId} message={message} onClose={() => setReporting(false)} />}
    </li>
  )
}
