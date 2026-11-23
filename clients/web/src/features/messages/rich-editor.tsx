import { useEffect, useId, useRef, useState, type ClipboardEvent, type KeyboardEvent, type ReactNode } from 'react'
import { htmlToMarkdown, normalizeUrl } from './markdown'

type Props = {
  label: string
  placeholder?: string
  /** Called with the markdown for the current content ('' when empty). */
  onChange: (markdown: string) => void
  /** Ctrl/Cmd+Enter. */
  onSubmit?: () => void
  /** Change this to clear the editor. */
  resetKey?: number
  focusOnMount?: boolean
}

type Format = 'bold' | 'italic' | 'ul' | 'ol'

function exec(command: string, value?: string) {
  // execCommand is deprecated but is still the only cross-browser way to edit rich text in place.
  document.execCommand(command, false, value)
}

function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function ToolButton({ name, pressed, onClick, children }: { name: string; pressed?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={name}
      title={name}
      aria-pressed={pressed}
      // Keep the selection in the editor while the button is pressed.
      onMouseDown={(e) => e.preventDefault()}
      onClick={onClick}
      className={`flex size-8 items-center justify-center rounded-md text-sm hover:bg-slate-100 ${pressed ? 'bg-slate-200' : ''}`}
    >
      {children}
    </button>
  )
}

/**
 * A simple rich-text editor: people see bold, links and lists as they will
 * look, never markdown syntax. The content is converted to markdown on change.
 */
export function RichEditor({ label, placeholder, onChange, onSubmit, resetKey = 0, focusOnMount }: Props) {
  const ref = useRef<HTMLDivElement>(null)
  const saved = useRef<Range | null>(null)
  const linkInput = useRef<HTMLInputElement>(null)
  const labelId = useId()
  const urlId = useId()
  const [active, setActive] = useState<Record<Format, boolean>>({ bold: false, italic: false, ul: false, ol: false })
  const [linkOpen, setLinkOpen] = useState(false)
  const [linkError, setLinkError] = useState(false)

  useEffect(() => {
    if (ref.current) ref.current.innerHTML = ''
    onChange('')
    // onChange is intentionally not a dependency: only a new resetKey clears.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resetKey])

  useEffect(() => {
    if (focusOnMount) ref.current?.focus()
  }, [focusOnMount])

  useEffect(() => {
    if (linkOpen) linkInput.current?.focus()
  }, [linkOpen])

  useEffect(() => {
    const update = () => {
      const el = ref.current
      const sel = window.getSelection()
      if (!el || !sel?.anchorNode || !el.contains(sel.anchorNode) || typeof document.queryCommandState !== 'function') return
      setActive({
        bold: document.queryCommandState('bold'),
        italic: document.queryCommandState('italic'),
        ul: document.queryCommandState('insertUnorderedList'),
        ol: document.queryCommandState('insertOrderedList'),
      })
    }
    document.addEventListener('selectionchange', update)
    return () => document.removeEventListener('selectionchange', update)
  }, [])

  const emit = () => {
    if (ref.current) onChange(htmlToMarkdown(ref.current))
  }

  const run = (fn: () => void) => {
    ref.current?.focus()
    fn()
    emit()
  }

  const selectionInside = (): Range | null => {
    const sel = window.getSelection()
    if (!sel || sel.rangeCount === 0) return null
    const range = sel.getRangeAt(0)
    return ref.current?.contains(range.commonAncestorContainer) ? range : null
  }

  const toggleCode = () =>
    run(() => {
      const range = selectionInside()
      if (!range) return
      const text = range.toString()
      const html = `<code>${escapeHtml(text || 'code')}</code>`
      exec('insertHTML', html)
    })

  const openLink = () => {
    saved.current = selectionInside()?.cloneRange() ?? null
    setLinkError(false)
    setLinkOpen(true)
  }

  const applyLink = (input: string) => {
    const url = normalizeUrl(input)
    if (!url) {
      setLinkError(true)
      return
    }
    setLinkOpen(false)
    ref.current?.focus()
    const sel = window.getSelection()
    if (saved.current && sel) {
      sel.removeAllRanges()
      sel.addRange(saved.current)
    }
    const picked = sel?.toString() ?? ''
    if (picked) exec('createLink', url)
    else exec('insertHTML', `<a href="${escapeHtml(url)}">${escapeHtml(url)}</a>&nbsp;`)
    emit()
  }

  const onPaste = (e: ClipboardEvent<HTMLDivElement>) => {
    // Plain text only: pasted HTML drags in fonts, colors and layout from wherever it came from.
    e.preventDefault()
    const text = e.clipboardData.getData('text/plain')
    const url = /^\s*https?:\/\/\S+\s*$/.test(text) ? normalizeUrl(text) : null
    if (url && !window.getSelection()?.toString()) {
      exec('insertHTML', `<a href="${escapeHtml(url)}">${escapeHtml(url)}</a>&nbsp;`)
    } else {
      exec('insertText', text)
    }
    emit()
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const mod = e.metaKey || e.ctrlKey
    if (mod && e.key === 'Enter') {
      e.preventDefault()
      onSubmit?.()
    } else if (mod && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      openLink()
    }
  }

  return (
    <div className="rounded-xl border border-slate-300 focus-within:border-brand-600 focus-within:ring-2 focus-within:ring-brand-100">
      <span id={labelId} className="sr-only">
        {label}
      </span>
      <div role="toolbar" aria-label="Formatting" className="flex flex-wrap items-center gap-0.5 border-b border-slate-200 px-2 py-1.5">
        <ToolButton name="Bold" pressed={active.bold} onClick={() => run(() => exec('bold'))}>
          <span className="font-bold">B</span>
        </ToolButton>
        <ToolButton name="Italic" pressed={active.italic} onClick={() => run(() => exec('italic'))}>
          <span className="italic">I</span>
        </ToolButton>
        <ToolButton name="Link" onClick={openLink}>
          <span className="underline">Link</span>
        </ToolButton>
        <ToolButton name="Bulleted list" pressed={active.ul} onClick={() => run(() => exec('insertUnorderedList'))}>
          <span aria-hidden="true">•≡</span>
        </ToolButton>
        <ToolButton name="Numbered list" pressed={active.ol} onClick={() => run(() => exec('insertOrderedList'))}>
          <span aria-hidden="true">1.</span>
        </ToolButton>
        <ToolButton name="Quote" onClick={() => run(() => exec('formatBlock', 'blockquote'))}>
          <span aria-hidden="true">❝</span>
        </ToolButton>
        <ToolButton name="Code" onClick={toggleCode}>
          <span className="font-mono text-xs">{'</>'}</span>
        </ToolButton>
      </div>
      {linkOpen && (
        <form
          className="flex flex-wrap items-center gap-2 border-b border-slate-200 bg-slate-50 px-3 py-2"
          onSubmit={(e) => {
            e.preventDefault()
            applyLink(new FormData(e.currentTarget).get('url')?.toString() ?? '')
          }}
        >
          <label htmlFor={urlId} className="text-sm font-medium">
            Link address
          </label>
          <input
            id={urlId}
            name="url"
            ref={linkInput}
            autoComplete="off"
            inputMode="url"
            placeholder="example.com"
            aria-invalid={linkError}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.stopPropagation()
                setLinkOpen(false)
                ref.current?.focus()
              }
            }}
            className="min-w-0 flex-1 rounded-md border border-slate-300 px-2 py-1 text-sm focus:border-brand-600 focus:outline-none"
          />
          <button type="submit" className="rounded-md bg-ink px-3 py-1 text-sm font-semibold text-white">
            Add link
          </button>
          <button type="button" onClick={() => setLinkOpen(false)} className="rounded-md px-2 py-1 text-sm hover:bg-slate-200">
            Cancel
          </button>
          {linkError && (
            <p role="alert" className="basis-full text-sm text-red-700">
              Enter a web address, like example.com.
            </p>
          )}
        </form>
      )}
      <div
        ref={ref}
        role="textbox"
        aria-multiline="true"
        aria-labelledby={labelId}
        contentEditable
        tabIndex={0}
        suppressContentEditableWarning
        data-placeholder={placeholder}
        onInput={emit}
        onPaste={onPaste}
        onKeyDown={onKeyDown}
        className="rich-editor max-h-72 min-h-24 overflow-y-auto px-3 py-2.5 text-[15px] leading-relaxed focus:outline-none"
      />
    </div>
  )
}
