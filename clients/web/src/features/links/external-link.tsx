import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Dialog } from '../../components/dialog'

/** Seconds the visitor sees the notice before the new tab opens. */
export const LEAVE_DELAY_SECONDS = 3

function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}

/**
 * Opens the site in a new tab and reports whether a tab opened. window.open with
 * noopener always returns null, so a blocked tab would look the same as an open
 * one. Instead this opens an empty tab, cuts its opener, and follows a
 * noreferrer link inside it (setting its location would send our address).
 */
function openTab(url: string): boolean {
  // The empty tab has our origin until it navigates, so only follow web addresses.
  if (!/^https?:/i.test(url)) return false
  const tab = window.open('about:blank', '_blank')
  if (!tab || tab.closed) return false
  tab.opener = null
  const link = tab.document.createElement('a')
  link.href = url
  link.rel = 'noopener noreferrer'
  tab.document.body.append(link)
  link.click()
  return true
}

function LeavingDialog({ url, onClose }: { url: string; onClose: () => void }) {
  const [seconds, setSeconds] = useState(LEAVE_DELAY_SECONDS)
  const [blocked, setBlocked] = useState(false)

  useEffect(() => {
    if (blocked) return
    const timer = window.setTimeout(() => {
      if (seconds > 1) {
        setSeconds(seconds - 1)
      } else if (openTab(url)) {
        onClose()
      } else {
        // Browsers may block a tab opened from a timer; the link below is the fallback.
        setSeconds(0)
        setBlocked(true)
      }
    }, 1000)
    return () => window.clearTimeout(timer)
  }, [seconds, blocked, url, onClose])

  return (
    <Dialog title="You’re leaving Product Exit" onClose={onClose}>
      <p className="text-[15px] leading-relaxed text-slate-700">
        This link is added by the seller and goes to a site we don’t control. Only continue if you trust it.
      </p>
      <p className="mt-3 rounded-lg bg-slate-50 px-3 py-2 font-mono text-sm break-all text-slate-700">{url}</p>
      <p role="status" className="mt-4 text-sm font-medium text-slate-600">
        {blocked
          ? `Your browser blocked the new tab. Use “Open ${hostOf(url)}” instead.`
          : `Opening ${hostOf(url)} in a new tab in ${seconds}…`}
      </p>
      <div className="mt-5 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          onClick={onClose}
          className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50"
        >
          Stay here
        </button>
        <a
          href={url}
          target="_blank"
          rel="noopener noreferrer nofollow ugc"
          onClick={onClose}
          className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft"
        >
          Open {hostOf(url)}
        </a>
      </div>
    </Dialog>
  )
}

/**
 * A link to another site. Clicking it shows a "you're leaving" notice, then
 * opens the destination in a new tab after a short countdown. The href stays
 * real, so copying the address and opening in a new tab still work.
 */
export function ExternalLink({ url, className, children }: { url: string; className?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  return (
    <>
      <a
        href={url}
        target="_blank"
        rel="noopener noreferrer nofollow ugc"
        className={className}
        onClick={(e) => {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
          e.preventDefault()
          setOpen(true)
        }}
      >
        {children}
      </a>
      {open && <LeavingDialog url={url} onClose={close} />}
    </>
  )
}
