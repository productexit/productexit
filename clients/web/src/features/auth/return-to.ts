import type { Location } from 'react-router'

/**
 * Where to come back to after signing in: the whole address. The query can be
 * what opens the page (a listing's private ?share= key, a Stripe session id).
 */
export function returnTo(location: Pick<Location, 'pathname' | 'search' | 'hash'>): string {
  return location.pathname + location.search + location.hash
}
