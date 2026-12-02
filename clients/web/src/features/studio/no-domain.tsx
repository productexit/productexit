import { useId, useState } from 'react'
import { useSetNoDomain } from './api'
import { noDomainKindSchema, type NoDomainKind, type StudioProduct } from './schemas'

const KIND_LABELS: Record<NoDomainKind, string> = {
  browser_extension: 'Browser extension',
  mobile_app: 'Mobile app',
  api_only: 'API-only product',
  other: 'Other (no website)',
}

/** Lets a seller skip domain verification for a product that has no domain. Listings then show an Unverified domain badge. */
export function NoDomainControl({ product }: { product: StudioProduct }) {
  const set = useSetNoDomain(product.id)
  const kind = product.noDomainKind
  const [choice, setChoice] = useState<NoDomainKind>(kind ?? 'browser_extension')
  const checkId = useId()
  const selectId = useId()
  const editable = product.contentEditable && (product.listing === null || product.listing.status === 'draft')

  return (
    <div className="mt-3 rounded-lg bg-slate-50 p-4">
      <div className="flex items-center gap-2">
        <input
          id={checkId}
          type="checkbox"
          className="size-4"
          checked={kind !== null}
          disabled={!editable || set.isPending}
          onChange={(e) => set.mutate(e.target.checked ? choice : null)}
        />
        <label htmlFor={checkId} className="text-[15px] font-medium text-slate-800">
          This product has no domain to verify
        </label>
      </div>
      <p className="mt-1 text-sm text-slate-600">
        For extensions, mobile apps and API-only products. The listing shows an Unverified domain badge instead of a verified domain.
      </p>
      <div className="mt-3">
        <label htmlFor={selectId} className="text-sm font-medium text-slate-700">
          Kind of product
        </label>
        <select
          id={selectId}
          className="mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px]"
          value={kind ?? choice}
          disabled={!editable || set.isPending}
          onChange={(e) => {
            const next = noDomainKindSchema.parse(e.target.value)
            setChoice(next)
            if (kind !== null) set.mutate(next)
          }}
        >
          {noDomainKindSchema.options.map((k) => (
            <option key={k} value={k}>
              {KIND_LABELS[k]}
            </option>
          ))}
        </select>
      </div>
      {set.error && (
        <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700">
          {set.error.message}
        </p>
      )}
    </div>
  )
}
