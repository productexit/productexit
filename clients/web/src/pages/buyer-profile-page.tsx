import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { useBuyerProfile, useSaveBuyerProfile, useUploadProof, type BuyerProfileUpdate } from '../features/buyers/api'
import { buyerTypeLabel, buyerTypes, tierLabel } from '../features/buyers/labels'
import type { BuyerProfile, BuyerType, ProofState } from '../features/buyers/schemas'
import { billingModelLabel, billingModels, categories, categoryLabel } from '../features/marketplace/labels'
import type { BillingModel, Category } from '../features/marketplace/schemas'
import { dollarsToCents, money, shortDate } from '../lib/format'

const fieldClass =
  'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function centsField(value: string): number | null {
  const trimmed = value.trim()
  if (!trimmed) return null
  return dollarsToCents(trimmed)
}

function dollars(cents: number | null): string {
  if (cents === null) return ''
  return Math.round(cents / 100).toLocaleString('en-US')
}

function ProofPanel({ proof }: { proof: ProofState }) {
  const upload = useUploadProof()
  const tier = tierLabel(proof.tier)
  const [fileName, setFileName] = useState('')

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const file = new FormData(e.currentTarget).get('statement')
    if (!(file instanceof File) || file.size === 0) return
    const form = new FormData()
    form.set('statement', file)
    upload.mutate(form, { onSuccess: () => setFileName('') })
  }

  return (
    <section id="proof-of-funds" className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 className="text-xl font-bold">Proof of funds</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Upload a bank or brokerage statement. An admin sets a tier from it. Sellers see the tier, never the amount.
        A verified tier lasts 90 days, and the statement is deleted 30 days after review.
      </p>
      {proof.status === 'verified' && (
        <p className="mt-4 rounded-lg bg-emerald-50 p-3 text-sm text-emerald-900">
          Verified at {tier || 'your tier'}
          {proof.expiresAt ? ` until ${shortDate(proof.expiresAt)}` : ''}.
          {proof.pending ? ' A newer statement is waiting for review.' : ''}
        </p>
      )}
      {proof.status === 'pending' && (
        <p className="mt-4 rounded-lg bg-amber-50 p-3 text-sm text-amber-900">Your statement is waiting for review.</p>
      )}
      {proof.status === 'rejected' && (
        <p role="alert" className="mt-4 rounded-lg bg-red-50 p-3 text-sm text-red-800">
          Rejected{proof.rejectionReason ? `: ${proof.rejectionReason}` : '.'} Upload a new statement to try again.
        </p>
      )}
      {proof.status === 'expired' && (
        <p className="mt-4 rounded-lg bg-orange-50 p-3 text-sm text-orange-900">
          Your {tier || 'verified'} proof of funds has expired. Upload a new statement.
        </p>
      )}
      <form onSubmit={onSubmit} className="mt-4 space-y-3">
        <label className="block text-sm font-medium" htmlFor="statement">Statement (PDF or image, up to 10 MB)</label>
        <input
          id="statement"
          name="statement"
          type="file"
          accept="application/pdf,image/png,image/jpeg,image/gif,image/webp"
          className="block w-full text-sm"
          onChange={(e) => setFileName(e.target.files?.[0]?.name ?? '')}
        />
        {upload.isError && <p role="alert" className="text-sm text-red-700">{upload.error.message}</p>}
        <button
          type="submit"
          disabled={upload.isPending || !fileName}
          className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
        >
          {upload.isPending ? 'Uploading…' : 'Upload statement'}
        </button>
      </form>
    </section>
  )
}

function ProfileForm({ profile }: { profile: BuyerProfile }) {
  const save = useSaveBuyerProfile()
  const [buyerType, setBuyerType] = useState<BuyerType>(profile.buyerType)
  const [companyName, setCompanyName] = useState(profile.companyName)
  const [about, setAbout] = useState(profile.about)
  const [budgetMin, setBudgetMin] = useState(dollars(profile.budgetMinCents))
  const [budgetMax, setBudgetMax] = useState(dollars(profile.budgetMaxCents))
  const [minMrr, setMinMrr] = useState(dollars(profile.minMrrCents))
  const [maxMrr, setMaxMrr] = useState(dollars(profile.maxMrrCents))
  const [acquisitions, setAcquisitions] = useState(profile.acquisitionsCount === null ? '' : String(profile.acquisitionsCount))
  const [linkedinUrl, setLinkedinUrl] = useState(profile.linkedinUrl)
  const [websiteUrl, setWebsiteUrl] = useState(profile.websiteUrl)
  const [pickedCategories, setPickedCategories] = useState<Category[]>(profile.categories)
  const [pickedModels, setPickedModels] = useState<BillingModel[]>(profile.businessModels)
  const [openToInvitations, setOpenToInvitations] = useState(profile.openToInvitations)
  const [localError, setLocalError] = useState('')

  function toggleCategory(category: Category) {
    setPickedCategories((current) =>
      current.includes(category) ? current.filter((c) => c !== category) : [...current, category],
    )
  }

  function toggleModel(model: BillingModel) {
    setPickedModels((current) => (current.includes(model) ? current.filter((m) => m !== model) : [...current, model]))
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (buyerType === '') {
      setLocalError('Choose the kind of buyer you are.')
      return
    }
    const budgetMinCents = centsField(budgetMin)
    const budgetMaxCents = centsField(budgetMax)
    const minMrrCents = centsField(minMrr)
    const maxMrrCents = centsField(maxMrr)
    if (budgetMin.trim() && budgetMinCents === null) {
      setLocalError('Enter the minimum budget in dollars.')
      return
    }
    if (budgetMax.trim() && budgetMaxCents === null) {
      setLocalError('Enter the maximum budget in dollars.')
      return
    }
    if (minMrr.trim() && minMrrCents === null) {
      setLocalError('Enter the minimum MRR in dollars.')
      return
    }
    if (maxMrr.trim() && maxMrrCents === null) {
      setLocalError('Enter the maximum MRR in dollars.')
      return
    }
    if (budgetMinCents !== null && budgetMaxCents !== null && budgetMinCents > budgetMaxCents) {
      setLocalError('The minimum budget can’t be higher than the maximum.')
      return
    }
    if (minMrrCents !== null && maxMrrCents !== null && minMrrCents > maxMrrCents) {
      setLocalError('The minimum MRR can’t be higher than the maximum.')
      return
    }
    const acquisitionsCount = acquisitions.trim() === '' ? null : Number(acquisitions)
    if (acquisitionsCount !== null && (!Number.isInteger(acquisitionsCount) || acquisitionsCount < 0 || acquisitionsCount > 1000)) {
      setLocalError('Acquisitions must be a whole number from 0 to 1,000.')
      return
    }
    setLocalError('')
    const input: BuyerProfileUpdate = {
      buyerType,
      companyName: companyName.trim(),
      about: about.trim(),
      budgetMinCents,
      budgetMaxCents,
      currency: 'USD',
      categories: pickedCategories,
      businessModels: pickedModels,
      minMrrCents,
      maxMrrCents,
      acquisitionsCount,
      linkedinUrl: linkedinUrl.trim(),
      websiteUrl: websiteUrl.trim(),
      openToInvitations,
    }
    save.mutate(input)
  }

  return (
    <form onSubmit={onSubmit} className="space-y-6 rounded-2xl border border-slate-200 bg-white p-6">
      <div>
        <div className="flex items-baseline justify-between gap-3">
          <h2 className="text-xl font-bold">What you buy</h2>
          <p className="text-sm font-semibold text-slate-600">{profile.completeness}% complete</p>
        </div>
        <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-100" role="meter" aria-valuenow={profile.completeness} aria-valuemin={0} aria-valuemax={100} aria-label="Profile completeness">
          <div className="h-full bg-brand-600" style={{ width: `${profile.completeness}%` }} />
        </div>
      </div>

      <div>
        <label htmlFor="buyer-type" className="text-sm font-medium">Buyer type</label>
        <select id="buyer-type" value={buyerType} onChange={(e) => setBuyerType(e.target.value as BuyerType)} className={fieldClass}>
          <option value="">Choose one</option>
          {buyerTypes.map((type) => (
            <option key={type} value={type}>{buyerTypeLabel(type)}</option>
          ))}
        </select>
      </div>

      <div>
        <label htmlFor="company-name" className="text-sm font-medium">Company, fund, or search fund</label>
        <input id="company-name" value={companyName} maxLength={120} onChange={(e) => setCompanyName(e.target.value)} className={fieldClass} />
      </div>

      <div>
        <label htmlFor="buyer-about" className="text-sm font-medium">About you as a buyer</label>
        <textarea id="buyer-about" value={about} maxLength={2000} rows={5} onChange={(e) => setAbout(e.target.value)} className={fieldClass} />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <div>
          <label htmlFor="budget-min" className="text-sm font-medium">Minimum budget (USD)</label>
          <input id="budget-min" inputMode="numeric" value={budgetMin} onChange={(e) => setBudgetMin(e.target.value)} className={fieldClass} />
        </div>
        <div>
          <label htmlFor="budget-max" className="text-sm font-medium">Maximum budget (USD)</label>
          <input id="budget-max" inputMode="numeric" value={budgetMax} onChange={(e) => setBudgetMax(e.target.value)} className={fieldClass} />
        </div>
        <div>
          <label htmlFor="mrr-min" className="text-sm font-medium">Minimum MRR you’ll consider</label>
          <input id="mrr-min" inputMode="numeric" value={minMrr} onChange={(e) => setMinMrr(e.target.value)} className={fieldClass} />
        </div>
        <div>
          <label htmlFor="mrr-max" className="text-sm font-medium">Maximum MRR you’ll consider</label>
          <input id="mrr-max" inputMode="numeric" value={maxMrr} onChange={(e) => setMaxMrr(e.target.value)} className={fieldClass} />
        </div>
      </div>

      <fieldset>
        <legend className="text-sm font-medium">Categories</legend>
        <ul className="mt-2 flex flex-wrap gap-2">
          {categories.map((category) => (
            <li key={category}>
              <label className="flex items-center gap-2 rounded-lg border border-slate-200 px-3 py-1.5 text-sm">
                <input type="checkbox" checked={pickedCategories.includes(category)} onChange={() => toggleCategory(category)} />
                {categoryLabel(category)}
              </label>
            </li>
          ))}
        </ul>
      </fieldset>

      <fieldset>
        <legend className="text-sm font-medium">Business models</legend>
        <ul className="mt-2 flex flex-wrap gap-2">
          {billingModels.map((model) => (
            <li key={model}>
              <label className="flex items-center gap-2 rounded-lg border border-slate-200 px-3 py-1.5 text-sm">
                <input type="checkbox" checked={pickedModels.includes(model)} onChange={() => toggleModel(model)} />
                {billingModelLabel(model)}
              </label>
            </li>
          ))}
        </ul>
      </fieldset>

      <div>
        <label htmlFor="acquisitions" className="text-sm font-medium">Acquisitions you’ve completed</label>
        <input id="acquisitions" inputMode="numeric" value={acquisitions} onChange={(e) => setAcquisitions(e.target.value.replace(/[^\d]/g, ''))} className={fieldClass} />
      </div>

      <div>
        <label htmlFor="linkedin" className="text-sm font-medium">LinkedIn</label>
        <input id="linkedin" type="url" value={linkedinUrl} onChange={(e) => setLinkedinUrl(e.target.value)} placeholder="https://www.linkedin.com/in/…" className={fieldClass} />
      </div>
      <div>
        <label htmlFor="website" className="text-sm font-medium">Website</label>
        <input id="website" type="url" value={websiteUrl} onChange={(e) => setWebsiteUrl(e.target.value)} placeholder="https://" className={fieldClass} />
      </div>

      <div className="flex gap-3">
        <input
          id="open-to-invitations"
          type="checkbox"
          checked={openToInvitations}
          onChange={(e) => setOpenToInvitations(e.target.checked)}
          aria-describedby="open-to-invitations-detail"
          className="mt-1 size-4 accent-brand-700"
        />
        <div>
          <label htmlFor="open-to-invitations" className="text-sm font-semibold">Let sellers invite me to their listings</label>
          <p id="open-to-invitations-detail" className="text-sm text-slate-600">
            When a listing fits what you buy, its seller can send you an invitation, at most five a week. They don’t see who you are.{' '}
            <Link to="/account/invitations" className="font-semibold text-brand-700">Your invitations</Link>
          </p>
        </div>
      </div>

      {(localError || save.isError) && (
        <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{localError || save.error?.message}</p>
      )}
      {save.isSuccess && !save.isPending && <p role="status" className="text-sm font-semibold text-emerald-700">Saved. Your profile is {profile.completeness}% complete.</p>}

      <button type="submit" disabled={save.isPending} className="rounded-xl bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
        {save.isPending ? 'Saving…' : 'Save buyer profile'}
      </button>
      {profile.budgetMaxCents !== null && (
        <p className="text-sm text-slate-500">Budget up to {money(profile.budgetMaxCents, 'USD')} is what sellers see.</p>
      )}
    </form>
  )
}

/** The signed-in buyer's profile and proof of funds. */
export function BuyerProfilePage() {
  const profile = useBuyerProfile()
  if (profile.isPending) return <p className="mx-auto max-w-3xl px-6 py-16 text-slate-500">Loading…</p>
  if (profile.isError) {
    return <p role="alert" className="mx-auto max-w-3xl px-6 py-16 text-red-700">{profile.error.message}</p>
  }
  const data = profile.data
  return (
    <div className="mx-auto max-w-3xl space-y-6 px-6 py-12">
      <div>
        <h1 className="text-3xl font-bold">Buyer profile</h1>
        <p className="mt-2 text-slate-600">
          Sellers see this when you offer, bid, or sign an NDA. Your email stays private.{' '}
          <Link to="/profile" className="font-semibold text-brand-700">Edit your account profile</Link>
        </p>
      </div>
      <ProfileForm key={`${data.updatedAt ?? 'new'}-${data.completeness}-${data.proof.status}-${data.proof.pending}`} profile={data} />
      <ProofPanel proof={data.proof} />
    </div>
  )
}
