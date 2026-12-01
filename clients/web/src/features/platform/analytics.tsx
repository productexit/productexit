import { useEffect } from 'react'

/**
 * Sections that need an account or hold private data. Plausible is told to
 * skip them, so analytics only ever sees public pages.
 */
const PRIVATE_PATHS = ['/studio/**', '/deals/**', '/messages/**', '/admin/**', '/account/**', '/profile/**', '/reset-password', '/verify-email', '/newsletter/confirm']

const SCRIPT_ID = 'plausible-analytics'

/**
 * Loads Plausible (cookieless) when VITE_PLAUSIBLE_DOMAIN is set. It is mounted
 * only by the public layout, and the script excludes every private path, so
 * Studio, deal, message and admin pages are never measured.
 * If a tracker that sets cookies is ever added, the cookie notice must become
 * a consent banner (see AGENTS.md).
 */
export function Analytics() {
  useEffect(() => {
    const domain = import.meta.env.VITE_PLAUSIBLE_DOMAIN
    if (!domain || document.getElementById(SCRIPT_ID)) return
    const script = document.createElement('script')
    script.id = SCRIPT_ID
    script.defer = true
    script.dataset.domain = domain
    script.dataset.exclude = PRIVATE_PATHS.join(',')
    script.src = import.meta.env.VITE_PLAUSIBLE_SRC ?? 'https://plausible.io/js/script.js'
    document.head.appendChild(script)
  }, [])
  return null
}
