import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { assetTypes, billingModelLabel, billingModels } from '../marketplace/labels'
import type { AssetType, BillingModel, Category } from '../marketplace/schemas'
import { CategoryField } from './category-field'
import { useAutofill, useCreateProduct } from './api'
import { columnLabel } from './labels'
import { clearPrefill, prefillStats, readPrefill } from '../valuation/prefill'
import { usePublicSettings } from '../platform/api'
import { apiFetch } from '../../lib/api'
import { productResponseSchema } from './schemas'
import type { AutofillDraft, ProductStage } from './schemas'
import { TaglineHint } from './tagline-hint'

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

/**
 * The details to start from. A channel is Media until the seller says
 * otherwise, and the calculator's SaaS figures are not about it.
 */
function startingDetails(type: AssetType): Details {
  return type === 'social_channel' ? { ...emptyDetails, category: 'media' } : blankDetails()
}

/** What the seller already typed, kept when they go back and choose another type. */
function detailsForType(type: AssetType, typed: Details, typedFor: AssetType): Details {
  if ((type === 'social_channel') === (typedFor === 'social_channel')) return typed
  // A channel and a software product share only these; the other answers were defaults for the old type.
  return { ...startingDetails(type), name: typed.name, tagline: typed.tagline, description: typed.description }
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

/** The option's name and hint on the first step. */
function assetTypeChoice(type: AssetType): { title: string; hint: string } {
  switch (type) {
    case 'web_app':
      return { title: 'Web app or SaaS', hint: 'Customers sign in and use it in a browser.' }
    case 'mobile_app':
      return { title: 'Mobile app', hint: 'An iPhone or Android app, with its store listing.' }
    case 'browser_extension':
      return { title: 'Browser extension', hint: 'An add-on for Chrome, Firefox, Safari or Edge.' }
    case 'api':
      return { title: 'API', hint: 'Developers call it from their own software.' }
    case 'company':
      return { title: 'Whole company', hint: 'The legal entity and all it owns, sold as shares by default.' }
    case 'social_channel':
      return { title: 'YouTube channel', hint: 'The channel, its videos and its audience.' }
    case 'other':
      return { title: 'Other software', hint: 'A desktop app, plugin, script or anything else.' }
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

/** Whether the website step comes next, and whether a website is expected there. */
function websiteStep(type: AssetType): 'expected' | 'optional' | 'skipped' {
  switch (type) {
    case 'web_app':
    case 'company':
      return 'expected'
    case 'mobile_app':
    case 'browser_extension':
    case 'api':
      return 'optional'
    case 'social_channel':
    case 'other':
      return 'skipped'
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

/** Step one: what is being sold. It decides which questions follow. */
function TypeStep({ initial, onChoose, onCancel }: { initial: AssetType | null; onChoose: (type: AssetType) => void; onCancel: () => void }) {
  const settings = usePublicSettings()
  const [picked, setPicked] = useState(initial)
  const [error, setError] = useState('')
  const formRef = useRef<HTMLFormElement>(null)
  const id = useId()
  const options = assetTypes.filter((t) => t !== 'social_channel' || (settings.data?.channelListingsEnabled ?? false))

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (picked === null) {
      setError('Choose what you are selling.')
      formRef.current?.querySelector<HTMLElement>('input[type="radio"]')?.focus()
      return
    }
    onChoose(picked)
  }

  return (
    <form ref={formRef} onSubmit={submit} className="mt-5">
      <fieldset aria-describedby={error ? `${id}-error` : undefined}>
        <legend className="text-lg font-bold">What are you selling?</legend>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {options.map((type) => {
            const { title, hint } = assetTypeChoice(type)
            return (
              <label
                key={type}
                htmlFor={`${id}-${type}`}
                className="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-300 p-4 hover:border-slate-400 has-checked:border-brand-600 has-checked:bg-brand-50 has-focus-visible:ring-2 has-focus-visible:ring-brand-600"
              >
                <input
                  id={`${id}-${type}`}
                  type="radio"
                  name="assetType"
                  value={type}
                  checked={picked === type}
                  onChange={() => {
                    setPicked(type)
                    setError('')
                  }}
                  aria-labelledby={`${id}-${type}-title`}
                  aria-describedby={`${id}-${type}-hint`}
                  className="mt-1 size-4 shrink-0 accent-brand-600 focus:outline-none"
                />
                <span>
                  <span id={`${id}-${type}-title`} className="block font-semibold">{title}</span>
                  <span id={`${id}-${type}-hint`} className="mt-0.5 block text-sm text-slate-600">{hint}</span>
                </span>
              </label>
            )
          })}
        </div>
      </fieldset>
      {error && <p id={`${id}-error`} role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700">{error}</p>}
      <div className="mt-5 flex flex-wrap items-center gap-4 border-t border-slate-200 pt-5">
        <button type="submit" className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft">Continue</button>
        <button type="button" onClick={onCancel} className="font-semibold text-slate-600 hover:text-ink">Cancel</button>
      </div>
    </form>
  )
}

/** The choice made on the first step, and the way back to it. */
function ChosenType({ type, onChange }: { type: AssetType; onChange: () => void }) {
  return (
    <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[15px] text-slate-600">
      <span>Selling: <span className="font-semibold text-ink">{assetTypeChoice(type).title}</span></span>
      <button type="button" onClick={onChange} aria-label="Change what you are selling" className="font-semibold text-brand-600 hover:text-brand-800">
        Change
      </button>
    </p>
  )
}

/** Step two: a website to read, or skip straight to typing it in. */
function SourceStep({ optional, onDraft, onManual, onCancel }: {
  /** Apps, extensions and APIs often have no website, so going on without one is just as good. */
  optional: boolean
  onDraft: (d: AutofillDraft) => void
  onManual: () => void
  onCancel: () => void
}) {
  const autofill = useAutofill()
  const [url, setUrl] = useState('')
  const id = useId()

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (url.trim() && !autofill.isPending) autofill.mutate(url.trim(), { onSuccess: onDraft })
  }

  return (
    <form onSubmit={submit} className="mt-5">
      <label htmlFor={id} className="text-sm font-medium">{optional ? 'Its website (optional)' : "Your product's website"}</label>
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
        <button type="submit" disabled={!url.trim()} aria-disabled={autofill.isPending}
          className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60 aria-disabled:opacity-60">
          {autofill.isPending ? 'Reading site…' : 'Auto-fill'}
        </button>
      </div>
      <p className="mt-2 text-sm text-slate-500">
        We'll read the page for its name, tagline, description and the tech it runs on. You can change anything before saving.
        {optional && ' No website? Continue without one.'}
      </p>
      {autofill.error && <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700">{autofill.error.message}</p>}
      <div className="mt-5 flex flex-wrap items-center gap-4 border-t border-slate-200 pt-5">
        <button type="button" onClick={onManual} className="font-semibold text-brand-600 hover:text-brand-800">
          {optional ? 'Continue without a website' : 'Enter details manually'}
        </button>
        <button type="button" onClick={onCancel} className="font-semibold text-slate-600 hover:text-ink">Cancel</button>
      </div>
    </form>
  )
}

function DetailsStep({ assetType, initial, filled, onBack, onChangeType, onCreated, onCancel }: {
  assetType: AssetType
  initial: Details
  filled: Set<FilledKey>
  onBack: () => void
  onChangeType: (typed: Details) => void
  onCreated: (id: string) => void
  onCancel: () => void
}) {
  const create = useCreateProduct()
  const channel = assetType === 'social_channel'
  const [d, setD] = useState(initial)
  const [categoryError, setCategoryError] = useState('')
  const set = <K extends keyof Details>(key: K, value: Details[K]) => setD((prev) => ({ ...prev, [key]: value }))
  const ids = {
    website: useId(), name: useId(), tagline: useId(), description: useId(),
    category: useId(), billing: useId(), stage: useId(), stack: useId(),
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (create.isPending) return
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
        assetType,
        // A channel has none of these. The API needs a billing model and a stage, so it gets placeholders;
        // saving the channel's details sets the real stage.
        ...(channel
          ? { billingModel: 'subscription' as const, stage: 'pre_revenue' as const, techStack: [], websiteUrl: '' }
          : {
              billingModel: d.billingModel,
              stage: d.stage,
              techStack: d.techStack.split(',').map((t) => t.trim()).filter(Boolean),
              websiteUrl: d.websiteUrl.trim(),
            }),
      },
      {
        onSuccess: async (p) => {
          // Carry the calculator's figures into the new listing's stats, once.
          const prefill = channel ? null : readPrefill()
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
    <form onSubmit={submit} className="mt-3 grid gap-4 sm:grid-cols-2">
      <div className="text-[15px] text-slate-600 sm:col-span-2">
        <ChosenType type={assetType} onChange={() => onChangeType(d)} />
        {channel && <p className="mt-2">Start with the basics. Next you'll add the channel's link, audience and revenue.</p>}
        {assetType === 'company' && (
          <p className="mt-2">A whole company is sold as shares by default. You can also accept an asset sale on the listing's page.</p>
        )}
      </div>
      {filled.size > 0 && (
        <p className="rounded-lg bg-brand-50 p-3 text-[15px] text-brand-800 sm:col-span-2">
          Filled in from <span className="font-semibold">{hostOf(d.websiteUrl)}</span>. Check each field before you continue.{' '}
          <button type="button" onClick={onBack} className="font-semibold underline">Use a different site</button>
        </p>
      )}
      {!channel && (
        <div className="sm:col-span-2">
          <Label htmlFor={ids.website}>{websiteStep(assetType) === 'expected' ? 'Website' : 'Website (optional)'}</Label>
          <input id={ids.website} name="websiteUrl" type="url" maxLength={200} placeholder="https://yourproduct.com"
            value={d.websiteUrl} onChange={(e) => set('websiteUrl', e.target.value)} className={inputClass} />
        </div>
      )}
      <div className="sm:col-span-2">
        <Label htmlFor={ids.name} filled={filled.has('name')}>{channel ? 'Channel name' : 'Name'}</Label>
        <input id={ids.name} name="name" required maxLength={80} value={d.name} onChange={(e) => set('name', e.target.value)} className={inputClass} />
      </div>
      <div className="sm:col-span-2">
        <Label htmlFor={ids.tagline} filled={filled.has('tagline')}>Tagline</Label>
        <input id={ids.tagline} name="tagline" maxLength={160} aria-describedby={`${ids.tagline}-hint`} value={d.tagline}
          onChange={(e) => set('tagline', e.target.value)} className={inputClass} />
        <TaglineHint id={`${ids.tagline}-hint`} channel={channel} />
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
      {!channel && (
        <>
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
        </>
      )}
      {create.error && <p role="alert" className="text-sm text-red-700 sm:col-span-2">{create.error.message}</p>}
      <div className="flex flex-wrap gap-2 sm:col-span-2">
        <button type="submit" aria-disabled={create.isPending} className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-60">
          {create.isPending ? 'Creating…' : 'Create listing'}
        </button>
        {filled.size === 0 && !channel && (
          <button type="button" onClick={onBack} className="rounded-lg px-4 font-semibold text-brand-600 hover:text-brand-800">Auto-fill from a website</button>
        )}
        <button type="button" onClick={onCancel} className="rounded-lg px-4 font-semibold text-slate-600 hover:text-ink">Cancel</button>
      </div>
    </form>
  )
}

type Step =
  /** `typed` is what the seller had entered before going back to change the type. */
  | { kind: 'type'; chosen: AssetType | null; typed: { details: Details; filled: Set<FilledKey> } | null }
  | { kind: 'source'; assetType: AssetType }
  | { kind: 'details'; assetType: AssetType; details: Details; filled: Set<FilledKey> }

/** The heading that takes focus when a step opens. The first step's is its fieldset legend. */
function stepTitle(kind: 'source' | 'details'): string {
  switch (kind) {
    case 'source':
      return 'Start from its website'
    case 'details':
      return 'Details'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

/**
 * Start a listing: say what is being sold, read its website to pre-fill the
 * details or enter them by hand. Creates the product as a draft; the readiness
 * checklist takes it from there.
 */
export function NewListingForm({ onCreated, onCancel }: { onCreated: (id: string) => void; onCancel: () => void }) {
  const [step, setStep] = useState<Step>({ kind: 'type', chosen: null, typed: null })
  const sectionRef = useRef<HTMLElement>(null)
  // Each step replaces the last, so focus would fall to the page. Move it to
  // the new step's heading, or back to the chosen type.
  const shown = useRef(step.kind)
  useEffect(() => {
    if (shown.current === step.kind) return
    shown.current = step.kind
    sectionRef.current?.querySelector<HTMLElement>(step.kind === 'type' ? 'input[type="radio"]:checked' : '[data-step-title]')?.focus()
  }, [step.kind])

  function choose(assetType: AssetType) {
    if (step.kind !== 'type') return
    if (step.typed && step.chosen) {
      const details = detailsForType(assetType, step.typed.details, step.chosen)
      setStep({ kind: 'details', assetType, details, filled: details === step.typed.details ? step.typed.filled : new Set() })
    } else if (websiteStep(assetType) === 'skipped') {
      setStep({ kind: 'details', assetType, details: startingDetails(assetType), filled: new Set() })
    } else {
      setStep({ kind: 'source', assetType })
    }
  }

  return (
    <section ref={sectionRef} className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">New listing</h2>
      {step.kind !== 'type' && (
        <h3 data-step-title tabIndex={-1} className="mt-5 text-lg font-bold focus:outline-none">{stepTitle(step.kind)}</h3>
      )}
      {step.kind === 'type' ? (
        <TypeStep initial={step.chosen} onChoose={choose} onCancel={onCancel} />
      ) : step.kind === 'source' ? (
        <>
          <ChosenType type={step.assetType} onChange={() => setStep({ kind: 'type', chosen: step.assetType, typed: null })} />
          <SourceStep
            optional={websiteStep(step.assetType) === 'optional'}
            onDraft={(draft) => setStep({ kind: 'details', assetType: step.assetType, ...fromDraft(draft) })}
            onManual={() => setStep({ kind: 'details', assetType: step.assetType, details: startingDetails(step.assetType), filled: new Set() })}
            onCancel={onCancel}
          />
        </>
      ) : (
        <DetailsStep
          assetType={step.assetType}
          initial={step.details}
          filled={step.filled}
          onBack={() => setStep({ kind: 'source', assetType: step.assetType })}
          onChangeType={(details) => setStep({ kind: 'type', chosen: step.assetType, typed: { details, filled: step.filled } })}
          onCreated={onCreated}
          onCancel={onCancel}
        />
      )}
    </section>
  )
}
