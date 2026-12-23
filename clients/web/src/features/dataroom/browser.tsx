import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { shortDate } from '../../lib/format'
import { previewDataRoomFile, downloadDataRoomFile } from './api'
import type { DataRoom, DataRoomAccess, DataRoomFile, DDQuestion, QuestionStatus } from './schemas'

function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function accessLabel(access: DataRoomAccess): string {
  switch (access) {
    case 'nda':
      return 'After an NDA'
    case 'loi':
      return 'During diligence'
    case 'seller_only':
      return 'Shared with you'
    default: {
      const never: never = access
      return never
    }
  }
}

function statusLabel(status: QuestionStatus): string {
  switch (status) {
    case 'open':
      return 'Open'
    case 'answered':
      return 'Answered'
    case 'closed':
      return 'Closed'
    default: {
      const never: never = status
      return never
    }
  }
}

function FilePreview({ file }: { file: DataRoomFile }) {
  const [url, setUrl] = useState('')
  const [text, setText] = useState<string | null>(null)
  const [error, setError] = useState('')
  const urlRef = useRef('')
  useEffect(() => {
    let cancelled = false
    previewDataRoomFile(file.id)
      .then(async (blob) => {
        if (cancelled) return
        if (file.mime === 'text/plain' || file.mime === 'text/csv') {
          setText(await blob.text())
          return
        }
        const next = URL.createObjectURL(blob)
        urlRef.current = next
        setUrl(next)
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Could not open this file.')
      })
    return () => {
      cancelled = true
      if (urlRef.current) {
        URL.revokeObjectURL(urlRef.current)
        urlRef.current = ''
      }
    }
  }, [file.id, file.mime])

  if (error) return <p role="alert" className="mt-3 text-sm text-red-700">{error}</p>
  if (file.mime === 'application/pdf' && url) {
    return <iframe title={file.name} src={url} className="mt-3 h-96 w-full rounded-lg border border-slate-200" />
  }
  if (file.mime.startsWith('image/') && url) {
    return <img src={url} alt={file.name} className="mt-3 max-h-96 rounded-lg" />
  }
  if (text === '') return <p className="mt-3 text-sm text-slate-600">This file is empty.</p>
  if (text !== null) {
    // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it
    return <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none mt-3 max-h-96 overflow-auto rounded-lg bg-slate-50 p-4 text-sm whitespace-pre-wrap">{text}</pre>
  }
  if (!url && !error && (file.mime === 'application/pdf' || file.mime.startsWith('image/') || file.mime.startsWith('text/'))) {
    return <p className="mt-3 text-sm text-slate-500">Opening…</p>
  }
  return <p className="mt-3 text-sm text-slate-600">This file type opens as a download.</p>
}

export function DataRoomBrowser({
  room,
  onAsk,
  onClose,
  onAnswer,
  pending = false,
  error = '',
}: {
  room: DataRoom
  /** `onSent` runs once the seller has it, so a failed send keeps the text. */
  onAsk?: (question: string, folderId: string | null, onSent: () => void) => void
  onClose?: (questionId: string) => void
  onAnswer?: (questionId: string, answer: string, fileIds: string[]) => void
  pending?: boolean
  error?: string
}) {
  const [folderId, setFolderId] = useState(room.folders[0]?.id ?? '')
  const [openId, setOpenId] = useState<string | null>(null)
  const [downloadError, setDownloadError] = useState('')
  const folder = room.folders.find((item) => item.id === folderId) ?? room.folders[0]
  const askId = useId()

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">Data room</h2>
      <p className="mt-1 text-[15px] text-slate-600">Files the seller has shared for this sale.</p>
      {room.folders.length === 0 ? (
        <p className="mt-4 text-[15px] text-slate-600">Nothing has been shared yet.</p>
      ) : (
        <div className="mt-5 grid gap-4 md:grid-cols-[12rem_minmax(0,1fr)]">
          <ul className="space-y-1">
            {room.folders.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  aria-current={folder?.id === item.id ? 'true' : undefined}
                  onClick={() => { setFolderId(item.id); setOpenId(null) }}
                  className={`w-full rounded-lg px-3 py-2 text-left text-[15px] [overflow-wrap:anywhere] ${folder?.id === item.id ? 'bg-slate-100 font-semibold' : 'hover:bg-slate-50'}`}
                >
                  {item.name}
                </button>
              </li>
            ))}
          </ul>
          {folder && (
            <div className="min-w-0">
              <p className="text-sm text-slate-500">{accessLabel(folder.access)}</p>
              {folder.viewOnly && (
                <p className="mt-2 rounded-lg bg-amber-50 p-3 text-sm text-amber-950">
                  View only. Downloading is turned off. Opening a file here is a deterrent, not a lock: a determined person can still save what the browser shows.
                </p>
              )}
              {folder.files.length === 0 ? (
                <p className="mt-3 text-[15px] text-slate-600">This folder is empty.</p>
              ) : (
                <ul className="mt-3 divide-y divide-slate-200">
                  {folder.files.map((file) => (
                    <li key={file.id} className="py-3">
                      <div className="flex flex-wrap items-center gap-3">
                        <p className="min-w-0 flex-1 font-medium [overflow-wrap:anywhere]">
                          {file.name}
                          {file.new && <span className="ml-2 rounded-full bg-brand-50 px-2 py-0.5 text-xs font-semibold text-brand-700">New</span>}
                        </p>
                        <p className="font-mono text-sm text-slate-500">{fileSize(file.size)} · {shortDate(file.createdAt)}</p>
                        <button type="button" className="text-sm font-semibold text-brand-700 hover:underline" onClick={() => setOpenId(openId === file.id ? null : file.id)}>
                          {openId === file.id ? 'Hide' : 'View'}
                        </button>
                        {!folder.viewOnly && (
                          <button
                            type="button"
                            className="text-sm font-semibold text-brand-700 hover:underline"
                            onClick={() => {
                              setDownloadError('')
                              downloadDataRoomFile(file.id, file.name).catch((err: unknown) => {
                                setDownloadError(err instanceof Error ? err.message : 'Download failed.')
                              })
                            }}
                          >
                            Download
                          </button>
                        )}
                      </div>
                      {openId === file.id && <FilePreview key={file.id} file={file} />}
                    </li>
                  ))}
                </ul>
              )}
              {downloadError && <p role="alert" className="mt-2 text-sm text-red-700">{downloadError}</p>}
            </div>
          )}
        </div>
      )}
      <Questions room={room} onAsk={onAsk} onClose={onClose} onAnswer={onAnswer} pending={pending} error={error} askId={askId} />
    </section>
  )
}

function Questions({
  room, onAsk, onClose, onAnswer, pending, error, askId,
}: {
  room: DataRoom
  /** `onSent` runs once the seller has it, so a failed send keeps the text. */
  onAsk?: (question: string, folderId: string | null, onSent: () => void) => void
  onClose?: (questionId: string) => void
  onAnswer?: (questionId: string, answer: string, fileIds: string[]) => void
  pending: boolean
  error: string
  askId: string
}) {
  const [draft, setDraft] = useState('')
  const [folderId, setFolderId] = useState('')
  const files = room.folders.flatMap((folder) => folder.files)

  function submit(event: FormEvent) {
    event.preventDefault()
    const question = draft.trim()
    if (!question || !onAsk) return
    // Only what was sent is cleared, not what was typed while it was on its way.
    onAsk(question, folderId || null, () => setDraft((current) => (current.trim() === question ? '' : current)))
  }

  return (
    <div className="mt-8 border-t border-slate-200 pt-6">
      <h3 className="text-lg font-bold">Questions</h3>
      {room.questions.length === 0 && <p className="mt-2 text-[15px] text-slate-600">No questions yet.</p>}
      <ul className="mt-3 space-y-4">
        {room.questions.map((question) => (
          <QuestionCard key={question.id} question={question} files={files} onClose={onClose} onAnswer={onAnswer} pending={pending} />
        ))}
      </ul>
      {room.canAsk && onAsk && (
        <form onSubmit={submit} className="mt-4 space-y-3">
          <label htmlFor={askId} className="block text-sm font-medium">Ask the seller</label>
          <textarea
            id={askId}
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            maxLength={4000}
            rows={3}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-[15px]"
          />
          {room.folders.length > 0 && (
            <label className="block text-sm text-slate-600">
              About
              <select value={folderId} onChange={(event) => setFolderId(event.target.value)} className="mt-1 block rounded-lg border border-slate-300 px-3 py-2">
                <option value="">The whole room</option>
                {room.folders.map((folder) => <option key={folder.id} value={folder.id}>{folder.name}</option>)}
              </select>
            </label>
          )}
          {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
          <button type="submit" disabled={pending || draft.trim() === ''} className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white disabled:bg-slate-200 disabled:text-slate-500">
            {pending ? 'Sending…' : 'Send question'}
          </button>
        </form>
      )}
      {!room.canAsk && error && <p role="alert" className="mt-3 text-sm text-red-700">{error}</p>}
    </div>
  )
}

function QuestionCard({
  question, files, onClose, onAnswer, pending,
}: {
  question: DDQuestion
  files: DataRoomFile[]
  onClose?: (questionId: string) => void
  onAnswer?: (questionId: string, answer: string, fileIds: string[]) => void
  pending: boolean
}) {
  const [answer, setAnswer] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const answerId = useId()
  return (
    <li className="rounded-xl bg-slate-50 p-4">
      <p className="text-sm text-slate-500">{question.askerName} · {statusLabel(question.status)}{question.folderName ? ` · ${question.folderName}` : ''}</p>
      <p className="mt-1 whitespace-pre-wrap">{question.question}</p>
      {question.answer && <p className="mt-3 whitespace-pre-wrap text-slate-800">{question.answer}</p>}
      {question.files.length > 0 && (
        <ul className="mt-2 text-sm">
          {question.files.map((file) => <li key={file.id}>{file.name}</li>)}
        </ul>
      )}
      {onAnswer && question.status !== 'closed' && (
        <form
          className="mt-3 space-y-2"
          onSubmit={(event) => {
            event.preventDefault()
            if (answer.trim()) onAnswer(question.id, answer.trim(), picked)
          }}
        >
          <label htmlFor={answerId} className="text-sm font-medium">Answer</label>
          <textarea id={answerId} value={answer} onChange={(event) => setAnswer(event.target.value)} rows={3} maxLength={8000} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-[15px]" />
          {files.length > 0 && (
            <fieldset>
              <legend className="text-sm text-slate-600">Attach files</legend>
              <ul className="mt-1 space-y-1">
                {files.map((file) => (
                  <li key={file.id}>
                    <label className="text-sm">
                      <input
                        type="checkbox"
                        className="mr-2"
                        checked={picked.includes(file.id)}
                        onChange={(event) => setPicked(event.target.checked ? [...picked, file.id] : picked.filter((id) => id !== file.id))}
                      />
                      {file.name}
                    </label>
                  </li>
                ))}
              </ul>
            </fieldset>
          )}
          <button type="submit" disabled={pending || answer.trim() === ''} className="rounded-lg bg-ink px-3 py-1.5 text-sm font-semibold text-white disabled:bg-slate-200">
            Send answer
          </button>
        </form>
      )}
      {onClose && question.status !== 'closed' && (
        <button type="button" className="mt-2 text-sm font-semibold text-slate-600 hover:text-ink" onClick={() => onClose(question.id)}>
          Close question
        </button>
      )}
    </li>
  )
}
