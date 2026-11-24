import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { billingModelLabel, billingModels } from '../marketplace/labels'
import type { BillingModel, Category } from '../marketplace/schemas'
import { CategoryField } from './category-field'
import { useAutofill, useCreateProduct } from './api'
import { columnLabel } from './labels'
import { clearPrefill, prefillStats, readPrefill } from '../valuation/prefill'
import { apiFetch } from '../../lib/api'
import { productResponseSchema } from './schemas'
import type { AutofillDraft, ProductStage } from './schemas'

const inputClass =
  'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'
const stages: readonly ProductStage[] = ['building', 'pre_revenue', 'post_revenue']

type Details = {
  websiteUrl: string
  name: string
  tagline: string
  description: string
  category: Category | ''
  billingModel: BillingModel
  stage: ProductStage
  techStack: string
}

const emptyDetails: Details = {
  websiteUrl: '',
  name: '',
  tagline: '',
  description: '',
  category: '',
  billingModel: 'subscription',
  stage: 'pre_revenue',
  techStack: '',
}

/** A blank form, filled with what the visitor typed into the valuation calculator, if they did. */
function blankDetails(): Details {
  const prefill = readPrefill()
  if (!prefill) return emptyDetails
  return { ...emptyDetails, category: prefill.category, stage: prefill.mrrCents > 0 || prefill.ttmRevenueCents > 0 ? 'post_revenue' : emptyDetails.stage }
}

type FilledKey = 'name' | 'tagline' | 'description' | 'category' | 'billingModel' | 'techStack'

function fromDraft(d: AutofillDraft): { details: Details; filled: Set<FilledKey> } {
  const filled = new Set<FilledKey>()
  const mark = <T,>(key: FilledKey, value: T | null | undefined, fallback: T): T => {
    if (value === null || value === undefined || value === '') return fallback
    filled.add(key)
    return value
  }
  return {
    details: {
      ...blankDetails(),
      websiteUrl: d.websiteUrl,
      name: mark('name', d.name, ''),
      tagline: mark('tagline', d.tagline, ''),
      description: mark('description', d.description, ''),
      category: mark('category', d.category, blankDetails().category),
      billingModel: mark('billingModel', d.billingModel, emptyDetails.billingModel),
      techStack: mark('techStack', d.techStack.length > 0 ? d.techStack.join(', ') : null, ''),
    },
    filled,
  }
}

function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}

function Label({ htmlFor, children, filled }: { htmlFor: string; children: ReactNode; filled?: boolean }) {
  return (
    <label htmlFor={htmlFor} className="flex items-center gap-2 text-sm font-medium">
      {children}
      {filled && <span className="rounded-full bg-brand-50 px-2 text-xs font-semibold text-brand-700">from site</span>}
    </label>
  )
}

/** Step one: a website to read, or skip straight to typing it in. */
function SourceStep({ onDraft, onManual, onCancel }: { onDraft: (d: AutofillDraft) => void; onManual: () => void; onCancel: () => void }) {
  const autofill = useAutofill()
  const [url, setUrl] = useState('')
  const id = useId()

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (url.trim()) autofill.mutate(url.trim(), { onSuccess: onDraft })
  }

  return (
    <form onSubmit={submit} className="mt-5">
      <label htmlFor={id} className="text-sm font-medium">Your product's website</label>
      <div className="mt-1 flex flex-wrap gap-2">
        <input
          id={id}
          name="url"
          type="text"
          inputMode="url"
          autoComplete="url"
          placeholder="https://yourproduct.com"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          maxLength={200}
          className={`${inputClass.replace('mt-1 ', '')} min-w-0 flex-1 basis-64`}
        />
        <button type="submit" disabled={autofill.isPending || !url.trim()}
          className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {autofill.isPending ? 'Reading site…' : 'Auto-fill'}
        </button>
      </div>
      <p className="mt-2 text-sm text-slate-500">
        We'll read the page for its name, tagline, description and the tech it runs on. You can change anything before saving.
      </p>
      {autofill.error && <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700">{autofill.error.message}</p>}
      <div className="mt-5 flex flex-wrap items-center gap-4 border-t border-slate-200 pt-5">
        <button type="button" onClick={onManual} className="font-semibold text-brand-600 hover:text-brand-800">
          Enter details manually
        </button>
        <button type="button" onClick={onCancel} className="font-semibold text-slate-600 hover:text-ink">Cancel</button>
      </div>
    </form>
  )
}

function DetailsStep({ initial, filled, onBack, onCreated, onCancel }: {
  initial: Details
  filled: Set<FilledKey>
  onBack: () => void
  onCreated: (id: string) => void
  onCancel: () => void
}) {
  const create = useCreateProduct()
  const [d, setD] = useState(initial)
  const [categoryError, setCategoryError] = useState('')
  const set = <K extends keyof Details>(key: K, value: Details[K]) => setD((prev) => ({ ...prev, [key]: value }))
  const ids = {
    website: useId(), name: useId(), tagline: useId(), description: useId(),
    category: useId(), billing: useId(), stage: useId(), stack: useId(),
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (d.category === '') {
      setCategoryError('Choose a category.')
      return
    }
    setCategoryError('')
    create.mutate(
      {
        name: d.name,
        tagline: d.tagline,
        description: d.description,
        category: d.category,
        billingModel: d.billingModel,
        stage: d.stage,
        techStack: d.techStack.split(',').map((t) => t.trim()).filter(Boolean),
        websiteUrl: d.websiteUrl.trim(),
      },
      {
        onSuccess: async (p) => {
          // Carry the calculator's figures into the new listing's stats, once.
          const prefill = readPrefill()
          if (prefill) {
            clearPrefill()
            try {
              await apiFetch(`/api/v1/studio/products/${p.id}/stats`, productResponseSchema, { method: 'PUT', body: prefillStats(prefill) })
            } catch {
              // The listing exists; the seller can enter the numbers by hand.
            }
          }
          onCreated(p.id)
        },
      },
    )
  }

  return (
    <form onSubmit={submit} className="mt-5 grid gap-4 sm:grid-cols-2">
      {filled.size > 0 && (
        <p className="rounded-lg bg-brand-50 p-3 text-[15px] text-brand-800 sm:col-span-2">
          Filled in from <span className="font-semibold">{hostOf(d.websiteUrl)}</span>. Check each field before you continue.{' '}
          <button type="button" onClick={onBack} className="font-semibold underline">Use a different site</button>
        </p>
      )}
      <div className="sm:col-span-2">
        <Label htmlFor={ids.website}>Website</Label>
        <input id={ids.website} name="websiteUrl" type="url" maxLength={200} placeholder="https://yourproduct.com"
          value={d.websiteUrl} onChange={(e) => set('websiteUrl', e.target.value)} className={inputClass} />
      </div>
      <div className="sm:col-span-2">
        <Label htmlFor={ids.name} filled={filled.has('name')}>Name</Label>
        <input id={ids.name} name="name" required maxLength={80} value={d.name} onChange={(e) => set('name', e.target.value)} className={inputClass} />
      </div>
      <div className="sm:col-span-2">
        <Label htmlFor={ids.tagline} filled={filled.has('tagline')}>Tagline</Label>
        <input id={ids.tagline} name="tagline" maxLength={160} value={d.tagline} onChange={(e) => set('tagline', e.target.value)} className={inputClass} />
      </div>
      <div className="sm:col-span-2">
        <Label htmlFor={ids.description} filled={filled.has('description')}>Description</Label>
        <textarea id={ids.description} name="description" rows={4} maxLength={10000} value={d.description}
          onChange={(e) => set('description', e.target.value)} className={inputClass} />
      </div>
      <div>
        <Label htmlFor={ids.category} filled={filled.has('category')}>Category</Label>
        <CategoryField
          id={ids.category}
          value={d.category}
          onChange={(category) => {
            setCategoryError('')
            set('category', category)
          }}
        />
        {categoryError && <p role="alert" className="mt-1 text-sm text-red-700">{categoryError}</p>}
      </div>
      <div>
        <Label htmlFor={ids.billing} filled={filled.has('billingModel')}>Billing model</Label>
        <select id={ids.billing} name="billingModel" value={d.billingModel} onChange={(e) => set('billingModel', e.target.value as BillingModel)} className={inputClass}>
          {billingModels.map((b) => <option key={b} value={b}>{billingModelLabel(b)}</option>)}
        </select>
      </div>
      <div>
        <Label htmlFor={ids.stage}>Stage</Label>
        <select id={ids.stage} name="stage" value={d.stage} onChange={(e) => set('stage', e.target.value as ProductStage)} className={inputClass}>
          {stages.map((s) => <option key={s} value={s}>{columnLabel(s)}</option>)}
        </select>
      </div>
      <div>
        <Label htmlFor={ids.stack} filled={filled.has('techStack')}>Tech stack</Label>
        <input id={ids.stack} name="techStack" placeholder="Next.js, Postgres, Stripe" value={d.techStack}
          onChange={(e) => set('techStack', e.target.value)} className={inputClass} />
      </div>
      {create.error && <p role="alert" className="text-sm text-red-700 sm:col-span-2">{create.error.message}</p>}
      <div className="flex flex-wrap gap-2 sm:col-span-2">
        <button type="submit" disabled={create.isPending} className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {create.isPending ? 'Creating…' : 'Create listing'}
        </button>
        {filled.size === 0 && (
          <button type="button" onClick={onBack} className="rounded-lg px-4 font-semibold text-brand-600 hover:text-brand-800">Auto-fill from a website</button>
        )}
        <button type="button" onClick={onCancel} className="rounded-lg px-4 font-semibold text-slate-600 hover:text-ink">Cancel</button>
      </div>
    </form>
  )
}

/**
 * Start a listing: read the product's website to pre-fill the details, or
 * enter them by hand. Creates the product as a draft; the readiness checklist
 * takes it from there.
 */
export function NewListingForm({ onCreated, onCancel }: { onCreated: (id: string) => void; onCancel: () => void }) {
  const [step, setStep] = useState<{ kind: 'source' } | { kind: 'details'; details: Details; filled: Set<FilledKey> }>({ kind: 'source' })

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">New listing</h2>
      {step.kind === 'source' ? (
        <SourceStep
          onDraft={(draft) => setStep({ kind: 'details', ...fromDraft(draft) })}
          onManual={() => setStep({ kind: 'details', details: blankDetails(), filled: new Set() })}
          onCancel={onCancel}
        />
      ) : (
        <DetailsStep initial={step.details} filled={step.filled} onBack={() => setStep({ kind: 'source' })} onCreated={onCreated} onCancel={onCancel} />
      )}
    </section>
  )
}
