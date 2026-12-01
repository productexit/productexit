import { useEffect, useRef, useState } from 'react'
import { useTurnstileSiteKey } from '../platform/api'

const scriptURL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'

type RenderOptions = {
  sitekey: string
  action: string
  callback: (token: string) => void
  'expired-callback': () => void
  'error-callback': () => void
}

type TurnstileAPI = {
  ready?: (callback: () => void) => void
  render: (el: HTMLElement, options: RenderOptions) => string
  remove: (id: string) => void
}

declare global {
  interface Window {
    turnstile?: TurnstileAPI
  }
}

let loading: Promise<TurnstileAPI> | null = null

function ensureTurnstile(): Promise<TurnstileAPI> {
  if (window.turnstile) return Promise.resolve(window.turnstile)
  if (!loading) {
    loading = new Promise((resolve, reject) => {
      const script = document.createElement('script')
      script.src = scriptURL
      script.async = true
      script.onload = () => {
        if (window.turnstile) resolve(window.turnstile)
        else {
          loading = null
          reject(new Error('Turnstile did not load'))
        }
      }
      script.onerror = () => {
        loading = null
        reject(new Error('Turnstile did not load'))
      }
      document.head.appendChild(script)
    })
  }
  return loading
}

function whenReady(api: TurnstileAPI): Promise<TurnstileAPI> {
  const ready = api.ready
  if (!ready) return Promise.resolve(api)
  return new Promise((resolve) => ready(() => resolve(api)))
}

/**
 * Cloudflare Turnstile widget. Renders nothing when the site key is empty, so
 * development without keys keeps the forms unchanged. Pass a new `key` after a
 * failed submit: the token is single-use.
 *
 * `action` must match the server: signup, login, valuation, valuation_report, newsletter, waitlist.
 */
export function Turnstile({ action, onToken }: { action: string; onToken: (token: string) => void }) {
  const siteKey = useTurnstileSiteKey()
  const container = useRef<HTMLDivElement>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!siteKey) {
      onToken('')
      return
    }
    const el = container.current
    if (!el) return
    let cancelled = false
    let widgetId = ''
    onToken('')
    ensureTurnstile()
      .then(whenReady)
      .then((api) => {
        if (cancelled) return
        widgetId = api.render(el, {
          sitekey: siteKey,
          action,
          callback: (token) => onToken(token),
          'expired-callback': () => onToken(''),
          'error-callback': () => {
            onToken('')
            if (!cancelled) setFailed(true)
          },
        })
      })
      .catch(() => {
        if (!cancelled) setFailed(true)
      })
    return () => {
      cancelled = true
      if (widgetId && window.turnstile) window.turnstile.remove(widgetId)
    }
  }, [siteKey, action, onToken])

  if (!siteKey) return null
  return (
    <div>
      <div ref={container} data-testid="turnstile" />
      {failed && (
        <p role="alert" className="text-sm text-red-700">
          The bot check could not load. Refresh and try again.
        </p>
      )}
    </div>
  )
}
