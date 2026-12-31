/** Returns true to keep the Back or Forward that just happened from the router. */
type Guard = (e: PopStateEvent) => boolean

let guard: Guard | null = null

// Browsers call window's popstate listeners in the order they were added,
// whatever their capture flag. main.tsx imports this file so that this one is
// added before the router's; later, the page would already have been left.
window.addEventListener('popstate', (e) => {
  if (guard?.(e)) e.stopImmediatePropagation()
})

/** Asks `next` about every Back and Forward until the returned function is called. */
export function guardBack(next: Guard): () => void {
  guard = next
  return () => {
    if (guard === next) guard = null
  }
}
