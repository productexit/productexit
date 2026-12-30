import { useEffect } from 'react'
import { guardBack } from '../../lib/back-guard'

const leave = () => window.confirm('Leave without saving your changes?')

/** React Router numbers each history entry, which tells how far a Back or Forward went. */
const entry = (state: unknown): number | null =>
  state && typeof state === 'object' && 'idx' in state && typeof state.idx === 'number' ? state.idx : null

/**
 * Asks before a link, Back, a reload or closing the tab throws away unsaved
 * changes. Links are caught at the document, so the admin menu is covered too.
 */
export function useUnsavedGuard(unsaved: boolean) {
  useEffect(() => {
    if (!unsaved) return
    const here = entry(window.history.state)

    const onClick = (e: MouseEvent) => {
      const link = e.target instanceof Element ? e.target.closest('a[href]') : null
      if (!link || link.getAttribute('target') === '_blank' || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
      if (leave()) return
      e.preventDefault()
      e.stopPropagation()
    }
    // The address has already changed by now. To stay, go back to it before the router hears of it.
    const stopGuarding = guardBack((e) => {
      const to = entry(e.state)
      if (here === null || to === null) return false
      if (to === here) return true // back at this page, which the router never left
      if (leave()) return false
      window.history.go(here - to)
      return true
    })
    const onUnload = (e: BeforeUnloadEvent) => e.preventDefault()
    document.addEventListener('click', onClick, true)
    window.addEventListener('beforeunload', onUnload)
    return () => {
      document.removeEventListener('click', onClick, true)
      stopGuarding()
      window.removeEventListener('beforeunload', onUnload)
    }
  }, [unsaved])
}
