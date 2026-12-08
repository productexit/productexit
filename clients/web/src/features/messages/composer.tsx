import { useEffect, useId, useMemo, useRef, useState, type DragEvent } from 'react'
import { CloseIcon, PaperclipIcon } from '../../components/icons'
import { fileSize } from '../../lib/format'
import { RichEditor } from './rich-editor'
import { MAX_BODY_CHARS, MAX_FILES, MAX_FILE_BYTES } from './schemas'

type Props = {
  label: string
  placeholder?: string
  submitLabel: string
  pending: boolean
  /** Error from the last send, shown under the editor. */
  error?: string
  focusOnMount?: boolean
  /** Resolve to clear the composer; reject to keep the draft. */
  onSend: (draft: { body: string; files: File[] }) => Promise<unknown>
}

function Chip({ file, onRemove }: { file: File; onRemove: () => void }) {
  const url = useMemo(() => (file.type.startsWith('image/') ? URL.createObjectURL(file) : null), [file])
  useEffect(() => () => (url ? URL.revokeObjectURL(url) : undefined), [url])
  return (
    <li className="flex items-center gap-2 rounded-lg border border-slate-200 bg-white py-1 pr-1 pl-2 text-sm">
      {url ? <img src={url} alt="" className="size-8 rounded object-cover" /> : <PaperclipIcon className="size-4 text-slate-500" />}
      <span className="max-w-40 truncate">{file.name}</span>
      <span className="text-slate-500">{fileSize(file.size)}</span>
      <button type="button" onClick={onRemove} aria-label={`Remove ${file.name}`} className="rounded p-1 text-slate-500 hover:bg-slate-100">
        <CloseIcon className="size-4" />
      </button>
    </li>
  )
}

/** The rich-text editor with file attachments and a send button. */
export function Composer({ label, placeholder, submitLabel, pending, error, focusOnMount, onSend }: Props) {
  const [markdown, setMarkdown] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [resetKey, setResetKey] = useState(0)
  const [problem, setProblem] = useState('')
  const [dragging, setDragging] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const inputId = useId()

  const tooLong = markdown.length > MAX_BODY_CHARS
  const canSend = (markdown.trim() !== '' || files.length > 0) && !tooLong && !pending

  function addFiles(list: FileList | File[]) {
    const next = [...files]
    let msg = ''
    for (const f of Array.from(list)) {
      if (f.size > MAX_FILE_BYTES) msg = `"${f.name}" is larger than 10 MB.`
      else if (f.size === 0) msg = `"${f.name}" is empty.`
      else if (next.length >= MAX_FILES) msg = `You can attach up to ${MAX_FILES} files.`
      else next.push(f)
    }
    setFiles(next)
    setProblem(msg)
  }

  async function send() {
    if (!canSend) return
    try {
      await onSend({ body: markdown, files })
    } catch {
      return // the parent shows the error; keep the draft
    }
    setFiles([])
    setProblem('')
    setResetKey((k) => k + 1)
  }

  function onDrop(e: DragEvent) {
    e.preventDefault()
    setDragging(false)
    addFiles(e.dataTransfer.files)
  }

  return (
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- drop zone for the mouse; "Attach file" is the keyboard path
    <div
      onDragOver={(e) => {
        e.preventDefault()
        setDragging(true)
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={onDrop}
      className={dragging ? 'rounded-xl outline-2 outline-dashed outline-brand-600' : ''}
    >
      <RichEditor label={label} placeholder={placeholder} onChange={setMarkdown} onSubmit={() => void send()} resetKey={resetKey} focusOnMount={focusOnMount} />
      {files.length > 0 && (
        <ul aria-label="Attachments" className="mt-2 flex flex-wrap gap-2">
          {files.map((f, i) => (
            <Chip key={`${f.name}-${i}`} file={f} onRemove={() => setFiles(files.filter((_, j) => j !== i))} />
          ))}
        </ul>
      )}
      {(problem || error || tooLong) && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {tooLong ? `Messages can be up to ${MAX_BODY_CHARS.toLocaleString('en-US')} characters.` : problem || error}
        </p>
      )}
      <div className="mt-2 flex items-center justify-between gap-3">
        <div>
          <input
            ref={input}
            id={inputId}
            type="file"
            multiple
            className="sr-only"
            tabIndex={-1}
            aria-label="Attach files"
            onChange={(e) => {
              if (e.target.files) addFiles(e.target.files)
              e.target.value = ''
            }}
          />
          <button
            type="button"
            onClick={() => input.current?.click()}
            className="flex items-center gap-1.5 rounded-lg px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100"
          >
            <PaperclipIcon className="size-4" /> Attach file
          </button>
        </div>
        <button
          type="button"
          disabled={!canSend}
          onClick={() => void send()}
          className="rounded-xl bg-brand-600 px-5 py-2.5 font-semibold text-white hover:bg-brand-700 disabled:opacity-50"
        >
          {pending ? 'Sending…' : submitLabel}
        </button>
      </div>
    </div>
  )
}
