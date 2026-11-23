/** Green check shown when a Checkr background check comes back clear. */
export function VerifiedBadge({ className = 'size-5', decorative = false }: { className?: string; decorative?: boolean }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white ${className}`}
      {...(decorative
        ? { 'aria-hidden': true as const }
        : { role: 'img' as const, 'aria-label': 'Background check clear', title: 'Background check clear' })}
    >
      <svg viewBox="0 0 20 20" className="size-[62%]" aria-hidden="true">
        <path fill="currentColor" d="M7.8 13.2 4.4 9.8 3.2 11l4.6 4.6L16.8 6.6 15.6 5.4z" />
      </svg>
    </span>
  )
}

/** Shield shown when Stripe Identity has verified the person's government ID. */
export function IdentityBadge({ className = 'size-5', decorative = false }: { className?: string; decorative?: boolean }) {
  return (
    <svg
      viewBox="0 0 20 20"
      className={`inline-block shrink-0 text-brand-600 ${className}`}
      {...(decorative
        ? { 'aria-hidden': true as const }
        : { role: 'img' as const, 'aria-label': 'Identity verified' })}
    >
      {!decorative && <title>Identity verified</title>}
      <path fill="currentColor" d="M10 1 2.75 3.9v5.35c0 4.45 3.08 8.2 7.25 9.75 4.17-1.55 7.25-5.3 7.25-9.75V3.9L10 1z" />
      <circle cx="10" cy="7.6" r="2.25" fill="#fff" />
      <path fill="#fff" d="M5.9 14.1c.6-2.05 2.2-3.25 4.1-3.25s3.5 1.2 4.1 3.25c-1.15 1.05-2.55 1.85-4.1 2.35-1.55-.5-2.95-1.3-4.1-2.35z" />
    </svg>
  )
}
