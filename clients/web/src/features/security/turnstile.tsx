import { useEffect, useRef, useState } from 'react'
import { useTurnstileSiteKey } from '../platform/api'

const scriptURL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'

type RenderOptions = {
  sitekey: string
  action: string
  callback: (token: string) => void
  'expired-callback': () => void
  'error-callback': (code?: string) => void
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

/**
 * What to tell the visitor about a widget error. Codes:
 * https://developers.cloudflare.com/turnstile/troubleshooting/client-side-errors/error-codes/
 */
function failureMessage(code: string): string {
  // No code: the script itself did not load. 200500: its frame did not.
  if (code === '' || code === '200500') {
    return 'The bot check could not load. An ad blocker, VPN or firewall may be blocking it. Turn it off, then refresh and try again.'
  }
  if (code === '200100') return "The bot check failed. Check that your device's clock is right, then refresh and try again."
  if (code.startsWith('1106')) return 'The bot check timed out. Try it again, or refresh the page.'
  // Site key and domain settings: nothing the visitor does will help.
  if (code.startsWith('110') || code.startsWith('400')) {
    return 'The bot check is not working because of a problem on our side. Please try again later.'
  }
  return 'The bot check did not accept this browser. Turn off any VPN or ad blocker, or try a private window or another browser.'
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
  // Cloudflare's error code, '' when the script did not load, null when all is well.
  const [failure, setFailure] = useState<string | null>(null)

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
    // The script's load event means the API is usable. Never call
    // turnstile.ready(): Cloudflare throws from it when api.js is loaded
    // async, which is how ensureTurnstile loads it.
    ensureTurnstile()
      .then((api) => {
        if (cancelled) return
        widgetId = api.render(el, {
          sitekey: siteKey,
          action,
          callback: (token) => {
            // Cloudflare retries by itself, so an earlier error may be over.
            if (!cancelled) setFailure(null)
            onToken(token)
          },
          'expired-callback': () => onToken(''),
          'error-callback': (code) => {
            onToken('')
            if (!cancelled) setFailure(code ?? '')
          },
        })
      })
      .catch(() => {
        if (!cancelled) setFailure('')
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
      {failure !== null && (
        <p role="alert" className="text-sm text-red-700">
          {failureMessage(failure)}
          {failure !== '' && ` Error code: ${failure}`}
        </p>
      )}
    </div>
  )
}
