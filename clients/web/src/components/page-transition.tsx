import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { useLocation, useNavigationType } from 'react-router'

const prefersReducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

/**
 * Fades and lifts the page in whenever the path changes, and starts new pages
 * at the top. Query-string changes (filters, selected product) don't count as
 * a new page, so they don't animate. The animation runs through the Web
 * Animations API, not a `key`, so the route tree is never remounted.
 */
export function PageTransition({ children, className }: { children: ReactNode; className?: string }) {
  const { pathname, hash } = useLocation()
  const navigationType = useNavigationType()
  const ref = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    // Back/forward keeps the browser's scroll position; hash links scroll themselves.
    if (navigationType !== 'POP' && !hash) window.scrollTo({ top: 0, behavior: 'instant' })

    const el = ref.current
    if (!el || typeof el.animate !== 'function' || prefersReducedMotion()) return
    const animation = el.animate(
      [
        { opacity: 0, translate: '0 6px' },
        { opacity: 1, translate: '0 0' },
      ],
      { duration: 280, easing: 'cubic-bezier(0.16, 1, 0.3, 1)' },
    )
    return () => animation.cancel()
    // Only the path matters: the hash and navigation type are read, not watched.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname])

  return (
    <div ref={ref} className={className}>
      {children}
    </div>
  )
}
