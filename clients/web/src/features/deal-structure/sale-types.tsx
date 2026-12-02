import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { FormError, SubmitButton } from '../../components/form'
import { apiFetch } from '../../lib/api'

type SaleType = 'asset' | 'share'

/** Studio: which sale types the seller will take. A share sale starts on a letter of intent. */
export function SaleTypesCard({ productId, current, locked = false }: { productId: string; current: SaleType[]; locked?: boolean }) {
  const qc = useQueryClient()
  const [types, setTypes] = useState<SaleType[]>(current)
  const save = useMutation({
    mutationFn: (saleTypes: SaleType[]) =>
      apiFetch(`/api/v1/studio/products/${productId}/listing/sale-types`, z.undefined(), { method: 'PUT', body: { saleTypes } }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['studio'] }),
  })

  function toggle(t: SaleType) {
    setTypes((prev) => (prev.includes(t) ? prev.filter((x) => x !== t) : [...prev, t]))
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (locked) return
    save.mutate(types)
  }

  return (
    <form onSubmit={onSubmit} aria-labelledby="sale-types-heading" className="space-y-4 rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="sale-types-heading" className="text-lg font-bold">Sale types</h2>
      <p className="text-sm text-slate-600">
        Asset sales transfer the business's assets. Share sales transfer the company. A share sale needs a letter of intent and a
        disclosure from you.
      </p>
      <fieldset disabled={locked} className="flex flex-wrap gap-5 text-sm disabled:opacity-60">
        <legend className="sr-only">Sale types you accept</legend>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={types.includes('asset')} onChange={() => toggle('asset')} /> Asset sale
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={types.includes('share')} onChange={() => toggle('share')} /> Share sale
        </label>
      </fieldset>
      {types.length === 0 && <p role="alert" className="text-sm text-red-700">Choose at least one.</p>}
      <FormError error={save.error} />
      {locked && <p className="text-sm text-slate-600">This product was sold, so the sale type can't change.</p>}
      {save.isSuccess && <p role="status" className="text-sm text-green-800">Saved.</p>}
      {!locked && <SubmitButton pending={save.isPending}>Save sale types</SubmitButton>}
    </form>
  )
}
