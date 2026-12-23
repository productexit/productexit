import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { amountHint, currencySymbol, centsToText, moneyKeystrokes, moneyTextToCents } from '../../lib/format'
import { handoverContract } from '../deals/contract'
import { SignatureFields } from '../deals/signature-field'
import { useSigning } from '../deals/signing'
import type { ProductService } from '../listing/schemas'
import { useReplaceServices, useUpdateListing, useUpdateProduct } from './api'
import type { StudioProduct } from './schemas'

export const inputClass =
  'w-full rounded-lg border border-slate-300 px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

type EditorProps = { product: StudioProduct; onDone: () => void }

export function EditorShell({
  onSubmit,
  onCancel,
  pending,
  error,
  submitDisabled = false,
  extra,
  children,
}: {
  onSubmit: (e: FormEvent<HTMLFormElement>) => void
  onCancel: () => void
  pending: boolean
  error: Error | null
  submitDisabled?: boolean
  extra?: ReactNode
  children: ReactNode
}) {
  return (
    <form
      onSubmit={(e) => {
        // The button stays focusable while saving, so a second press must do nothing.
        if (pending) e.preventDefault()
        else onSubmit(e)
      }}
      className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4"
    >
      {children}
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {error.message}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <button type="submit" disabled={submitDisabled} aria-disabled={pending} className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60 aria-disabled:opacity-60">
          {pending ? 'Saving…' : 'Save'}
        </button>
        <button type="button" onClick={onCancel} className="rounded-lg px-4 py-2 text-sm font-semibold text-slate-600 hover:text-ink">
          Cancel
        </button>
        {extra}
      </div>
    </form>
  )
}

export function Labeled({ label, children }: { label: string; children: (id: string) => ReactNode }) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">
        {label}
      </label>
      <div className="mt-1">{children(id)}</div>
    </div>
  )
}

export function RunbookEditor({ product, onDone }: EditorProps) {
  const update = useUpdateProduct(product.id)
  const [runbook, setRunbook] = useState(product.runbook)
  return (
    <EditorShell
      pending={update.isPending}
      error={update.error}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        update.mutate({ runbook }, { onSuccess: onDone })
      }}
    >
      <Labeled label="README and runbook">
        {(id) => (
          <textarea id={id} rows={6} maxLength={20000} value={runbook} onChange={(e) => setRunbook(e.target.value)}
            placeholder="How to deploy, bill and support customers" className={inputClass} />
        )}
      </Labeled>
    </EditorShell>
  )
}

type ServiceDraft = { layer: string; service: string; transfersAs: string; cost: string; costNote: string }

const toDraft = (s: ProductService): ServiceDraft => ({
  layer: s.layer,
  service: s.service,
  transfersAs: s.transfersAs,
  cost: centsToText(s.monthlyCostCents),
  costNote: s.costNote,
})
const emptyService: ServiceDraft = { layer: '', service: '', transfersAs: '', cost: '', costNote: '' }

export function ServicesEditor({ product, onDone }: EditorProps) {
  const currency = product.listing?.currency ?? 'USD'
  const replace = useReplaceServices(product.id)
  const [rows, setRows] = useState<ServiceDraft[]>(
    product.services.length > 0 ? product.services.map(toDraft) : [{ ...emptyService }],
  )
  const [costError, setCostError] = useState<Error | null>(null)
  const set = (i: number, patch: Partial<ServiceDraft>) => setRows(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))

  return (
    <EditorShell
      pending={replace.isPending}
      error={costError ?? replace.error}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        const unreadable = rows.findIndex((r) => (r.layer.trim() || r.service.trim()) && r.cost.trim() !== '' && moneyTextToCents(r.cost) === null)
        setCostError(unreadable < 0 ? null : new Error(`Service ${unreadable + 1}: ${amountHint}`))
        if (unreadable >= 0) {
          e.currentTarget.querySelector<HTMLInputElement>(`[data-cost="${unreadable}"]`)?.focus()
          return
        }
        const services = rows
          .filter((r) => r.layer.trim() || r.service.trim())
          .map((r) => ({
            layer: r.layer,
            service: r.service,
            transfersAs: r.transfersAs,
            monthlyCostCents: r.cost.trim() === '' ? null : moneyTextToCents(r.cost),
            costNote: r.costNote,
          }))
        replace.mutate(
          { services, none: services.length === 0 && product.noThirdPartyAccounts },
          { onSuccess: onDone },
        )
      }}
      extra={
        <button
          type="button"
          disabled={replace.isPending}
          aria-pressed={product.noThirdPartyAccounts}
          onClick={() => replace.mutate({ services: [], none: true }, { onSuccess: onDone })}
          className={`rounded-lg border px-3 py-2 text-sm font-semibold disabled:opacity-60 ${
            product.noThirdPartyAccounts
              ? 'border-brand-300 bg-brand-50 text-brand-800'
              : 'border-slate-300 bg-white text-ink hover:bg-slate-50'
          }`}
        >
          No third-party accounts
        </button>
      }
    >
      <p className="text-sm text-slate-600">Every account a buyer needs transferred, with what it costs each month.</p>
      <div className="space-y-2">
        {rows.map((r, i) => (
          <fieldset key={i} className="grid gap-2 sm:grid-cols-[7rem_1fr_1fr_6rem_auto]">
            <legend className="sr-only">Service {i + 1}</legend>
            <input aria-label={`Service ${i + 1} layer`} placeholder="Layer" value={r.layer} maxLength={40}
              onChange={(e) => set(i, { layer: e.target.value })} className={inputClass} />
            <input aria-label={`Service ${i + 1} name`} placeholder="Service" value={r.service} maxLength={80}
              onChange={(e) => set(i, { service: e.target.value })} className={inputClass} />
            <input aria-label={`Service ${i + 1} transfers as`} placeholder="Transfers as" value={r.transfersAs} maxLength={120}
              onChange={(e) => set(i, { transfersAs: e.target.value })} className={inputClass} />
            <input aria-label={`Service ${i + 1} monthly cost in ${currency}`} placeholder={`${currencySymbol(currency)}/mo`} inputMode="decimal" data-cost={i} value={r.cost}
              onChange={(e) => set(i, { cost: moneyKeystrokes(e.target.value) })} className={inputClass} />
            <button type="button" onClick={() => setRows(rows.filter((_, j) => j !== i))}
              className="px-2 text-sm text-slate-500 hover:text-red-700" aria-label={`Remove service ${i + 1}`}>
              Remove
            </button>
          </fieldset>
        ))}
      </div>
      <button type="button" onClick={() => setRows([...rows, { ...emptyService }])} className="text-sm font-semibold text-brand-600">
        + Add service
      </button>
    </EditorShell>
  )
}

export function ListingCopyEditor({ product, onDone }: EditorProps) {
  const updateProduct = useUpdateProduct(product.id)
  const updateListing = useUpdateListing(product.id)
  const [description, setDescription] = useState(product.description)
  const [reason, setReason] = useState(product.listing?.saleReason ?? '')
  const [inclusions, setInclusions] = useState((product.listing?.inclusions ?? []).join('\n'))

  const channel = product.assetType === 'social_channel'

  return (
    <EditorShell
      pending={updateProduct.isPending || updateListing.isPending}
      error={updateProduct.error ?? updateListing.error}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        updateProduct.mutate(
          { description },
          {
            onSuccess: () =>
              updateListing.mutate(
                { saleReason: reason, inclusions: inclusions.split('\n').map((s) => s.trim()).filter(Boolean) },
                { onSuccess: onDone },
              ),
          },
        )
      }}
    >
      <Labeled label={channel ? 'About the channel' : 'About the product'}>
        {(id) => <textarea id={id} rows={4} maxLength={10000} value={description} onChange={(e) => setDescription(e.target.value)} className={inputClass} />}
      </Labeled>
      <Labeled label="Why you are selling">
        {(id) => <textarea id={id} rows={3} maxLength={4000} value={reason} onChange={(e) => setReason(e.target.value)} className={inputClass} />}
      </Labeled>
      <Labeled label="What's included (one per line)">
        {(id) => <textarea id={id} rows={4} value={inclusions} onChange={(e) => setInclusions(e.target.value)} className={inputClass} />}
      </Labeled>
    </EditorShell>
  )
}

export function HandoverTermsEditor({ product, onDone }: EditorProps) {
  const update = useUpdateListing(product.id)
  const [support, setSupport] = useState(String(product.listing?.supportDays ?? 30))
  const [nonCompete, setNonCompete] = useState(String(product.listing?.nonCompeteMonths ?? 12))
  const signing = useSigning(product.listing?.handoverSignedName ?? '')
  const supportDays = Number(support)
  const nonCompeteMonths = Number(nonCompete)
  return (
    <EditorShell
      pending={update.isPending}
      error={update.error}
      submitDisabled={!signing.ready}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        update.mutate(
          { supportDays, nonCompeteMonths, ...signing.body },
          { onSuccess: onDone },
        )
      }}
    >
      <p className="text-sm text-slate-600">
        These terms are a contract. Signing them here is required before the listing can publish. You and the buyer both sign this same contract again when an offer is accepted.
      </p>
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
      <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200 bg-white p-3 text-sm leading-relaxed text-slate-700">
        {handoverContract(product.name, supportDays, nonCompeteMonths)}
      </pre>
      <div className="grid gap-3 sm:grid-cols-2">
        <Labeled label="Post-sale support">
          {(id) => (
            <select id={id} value={support} onChange={(e) => setSupport(e.target.value)} className={inputClass}>
              {[0, 7, 14, 30, 60, 90].map((d) => (
                <option key={d} value={d}>{d === 0 ? 'None' : `${d} days`}</option>
              ))}
            </select>
          )}
        </Labeled>
        <Labeled label="Non-compete">
          {(id) => (
            <select id={id} value={nonCompete} onChange={(e) => setNonCompete(e.target.value)} className={inputClass}>
              {[0, 6, 12, 24, 36].map((m) => (
                <option key={m} value={m}>{m === 0 ? 'None' : `${m} months`}</option>
              ))}
            </select>
          )}
        </Labeled>
      </div>
      <SignatureFields signing={signing} />
    </EditorShell>
  )
}
