import { kindLabel, listingKinds, type ListingKind } from './kind'

/** Everything / Software / YouTube channels. */
export function KindTabs({ value, onChange }: { value: ListingKind; onChange: (kind: ListingKind) => void }) {
  return (
    <div role="group" aria-label="What to show" className="flex flex-wrap gap-2">
      {listingKinds.map((kind) => (
        <button
          key={kind}
          type="button"
          aria-pressed={kind === value}
          onClick={() => onChange(kind)}
          className={`min-h-11 rounded-lg border px-3 text-sm font-semibold sm:px-4 sm:text-[15px] ${
            kind === value ? 'border-ink bg-ink text-white' : 'border-slate-300 bg-white text-ink hover:border-slate-400'
          }`}
        >
          {kindLabel(kind)}
        </button>
      ))}
    </div>
  )
}
