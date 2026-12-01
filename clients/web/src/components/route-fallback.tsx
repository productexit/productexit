/** Shown while a lazy route chunk loads. Same waiting line as the auth gates. */
export function RouteFallback() {
  return (
    <p className="p-8 text-slate-500 animate-loading" aria-busy="true">
      Loading…
    </p>
  )
}
