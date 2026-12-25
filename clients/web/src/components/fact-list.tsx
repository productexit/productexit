import type { CopyFact } from '../lib/page-copy'

/** "Label: text" bullets. */
export function FactList({ facts, className = '' }: { facts: readonly CopyFact[]; className?: string }) {
  return (
    <ul className={`list-disc space-y-2 pl-5 leading-relaxed ${className}`}>
      {facts.map((f) => (
        <li key={f.label}><strong className="font-semibold text-ink">{f.label}:</strong> {f.text}</li>
      ))}
    </ul>
  )
}
