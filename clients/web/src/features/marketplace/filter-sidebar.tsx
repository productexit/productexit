import { useId, useState, type ReactNode } from 'react'
import { currencySymbol, moneyKeystrokes, symbolPadding } from '../../lib/format'
import { usePublicSettings } from '../platform/api'
import { clearFilters, filterChips } from './filter-chips'
import { parseDollars, parsePercent, toggle, type MarketplaceFilters } from './filters'
import { isAllSoftware, kindOf, softwareTypes } from './kind'
import { assetTypeLabel, assetTypes, billingModelLabel, billingModels, categories, categoryLabel, categoryMatches, listingTypeLabel, listingTypes, stageLabel } from './labels'
import { stageSchema, type AssetType } from './schemas'

type Props = {
  filters: MarketplaceFilters
  onChange: (next: MarketplaceFilters) => void
  techStacks: string[]
  /** The currency used when the URL names none: the viewer's, or a guess from their locale. */
  displayCurrency?: string
}

function FilterGroup({ title, children }: { title: string; children: ReactNode }) {
  return (
    <fieldset className="mt-7 first:mt-0">
      <legend className="text-xs font-semibold tracking-wider text-slate-500 uppercase">{title}</legend>
      <div className="mt-2.5">{children}</div>
    </fieldset>
  )
}

function Checkbox({ label, checked, onChange }: { label: string; checked: boolean; onChange: () => void }) {
  return (
    <label className="flex cursor-pointer items-center gap-3 py-1.5 text-[15px] text-ink">
      <input
        type="checkbox"
        checked={checked}
        onChange={onChange}
        className="size-[18px] cursor-pointer rounded accent-brand-600"
      />
      {label}
    </label>
  )
}

/** Whole-dollar input that applies its value on blur or Enter, not on every keystroke. */
function PriceInput({
  label,
  placeholder,
  currency,
  value,
  onCommit,
}: {
  label: string
  placeholder: string
  currency: string
  value: number | null
  onCommit: (value: number | null) => void
}) {
  const id = useId()
  const [draft, setDraft] = useState(value === null ? '' : String(value))
  const commit = () => {
    const next = parseDollars(draft)
    setDraft(next === null ? '' : String(next))
    if (next !== value) onCommit(next)
  }

  return (
    <div className="min-w-0 flex-1">
      <label htmlFor={id} className="text-xs text-slate-500">
        {label}
      </label>
      <div className="relative mt-1">
        <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(currency)}</span>
        <input
          id={id}
          inputMode="decimal"
          autoComplete="off"
          placeholder={placeholder}
          value={draft}
          onChange={(e) => setDraft(moneyKeystrokes(e.target.value))}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit()
          }}
          className={`w-full rounded-lg border border-slate-300 py-2.5 pr-3 ${symbolPadding(currency)} text-[15px] placeholder:text-slate-400 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none`}
        />
      </div>
    </div>
  )
}

/** A percentage that applies on blur or Enter, like the price inputs. */
function PercentInput({ label, value, onCommit }: { label: string; value: number | null; onCommit: (value: number | null) => void }) {
  const id = useId()
  const [draft, setDraft] = useState(value === null ? '' : String(value))
  const commit = () => {
    const next = parsePercent(draft)
    setDraft(next === null ? '' : String(next))
    if (next !== value) onCommit(next)
  }
  return (
    <div className="mt-2 first:mt-0">
      <label htmlFor={id} className="text-xs text-slate-500">
        {label}
      </label>
      <div className="relative mt-1">
        <input
          id={id}
          inputMode="decimal"
          autoComplete="off"
          placeholder="Any"
          value={draft}
          onChange={(e) => setDraft(e.target.value.replace(/[^\d.-]/g, ''))}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit()
          }}
          className="w-full rounded-lg border border-slate-300 py-2.5 pr-8 pl-3 text-[15px] placeholder:text-slate-400 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
        />
        <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-slate-400">%</span>
      </div>
    </div>
  )
}

export function FilterSidebar({ filters, onChange, techStacks, displayCurrency }: Props) {
  const set = (patch: Partial<MarketplaceFilters>) => onChange({ ...filters, ...patch })
  const [categoryQuery, setCategoryQuery] = useState('')
  const channelListings = usePublicSettings().data?.channelListingsEnabled ?? false
  // Channels stay in the list while one is selected, so a shared link's filter can be cleared.
  const kind = kindOf(filters.assetTypes)
  const allSoftware = isAllSoftware(filters.assetTypes)
  const visibleTypes = kind === 'software' && channelListings
    ? softwareTypes
    : assetTypes.filter((t) => t !== 'social_channel' || channelListings || filters.assetTypes.includes(t))
  // On the Software tab every software type is on, which shows as none picked: picking one narrows to it.
  const pickType = (t: AssetType) => {
    if (allSoftware) return set({ assetTypes: [t] })
    const next = toggle(filters.assetTypes, t)
    set({ assetTypes: next.length === 0 && kind === 'software' && channelListings ? [...softwareTypes] : next })
  }
  // Filters about code and SaaS figures never match a channel.
  const software = kind !== 'channel'
  const boundsCurrency = filters.currency || displayCurrency || 'USD'

  // Keep selected stacks visible even if they fall out of the facet list.
  const stackOptions = [...new Set([...techStacks, ...filters.techStack])]
  const visibleCategories = categories.filter(
    (category) => categoryMatches(category, categoryQuery) || filters.categories.includes(category),
  )

  return (
    <div>
      {software && <FilterGroup title="Type">
        {visibleTypes.map((t) => (
          <Checkbox
            key={t}
            label={assetTypeLabel(t)}
            checked={!allSoftware && filters.assetTypes.includes(t)}
            onChange={() => pickType(t)}
          />
        ))}
      </FilterGroup>}

      <FilterGroup title="Stage">
        {stageSchema.options.map((s) => (
          <Checkbox key={s} label={stageLabel(s)} checked={filters.stage === s} onChange={() => set({ stage: filters.stage === s ? null : s })} />
        ))}
      </FilterGroup>

      <FilterGroup title="Price">
        <CurrencyChoice value={filters.currency ?? displayCurrency ?? ''} onChange={(currency) => set({ currency })} />
        <div className="mt-2 flex gap-2">
          {/* key resets the draft when the URL changes (e.g. "Clear all"). */}
          <PriceInput
            key={`min-${filters.minPrice}`}
            label="Min"
            placeholder="0"
            currency={boundsCurrency}
            value={filters.minPrice}
            onCommit={(minPrice) => set({ minPrice })}
          />
          <PriceInput
            key={`max-${filters.maxPrice}`}
            label="Max"
            placeholder="Any"
            currency={boundsCurrency}
            value={filters.maxPrice}
            onCommit={(maxPrice) => set({ maxPrice })}
          />
        </div>
        {filters.minPrice !== null && filters.maxPrice !== null && filters.minPrice > filters.maxPrice && (
          <p role="alert" className="mt-2 text-sm text-red-700">
            Min price is higher than max price.
          </p>
        )}
      </FilterGroup>

      <FilterGroup title="Category">
        <input
          type="search"
          value={categoryQuery}
          onChange={(event) => setCategoryQuery(event.target.value)}
          placeholder="Find a category"
          aria-label="Find a category"
          className="mb-2 w-full rounded-lg border border-slate-300 px-3 py-2 text-[15px] placeholder:text-slate-400 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
        />
        {visibleCategories.map((c) => (
          <Checkbox
            key={c}
            label={categoryLabel(c)}
            checked={filters.categories.includes(c)}
            onChange={() => set({ categories: toggle(filters.categories, c) })}
          />
        ))}
        {visibleCategories.length === 0 && <p className="py-1.5 text-sm text-slate-500">No categories match.</p>}
      </FilterGroup>

      {software && <FilterGroup title="Billing model">
        {billingModels.map((b) => (
          <Checkbox
            key={b}
            label={billingModelLabel(b)}
            checked={filters.billingModels.includes(b)}
            onChange={() => set({ billingModels: toggle(filters.billingModels, b) })}
          />
        ))}
      </FilterGroup>}

      <FilterGroup title="Format">
        {listingTypes.map((t) => (
          <Checkbox
            key={t}
            label={listingTypeLabel(t)}
            checked={filters.listingType === t}
            onChange={() => set({ listingType: filters.listingType === t ? null : t })}
          />
        ))}
      </FilterGroup>

      {software && <FilterGroup title="Verification">
        <Checkbox
          label="Verified revenue only"
          checked={filters.revenueVerified}
          onChange={() => set({ revenueVerified: !filters.revenueVerified })}
        />
        <Checkbox
          label="Code scan passed"
          checked={filters.codeScanPassed}
          onChange={() => set({ codeScanPassed: !filters.codeScanPassed })}
        />
      </FilterGroup>}

      {software && <FilterGroup title="SaaS metrics">
        <PercentInput key={`churn-${filters.maxChurn}`} label="Churn at most (monthly)" value={filters.maxChurn} onCommit={(maxChurn) => set({ maxChurn })} />
        <PercentInput key={`nrr-${filters.minNrr}`} label="Net revenue retention at least" value={filters.minNrr} onCommit={(minNrr) => set({ minNrr })} />
        <PercentInput key={`growth-${filters.minGrowth}`} label="MRR growth at least (monthly)" value={filters.minGrowth} onCommit={(minGrowth) => set({ minGrowth })} />
        <PercentInput key={`margin-${filters.minMargin}`} label="Profit margin at least" value={filters.minMargin} onCommit={(minMargin) => set({ minMargin })} />
        <p className="mt-2 text-xs text-slate-500">Listings that keep their financials behind an NDA are left out when you use these.</p>
      </FilterGroup>}

      {software && stackOptions.length > 0 && (
        <FilterGroup title="Tech stack">
          <div className="flex flex-wrap gap-2">
            {stackOptions.map((tech) => {
              const active = filters.techStack.includes(tech)
              return (
                <button
                  key={tech}
                  type="button"
                  aria-pressed={active}
                  onClick={() => set({ techStack: toggle(filters.techStack, tech) })}
                  className={`rounded-full border px-3 py-1.5 text-sm transition ${
                    active
                      ? 'border-brand-600 bg-brand-50 font-medium text-brand-700'
                      : 'border-slate-300 text-ink hover:border-slate-400'
                  }`}
                >
                  {tech}
                </button>
              )
            })}
          </div>
        </FilterGroup>
      )}

      {filterChips(filters, boundsCurrency).length > 0 && (
        <button
          type="button"
          onClick={() => onChange(clearFilters(filters))}
          className="mt-7 text-sm font-semibold text-brand-600 hover:text-brand-800"
        >
          Clear all filters
        </button>
      )}
    </div>
  )
}

/** Which currency the price bounds are typed in. Only currencies listings can use are offered. */
function CurrencyChoice({ value, onChange }: { value: string; onChange: (currency: string) => void }) {
  const id = useId()
  const settings = usePublicSettings()
  const options = settings.data?.supportedCurrencies ?? []
  return (
    <label htmlFor={id} className="block text-sm text-slate-600">
      Prices in
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900"
      >
        {value !== '' && !options.includes(value) && <option value={value}>{value}</option>}
        {options.map((c) => (
          <option key={c} value={c}>{c}</option>
        ))}
      </select>
    </label>
  )
}
