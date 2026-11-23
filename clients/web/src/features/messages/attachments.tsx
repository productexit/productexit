import { useEffect, useState } from 'react'
import { Dialog } from '../../components/dialog'
import { PaperclipIcon } from '../../components/icons'
import { fileSize } from '../../lib/format'
import { fetchAttachment } from './api'
import type { Attachment } from './schemas'

/** Load an attachment into an object URL, and release it when no longer needed. */
function useAttachmentUrl(id: string, enabled: boolean) {
  const [state, setState] = useState<{ url: string | null; failed: boolean }>({ url: null, failed: false })
  useEffect(() => {
    if (!enabled) return
    let revoke: string | null = null
    let cancelled = false
    fetchAttachment(id)
      .then((blob) => {
        if (cancelled) return
        revoke = URL.createObjectURL(blob)
        setState({ url: revoke, failed: false })
      })
      .catch(() => {
        if (!cancelled) setState({ url: null, failed: true })
      })
    return () => {
      cancelled = true
      if (revoke) URL.revokeObjectURL(revoke)
    }
  }, [id, enabled])
  return state
}

async function download(a: Attachment) {
  const url = URL.createObjectURL(await fetchAttachment(a.id))
  const link = document.createElement('a')
  link.href = url
  link.download = a.filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function Preview({ attachment, onClose }: { attachment: Attachment; onClose: () => void }) {
  const { url, failed } = useAttachmentUrl(attachment.id, true)
  const isPdf = attachment.contentType === 'application/pdf'
  return (
    <Dialog title={attachment.filename} onClose={onClose} wide>
      {failed && <p role="alert" className="text-red-700">Couldn't load this file.</p>}
      {!url && !failed && <p className="text-slate-500">Loading…</p>}
      {url && isPdf && <iframe src={url} title={attachment.filename} className="h-[70vh] w-full rounded-lg border border-slate-200" />}
      {url && !isPdf && <img src={url} alt={attachment.filename} className="mx-auto max-h-[70vh] rounded-lg" />}
      <div className="mt-4 flex justify-end">
        <button type="button" onClick={() => void download(attachment)} className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50">
          Download ({fileSize(attachment.sizeBytes)})
        </button>
      </div>
    </Dialog>
  )
}

function Thumb({ attachment, onOpen }: { attachment: Attachment; onOpen: () => void }) {
  const { url, failed } = useAttachmentUrl(attachment.id, true)
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={`Preview ${attachment.filename}`}
      className="block overflow-hidden rounded-lg border border-slate-200 bg-white"
    >
      {url ? (
        <img src={url} alt="" className="max-h-40 max-w-64 object-cover" />
      ) : (
        <span className="flex h-24 w-40 items-center justify-center text-sm text-slate-500">{failed ? 'Unavailable' : 'Loading…'}</span>
      )}
    </button>
  )
}

/** A message's files: images show a thumbnail, PDFs open a preview, anything else downloads. */
export function AttachmentList({ attachments }: { attachments: Attachment[] }) {
  const [open, setOpen] = useState<Attachment | null>(null)
  const [error, setError] = useState('')
  if (attachments.length === 0) return null
  return (
    <ul className="mt-2 flex flex-wrap gap-2">
      {attachments.map((a) => (
        <li key={a.id}>
          {a.previewable && a.contentType.startsWith('image/') ? (
            <Thumb attachment={a} onOpen={() => setOpen(a)} />
          ) : (
            <button
              type="button"
              onClick={() => {
                if (a.previewable) setOpen(a)
                else download(a).catch(() => setError(`Couldn't download ${a.filename}.`))
              }}
              aria-label={`${a.previewable ? 'Preview' : 'Download'} ${a.filename}`}
              className="flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2 text-left text-sm hover:bg-slate-50"
            >
              <PaperclipIcon className="size-4 shrink-0 text-slate-500" />
              <span className="max-w-48 truncate font-medium">{a.filename}</span>
              <span className="text-slate-500">{fileSize(a.sizeBytes)}</span>
            </button>
          )}
        </li>
      ))}
      {error && <li role="alert" className="basis-full text-sm text-red-700">{error}</li>}
      {open && <Preview attachment={open} onClose={() => setOpen(null)} />}
    </ul>
  )
}
