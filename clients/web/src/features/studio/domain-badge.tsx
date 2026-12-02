/** Shown when the seller has no verifiable domain (browser extension, mobile app, API-only). */
export function UnverifiedDomainBadge({ className = '' }: { className?: string }) {
  return (
    <span
      title="This product has no domain whose ownership Product Exit could verify"
      className={`rounded-full bg-amber-50 px-2.5 py-0.5 font-sans text-xs font-semibold text-amber-800 ${className}`}
    >
      Unverified domain
    </span>
  )
}
