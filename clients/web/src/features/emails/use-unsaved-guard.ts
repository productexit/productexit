import { useEffect } from 'react'

/**
 * Asks before a link, a reload or closing the tab throws away unsaved changes.
 * Links are caught at the document, so the admin menu is covered too. The
 * browser's Back button inside the app is not.
 */
export function useUnsavedGuard(unsaved: boolean) {
  useEffect(() => {
    if (!unsaved) return
    const onClick = (e: MouseEvent) => {
      const link = e.target instanceof Element ? e.target.closest('a[href]') : null
      if (!link || link.getAttribute('target') === '_blank' || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
      if (window.confirm('Leave without saving your changes?')) return
      e.preventDefault()
      e.stopPropagation()
    }
    const onUnload = (e: BeforeUnloadEvent) => e.preventDefault()
    document.addEventListener('click', onClick, true)
    window.addEventListener('beforeunload', onUnload)
    return () => {
      document.removeEventListener('click', onClick, true)
      window.removeEventListener('beforeunload', onUnload)
    }
  }, [unsaved])
}
