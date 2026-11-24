/**
 * Where a listing visit came from, for the seller's analytics. The API counts a
 * visit when the listing is fetched, so the first fetch of each listing per tab
 * session says how the visitor arrived and later fetches (polling, refreshes
 * after a mutation) say `view=0` so they aren't counted again.
 */

function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return ''
  }
}

const landing = (() => {
  if (typeof window === 'undefined') return { path: '', ref: '', src: '' }
  const ref = hostOf(document.referrer)
  return {
    path: window.location.pathname,
    ref: ref && ref !== window.location.host ? ref : '',
    src: new URLSearchParams(window.location.search).get('src') ?? '',
  }
})()

let landingUsed = false
const counted = new Set<string>()

/** Query string to add to the listing request. `key` is the listing's short id. */
export function visitQuery(key: string, pathname = typeof window === 'undefined' ? '' : window.location.pathname): string {
  if (counted.has(key)) return '?view=0'
  counted.add(key)
  const params = new URLSearchParams()
  if (!landingUsed && pathname === landing.path) {
    // The page the visitor landed on: use how they got here.
    if (landing.ref) params.set('ref', landing.ref)
    if (landing.src) params.set('src', landing.src)
  } else {
    params.set('ref', 'internal')
  }
  landingUsed = true
  const q = params.toString()
  return q ? `?${q}` : ''
}
