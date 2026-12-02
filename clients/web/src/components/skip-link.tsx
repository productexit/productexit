export const MAIN_CONTENT_ID = 'main-content'

/** First tab stop on every layout: jumps past the header and navigation. Hidden until focused. */
export function SkipLink() {
  return (
    <a
      href={`#${MAIN_CONTENT_ID}`}
      onClick={(e) => {
        // Move focus as well as scroll, so the next Tab starts inside the page.
        const main = document.getElementById(MAIN_CONTENT_ID)
        if (!main) return
        e.preventDefault()
        main.focus()
        main.scrollIntoView()
      }}
      className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[100] focus:rounded-lg focus:bg-ink focus:px-4 focus:py-2 focus:font-semibold focus:text-white focus:shadow-lg"
    >
      Skip to main content
    </a>
  )
}
