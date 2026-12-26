import { useId, useRef, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { ProductLogo } from '../../components/product-logo'
import { bpsToText, centsToText, currencySymbol, moneyTextToCents, percentTextToBps, symbolPadding } from '../../lib/format'
import { assetTypeLabel, assetTypes, billingModelLabel, billingModels } from '../marketplace/labels'
import type { AssetType, BillingModel, Category } from '../marketplace/schemas'
import { CategoryField } from './category-field'
import { ChannelDetailsEditor } from './channel-editor'
import { ChannelRevenueReview } from './channel-review'
import { ConnectedSources } from './connected-sources'
import { useRemoveLogo, useUpdateProduct, useUpdateStats, useUploadLogo } from './api'
import { EditorShell, inputClass, Labeled, ListingCopyEditor, ServicesEditor } from './editors'
import { LinksEditor } from './links-editor'
import { MediaEditor } from './media-editor'
import { NdaEditor } from './nda-editor'
import type { StudioProduct } from './schemas'
import { TaglineHint } from './tagline-hint'

type Props = { product: StudioProduct; onDone: () => void }

const MAX_LOGO_BYTES = 2 << 20
const MAX_TRACTION = 6

function LogoEditor({ product, onDone }: Props) {
  const upload = useUploadLogo(product.id)
  const remove = useRemoveLogo(product.id)
  const fileInput = useRef<HTMLInputElement>(null)
  const [fileError, setFileError] = useState('')
  const id = useId()

  function onPick(file: File | undefined) {
    setFileError('')
    if (!file) return
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > MAX_LOGO_BYTES) {
      setFileError('Use a JPEG, PNG, or WebP image under 2 MB.')
      return
    }
    upload.mutate(file)
  }

  const error = fileError || upload.error?.message || remove.error?.message
  return (
    <div className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4">
      <div className="flex flex-wrap items-center gap-4">
        <ProductLogo name={product.name} logoUrl={product.logoUrl} />
        <div className="space-y-2">
          <label htmlFor={id} className="sr-only">Logo image</label>
          <input
            id={id}
            ref={fileInput}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            className="sr-only"
            onChange={(e) => {
              onPick(e.target.files?.[0])
              e.target.value = ''
            }}
          />
          <div className="flex flex-wrap gap-2">
            <button type="button" disabled={upload.isPending} onClick={() => fileInput.current?.click()}
              className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
              {upload.isPending ? 'Uploading…' : product.logoUrl ? 'Replace logo' : 'Upload logo'}
            </button>
            {product.logoUrl && (
              <button type="button" disabled={remove.isPending} onClick={() => remove.mutate(undefined)}
                className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60">
                Remove
              </button>
            )}
            <button type="button" onClick={onDone} className="rounded-lg px-4 py-2 text-sm font-semibold text-slate-600 hover:text-ink">
              Done
            </button>
          </div>
          <p className="text-sm text-slate-500">Square works best. JPEG, PNG or WebP, up to 2 MB.</p>
        </div>
      </div>
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
    </div>
  )
}

function DetailsEditor({ product, onDone }: Props) {
  const update = useUpdateProduct(product.id)
  const [name, setName] = useState(product.name)
  const [tagline, setTagline] = useState(product.tagline)
  const [website, setWebsite] = useState(product.websiteUrl ?? '')
  const [category, setCategory] = useState<Category>(product.category)
  const [billing, setBilling] = useState<BillingModel>(product.billingModel)
  const [stack, setStack] = useState(product.techStack.join(', '))
  const [assetType, setAssetType] = useState<AssetType>(product.assetType)
  const categoryId = useId()
  const channel = product.assetType === 'social_channel'
  const status = product.listing?.status
  // Like the stage, the type is fixed once the listing is submitted, and a channel is always a channel.
  const typeEditable = !channel && (status === undefined || status === 'draft' || status === 'withdrawn')

  return (
    <EditorShell
      pending={update.isPending}
      error={update.error}
      submitDisabled={name.trim() === ''}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        update.mutate(
          {
            name,
            tagline,
            category,
            ...(typeEditable && assetType !== product.assetType ? { assetType } : {}),
            ...(channel
              ? {}
              : {
                  websiteUrl: website.trim(),
                  billingModel: billing,
                  techStack: stack.split(',').map((t) => t.trim()).filter(Boolean),
                }),
          },
          { onSuccess: onDone },
        )
      }}
    >
      {typeEditable ? (
        <Labeled label="What you’re selling">
          {(id) => (
            <select id={id} value={assetType} onChange={(e) => setAssetType(e.target.value as AssetType)} className={inputClass}>
              {assetTypes.filter((t) => t !== 'social_channel').map((t) => <option key={t} value={t}>{assetTypeLabel(t)}</option>)}
            </select>
          )}
        </Labeled>
      ) : (
        <p className="text-sm text-slate-600">
          What you’re selling: <span className="font-semibold text-ink">{assetTypeLabel(product.assetType)}</span>.{' '}
          {channel ? 'To sell something else, start a new listing.' : 'This can’t change while you’re listed.'}
        </p>
      )}
      <Labeled label="Name">
        {(id) => <input id={id} required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} className={inputClass} />}
      </Labeled>
      <Labeled label="Tagline">
        {(id) => (
          <>
            <input id={id} maxLength={160} aria-describedby={`${id}-hint`} value={tagline}
              onChange={(e) => setTagline(e.target.value)} className={inputClass} />
            <TaglineHint id={`${id}-hint`} channel={channel} />
          </>
        )}
      </Labeled>
      {!channel && (
        <Labeled label="Website">
          {(id) => (
            <input id={id} type="url" maxLength={200} placeholder="https://yourproduct.com" value={website}
              onChange={(e) => setWebsite(e.target.value)} className={inputClass} />
          )}
        </Labeled>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <div>
          <label htmlFor={categoryId} className="text-sm font-medium text-slate-700">Category</label>
          <CategoryField id={categoryId} value={category} onChange={setCategory} />
        </div>
        {!channel && (
          <Labeled label="Billing model">
            {(id) => (
              <select id={id} value={billing} onChange={(e) => setBilling(e.target.value as BillingModel)} className={inputClass}>
                {billingModels.map((b) => <option key={b} value={b}>{billingModelLabel(b)}</option>)}
              </select>
            )}
          </Labeled>
        )}
      </div>
      {!channel && (
        <Labeled label="Tech stack (comma separated)">
          {(id) => <input id={id} placeholder="Next.js, Postgres, Stripe" value={stack} onChange={(e) => setStack(e.target.value)} className={inputClass} />}
        </Labeled>
      )}
    </EditorShell>
  )
}

type TractionDraft = { label: string; value: string }

function StatsEditor({ product, onDone }: Props) {
  const currency = product.listing?.currency ?? 'USD'
  const update = useUpdateStats(product.id)
  const s = product.stats
  const revenue = product.stage === 'post_revenue'
  const [mrr, setMrr] = useState(centsToText(s.mrrCents))
  const [trailing, setTrailing] = useState(centsToText(s.trailingRevenueCents))
  const [customers, setCustomers] = useState(s.payingCustomers === null ? '' : String(s.payingCustomers))
  const [churn, setChurn] = useState(bpsToText(s.churnBps))
  const [nrr, setNrr] = useState(bpsToText(s.nrrBps))
  const [churnedMrr, setChurnedMrr] = useState(centsToText(s.churnedMrrCents))
  const [newCustomers, setNewCustomers] = useState(s.newCustomers === null ? '' : String(s.newCustomers))
  const [marketing, setMarketing] = useState(centsToText(s.marketingSpendCents))
  const [costs, setCosts] = useState(centsToText(s.monthlyCostsCents))
  const [startedOn, setStartedOn] = useState(s.startedOn)
  const [traction, setTraction] = useState<TractionDraft[]>(
    s.traction.length > 0 ? s.traction.map((t) => ({ label: t.label, value: String(t.value) })) : [{ label: '', value: '' }],
  )
  const [formError, setFormError] = useState('')
  const setRow = (i: number, patch: Partial<TractionDraft>) =>
    setTraction(traction.map((r, j) => (j === i ? { ...r, ...patch } : r)))

  /** Blank means "no value"; text that doesn't parse is an error. */
  function optional<T>(label: string, text: string, parse: (t: string) => T | null): { ok: true; value: T | null } | { ok: false } {
    if (text.trim() === '') return { ok: true, value: null }
    const value = parse(text)
    if (value === null) {
      setFormError(`${label} isn't a valid number.`)
      return { ok: false }
    }
    return { ok: true, value }
  }

  function submit() {
    setFormError('')
    const int = (t: string) => (/^\d{1,9}$/.test(t.trim()) ? Number(t) : null)
    const fields = {
      mrr: optional('Monthly recurring revenue', mrr, moneyTextToCents),
      trailing: optional('Trailing 12-month revenue', trailing, moneyTextToCents),
      customers: optional('Paying customers', customers, int),
      churn: optional('Monthly churn', churn, percentTextToBps),
      nrr: optional('Net revenue retention', nrr, percentTextToBps),
      churnedMrr: optional('Churned MRR', churnedMrr, moneyTextToCents),
      newCustomers: optional('New customers', newCustomers, int),
      marketing: optional('Marketing spend', marketing, moneyTextToCents),
      costs: optional('Monthly costs', costs, moneyTextToCents),
    }
    if (Object.values(fields).some((f) => !f.ok)) return
    const value = <T,>(f: { ok: boolean; value?: T | null }): T | null => (f.ok ? (f.value ?? null) : null)

    const rows: { label: string; value: number }[] = []
    for (const r of traction) {
      if (r.label.trim() === '' && r.value.trim() === '') continue
      const n = int(r.value)
      if (r.label.trim() === '' || n === null) {
        setFormError('Each traction number needs a label and a whole number.')
        return
      }
      rows.push({ label: r.label.trim(), value: n })
    }
    update.mutate(
      {
        mrrCents: value(fields.mrr),
        trailingRevenueCents: value(fields.trailing),
        payingCustomers: value(fields.customers),
        churnBps: value(fields.churn),
        nrrBps: value(fields.nrr),
        churnedMrrCents: value(fields.churnedMrr),
        newCustomers: value(fields.newCustomers),
        marketingSpendCents: value(fields.marketing),
        monthlyCostsCents: value(fields.costs),
        startedOn,
        traction: rows,
      },
      { onSuccess: onDone },
    )
  }

  const money = (id: string, v: string, set: (v: string) => void) => (
    <div className="relative">
      <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(currency)}</span>
      <input id={id} inputMode="decimal" autoComplete="off" value={v} onChange={(e) => set(e.target.value)} className={`${inputClass} ${symbolPadding(currency)} font-mono`} />
    </div>
  )
  const plain = (id: string, v: string, set: (v: string) => void, suffix?: string) => (
    <div className="relative">
      <input id={id} inputMode="decimal" autoComplete="off" value={v} onChange={(e) => set(e.target.value)} className={`${inputClass} font-mono ${suffix ? 'pr-7' : ''}`} />
      {suffix && <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-slate-400">{suffix}</span>}
    </div>
  )

  return (
    <EditorShell
      pending={update.isPending}
      error={update.error ?? (formError ? new Error(formError) : null)}
      onCancel={onDone}
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <p className="text-sm text-slate-600">
        These fill the stat boxes buyers see at the top of your listing. Leave a field empty to hide its box. Numbers you enter are shown as self-reported.
      </p>
      {s.revenueFromConnector && (
        <p className="rounded-lg bg-brand-50 p-3 text-sm text-brand-800">
          Revenue figures come from your connected source, so what you enter for them here is not shown to buyers.
        </p>
      )}
      {revenue ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <Labeled label="Monthly recurring revenue">{(id) => money(id, mrr, setMrr)}</Labeled>
          <Labeled label="Trailing 12-month revenue">{(id) => money(id, trailing, setTrailing)}</Labeled>
          <Labeled label="Paying customers">{(id) => plain(id, customers, setCustomers)}</Labeled>
          <Labeled label="Monthly churn">{(id) => plain(id, churn, setChurn, '%')}</Labeled>
          <Labeled label="Net revenue retention">{(id) => plain(id, nrr, setNrr, '%')}</Labeled>
          <Labeled label="Churned MRR this month (optional)">{(id) => money(id, churnedMrr, setChurnedMrr)}</Labeled>
          <Labeled label="New customers this month (optional)">{(id) => plain(id, newCustomers, setNewCustomers)}</Labeled>
          <Labeled label="Marketing spend this month (optional)">{(id) => money(id, marketing, setMarketing)}</Labeled>
        </div>
      ) : (
        <fieldset className="space-y-2">
          <legend className="text-sm font-medium text-slate-700">Traction (waitlist, beta users, GitHub stars…)</legend>
          {traction.map((r, i) => (
            <div key={i} className="grid grid-cols-[1fr_8rem_auto] gap-2">
              <input aria-label={`Traction ${i + 1} label`} placeholder="Label" maxLength={40} value={r.label}
                onChange={(e) => setRow(i, { label: e.target.value })} className={inputClass} />
              <input aria-label={`Traction ${i + 1} value`} placeholder="Number" inputMode="numeric" value={r.value}
                onChange={(e) => setRow(i, { value: e.target.value.replace(/[^\d]/g, '') })} className={`${inputClass} font-mono`} />
              <button type="button" onClick={() => setTraction(traction.filter((_, j) => j !== i))}
                className="px-2 text-sm text-slate-500 hover:text-red-700" aria-label={`Remove traction ${i + 1}`}>
                Remove
              </button>
            </div>
          ))}
          {traction.length < MAX_TRACTION && (
            <button type="button" onClick={() => setTraction([...traction, { label: '', value: '' }])} className="text-sm font-semibold text-brand-600">
              + Add number
            </button>
          )}
        </fieldset>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <Labeled label="Monthly costs">{(id) => money(id, costs, setCosts)}</Labeled>
        <Labeled label="Started on">
          {(id) => (
            <input id={id} type="date" required value={startedOn} max={new Date().toISOString().slice(0, 10)}
              onChange={(e) => setStartedOn(e.target.value)} className={inputClass} />
          )}
        </Labeled>
      </div>
      <p className="text-sm text-slate-500">
        Costs default to the total of your third-party accounts. The start date sets the listing's age.
      </p>
    </EditorShell>
  )
}

type SectionKey = 'logo' | 'media' | 'links' | 'details' | 'channel' | 'channel_review' | 'infra' | 'stats' | 'copy' | 'nda' | 'sources'

function linksDetail(p: StudioProduct): string {
  const n = p.socials.length + p.links.length
  return n > 0 ? `${n} link${n === 1 ? '' : 's'} on your listing.` : 'Add your GitHub, X, Instagram, Facebook, TikTok or YouTube, plus any labeled links.'
}

/** One-line summary for the listing editor's NDA row. */
function ndaDetail(p: StudioProduct): string {
  const { mode, hidden, pendingCount } = p.nda
  if (mode === 'none') return 'Off. Everything on your listing is public.'
  const which = mode === 'builtin' ? 'Product Exit’s NDA' : 'your own NDA'
  const pending = pendingCount > 0 ? ` ${pendingCount} waiting for your review.` : ''
  return `Buyers sign ${which} to see ${hidden.length} hidden section${hidden.length === 1 ? '' : 's'}.${pending}`
}

function mediaDetail(p: StudioProduct): string {
  const parts = [p.video ? 'Featured video' : '', p.images.length > 0 ? `${p.images.length} photo${p.images.length === 1 ? '' : 's'}` : '']
  const have = parts.filter(Boolean).join(' and ')
  return have ? `${have} on your listing.` : 'Add a featured video and photos. Listings with visuals stand out.'
}

function channelDetail(p: StudioProduct): string {
  return p.channel ? `${p.channel.niche}. Link, audience, monetization and revenue.` : 'Add the link, audience, monetization and revenue.'
}

/** Rows about a software product's code, billing and domain. A channel has none of them. */
const softwareOnly: readonly SectionKey[] = ['infra', 'stats', 'sources']
const channelOnly: readonly SectionKey[] = ['channel', 'channel_review']

function sourcesDetail(p: StudioProduct): string {
  const n = p.sources.filter((s) => !s.disconnectedAt).length
  return n > 0 ? `${n} source${n === 1 ? '' : 's'} connected.` : 'Connect your revenue and other services to verify your numbers.'
}

/**
 * Edit everything buyers see about a product: logo, name and details, the stat
 * boxes, and the description. Available on drafts and on live listings.
 */
export function ListingContentPanel({ product }: { product: StudioProduct }) {
  const [params] = useSearchParams()
  // Coming back from Stripe (?stripe=…), start on the sources so the outcome is visible.
  const [open, setOpen] = useState<SectionKey | null>(() => (params.has('stripe') ? 'sources' : null))
  const buttonId = (key: SectionKey) => `edit-${key}-${product.id}`
  const channel = product.assetType === 'social_channel'
  // The editor closes with the focused button inside it, so focus goes back to the row's own button.
  const close = () => {
    if (open) document.getElementById(buttonId(open))?.focus()
    setOpen(null)
  }
  const live = product.listing?.status === 'published'

  const allRows: { key: SectionKey; title: string; detail: string; editor: ReactNode }[] = [
    { key: 'logo', title: 'Logo', detail: product.logoUrl ? 'Shown on the marketplace and your listing.' : 'No logo yet. Buyers see your product’s initial.', editor: <LogoEditor product={product} onDone={close} /> },
    { key: 'media', title: 'Photos and video', detail: mediaDetail(product), editor: <MediaEditor product={product} onDone={close} /> },
    { key: 'links', title: 'Socials and links', detail: linksDetail(product), editor: <LinksEditor product={product} onDone={close} /> },
    { key: 'details', title: 'Name and details', detail: channel ? 'Name, tagline and category.' : 'What you’re selling, name, tagline, website, category, billing model and tech stack.', editor: <DetailsEditor product={product} onDone={close} /> },
    { key: 'channel', title: 'Channel details', detail: channelDetail(product), editor: <ChannelDetailsEditor product={product} onDone={close} /> },
    { key: 'channel_review', title: 'Revenue review', detail: 'Our staff check your revenue exports. Only they see the files.', editor: <ChannelRevenueReview product={product} /> },
    { key: 'infra', title: 'Tech & infrastructure', detail: 'The accounts and services that transfer with the sale, and what each costs per month.', editor: <ServicesEditor product={product} onDone={close} /> },
    { key: 'stats', title: 'Stats', detail: 'The numbers at the top of your listing, and its age.', editor: <StatsEditor product={product} onDone={close} /> },
    { key: 'copy', title: 'About and what’s included', detail: 'The description, why you’re selling, and what comes with the sale.', editor: <ListingCopyEditor product={product} onDone={close} /> },
    { key: 'nda', title: 'NDA', detail: ndaDetail(product), editor: <NdaEditor product={product} onDone={close} /> },
    { key: 'sources', title: 'Connected sources', detail: sourcesDetail(product), editor: <ConnectedSources product={product} /> },
  ]
  const rows = allRows.filter((row) => !(channel ? softwareOnly : channelOnly).includes(row.key))

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">{live ? 'Edit your listing' : 'Listing details'}</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        {!product.contentEditable
          ? product.listing?.status === 'sold'
            ? "This product was sold, so it can't be edited or relisted."
            : 'A deal is in progress or the auction has ended, so the listing is frozen for now.'
          : live
            ? 'Changes go live as soon as you save. Price, format and handover terms are locked while you’re listed.'
            : 'Everything buyers will see. You can keep editing after you list.'}
      </p>
      <ul className="mt-5 divide-y divide-slate-200 border-t border-slate-200">
        {rows.map((row) => (
          <li key={row.key} className="py-4">
            <div className="flex items-center gap-4">
              {row.key === 'logo' && <ProductLogo name={product.name} logoUrl={product.logoUrl} size="sm" />}
              <div className="min-w-0 flex-1">
                <p className="text-[17px] font-medium">{row.title}</p>
                <p className="text-sm text-slate-500">{row.detail}</p>
              </div>
              <button
                type="button"
                id={buttonId(row.key)}
                disabled={!product.contentEditable && row.key !== 'sources'}
                aria-label={`Edit ${row.title.toLowerCase()}`}
                aria-expanded={open === row.key}
                onClick={() => setOpen(open === row.key ? null : row.key)}
                className="press inline-flex h-9 shrink-0 items-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:border-slate-200 disabled:bg-slate-50 disabled:text-slate-400"
              >
                Edit
              </button>
            </div>
            {open === row.key && row.editor}
          </li>
        ))}
      </ul>
    </section>
  )
}
