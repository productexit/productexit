/** Five stars filled to the rounded rating, with the number as text for screen readers. */
export function Stars({ value, className = '' }: { value: number; className?: string }) {
  const filled = Math.round(value)
  return (
    <span className={`inline-flex text-amber-500 ${className}`} role="img" aria-label={`${value.toFixed(1)} out of 5`}>
      {[1, 2, 3, 4, 5].map((n) => (
        <span key={n} aria-hidden="true" className={n <= filled ? '' : 'text-slate-300'}>★</span>
      ))}
    </span>
  )
}

/** "4.8 (12)" with stars, or "No reviews yet". */
export function RatingSummary({ average, count }: { average: number | null; count: number }) {
  if (average === null || count === 0) return <span className="text-slate-500">No reviews yet</span>
  return (
    <span className="inline-flex items-center gap-1.5">
      <Stars value={average} />
      <span className="font-semibold">{average.toFixed(1)}</span>
      <span className="text-slate-500">({count} {count === 1 ? 'review' : 'reviews'})</span>
    </span>
  )
}
