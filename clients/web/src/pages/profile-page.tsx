import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { CheckIcon } from '../components/icons'
import { IdentityBadge, VerifiedBadge } from '../components/verified-badge'
import { useChangePassword } from '../features/account/api'
import { useCheckout } from '../features/billing/api'
import { useMe } from '../features/auth/api'
import { useShowBackgroundChecks } from '../features/platform/api'
import { minAboutLength, profileChecklist } from '../features/profile/checklist'
import {
  isCheckrURL,
  isStripeVerifyURL,
  profileName,
  useBackgroundCheckOffer,
  useRefreshIdentityVerification,
  useStartBackgroundCheck,
  useStartIdentityVerification,
  useUpdateProfile,
  useUploadAvatar,
  type BackgroundCheckOffer,
  type ProfileInput,
} from '../features/profile/api'
import { loadStoredPhoto, saveStoredPhoto, defaultSettings, type PhotoSettings } from '../features/profile/photo-edit'
import { PhotoEditor } from '../features/profile/photo-editor'
import { usStates } from '../features/profile/states'
import { initials } from '../lib/format'
import { formatMoney } from '../lib/money'
import type { BackgroundCheckStatus, KYCStatus, User } from '../lib/schemas'

const fieldClass =
  'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

const sectionClass = 'scroll-mt-24 rounded-2xl border border-slate-200 p-6'

const maxExpertise = 12

const profileTabs = [
  { id: 'profile', label: 'Profile' },
  { id: 'password', label: 'Password' },
] as const

type ProfileTab = (typeof profileTabs)[number]['id']

export function ProfilePage() {
  const me = useMe()
  const status = me.data?.backgroundCheckStatus
  const { refetch } = me
  useEffect(() => {
    if (status !== 'pending' && status !== 'suspended') return
    const id = window.setInterval(() => void refetch(), 15_000)
    return () => window.clearInterval(id)
  }, [status, refetch])

  if (me.isPending) return <p className="mx-auto max-w-2xl px-6 py-16 text-slate-500 animate-loading">Loading your profile…</p>
  if (me.isError || !me.data) {
    return (
      <p className="mx-auto max-w-2xl px-6 py-16 text-red-700" role="alert">
        {me.error instanceof Error ? me.error.message : 'Could not load your profile.'}
      </p>
    )
  }
  return <ProfileForm user={me.data} />
}

function ProfileForm({ user }: { user: User }) {
  const [params, setParams] = useSearchParams()
  const tab: ProfileTab = params.get('tab') === 'password' ? 'password' : 'profile'
  const update = useUpdateProfile()
  const upload = useUploadAvatar()

  function selectTab(next: ProfileTab) {
    setParams((prev) => {
      const updated = new URLSearchParams(prev)
      if (next === 'profile') updated.delete('tab')
      else updated.set('tab', next)
      return updated
    })
    document.getElementById(`${next}-tab`)?.focus()
  }
  const [saved, setSaved] = useState(false)
  const [draft, setDraft] = useState<ProfileInput>({
    firstName: user.firstName,
    lastName: user.lastName,
    email: user.email,
    about: user.about,
    expertise: user.expertise,
  })
  const [qualification, setQualification] = useState('')
  const [photoError, setPhotoError] = useState<string | null>(null)
  const [editing, setEditing] = useState<{ source: Blob; settings: PhotoSettings } | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const name = profileName({ ...user, firstName: draft.firstName, lastName: draft.lastName })
  const emailChanged = draft.email.trim().toLowerCase() !== user.email.toLowerCase()
  const clear = user.backgroundCheckStatus === 'clear'
  const identityVerified = user.kycStatus === 'verified'
  const showBackgroundChecks = useShowBackgroundChecks(user.backgroundCheckStatus)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSaved(false)
    update.mutate(emailChanged ? draft : { ...draft, currentPassword: undefined }, {
      onSuccess: () => {
        setSaved(true)
        setDraft((d) => ({ ...d, currentPassword: undefined }))
      },
    })
  }

  /** Reopens the editor on the original upload when this browser has it, else on the saved photo. */
  async function editExisting() {
    setPhotoError(null)
    if (!user.avatarUrl) return fileInput.current?.click()
    const stored = await loadStoredPhoto(user.id)
    if (stored) return setEditing({ source: stored.original, settings: stored.settings })
    try {
      const res = await fetch(user.avatarUrl)
      if (!res.ok) throw new Error()
      setEditing({ source: await res.blob(), settings: defaultSettings })
    } catch {
      setPhotoError('Could not open your current photo. Choose a new one instead.')
    }
  }

  function savePhoto(result: Blob, settings: PhotoSettings) {
    if (!editing) return
    const original = editing.source
    const form = new FormData()
    form.set('photo', result, 'photo.jpg')
    upload.mutate(form, {
      onSuccess: () => {
        void saveStoredPhoto(user.id, { original, settings })
        setEditing(null)
      },
    })
  }

  function addQualification() {
    const value = qualification.trim()
    if (!value || draft.expertise.includes(value) || draft.expertise.length >= maxExpertise) return
    setDraft({ ...draft, expertise: [...draft.expertise, value] })
    setQualification('')
  }

  return (
    <div className="mx-auto max-w-6xl px-6 py-12">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold">Set up your profile</h1>
          <p className="mt-2 text-slate-600">
            Buyers and sellers see your name, photo, bio, and qualifications. Your email stays private.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            to="/account/buyer-profile"
            className="rounded-md border border-slate-300 px-4 py-2 text-sm font-semibold text-slate-800 hover:bg-slate-50"
          >
            Buyer profile
          </Link>
          <Link
            to={`/u/${user.id}`}
            className="rounded-md border border-slate-300 px-4 py-2 text-sm font-semibold text-slate-800 hover:bg-slate-50"
          >
            View public profile
          </Link>
        </div>
      </div>

      <ProfileTabs tab={tab} onSelect={selectTab} />

      {tab === 'profile' ? (
      <div
        role="tabpanel"
        id="profile-panel"
        aria-labelledby="profile-tab"
        className="mt-8 grid gap-8 lg:grid-cols-[minmax(0,1fr)_340px] lg:items-start"
      >
        <aside className="lg:sticky lg:top-24 lg:order-last">
          <ProfileChecklist user={user} />
        </aside>

        <div className="min-w-0 space-y-6">
          <section id="profile-photo" className={sectionClass}>
            <h2 className="text-xl font-bold">Photo</h2>
            <div className="mt-4 flex items-center gap-4">
              <Avatar user={user} name={name} onEdit={editExisting} />
              <div>
                <p className="flex items-center gap-2 text-lg font-semibold">
                  {name || 'Your name'}
                  {identityVerified && <IdentityBadge />}
                  {clear && <VerifiedBadge />}
                </p>
                <p className="text-sm text-slate-500">People trust a real photo of you. Use a clear picture of your face.</p>
              </div>
            </div>
            <input
              ref={fileInput}
              type="file"
              name="photo"
              accept="image/jpeg,image/png,image/webp"
              className="sr-only"
              aria-label="Profile photo"
              tabIndex={-1}
              onChange={(e) => {
                const file = e.target.files?.[0]
                e.target.value = ''
                if (!file) return
                if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > 10 * 1024 * 1024) {
                  setPhotoError('Use a JPEG, PNG, or WebP photo under 10 MB.')
                  return
                }
                setPhotoError(null)
                upload.reset()
                setEditing({ source: file, settings: defaultSettings })
              }}
            />
            <div className="mt-4 flex gap-2">
              <button
                type="button"
                onClick={() => fileInput.current?.click()}
                className="rounded-md bg-slate-100 px-3 py-2 text-sm font-semibold text-slate-800 hover:bg-slate-200"
              >
                {user.avatarUrl ? 'Upload a new photo' : 'Upload a photo'}
              </button>
              {user.avatarUrl && (
                <button type="button" onClick={editExisting} className="rounded-md px-3 py-2 text-sm font-semibold text-brand-700 hover:bg-brand-50">
                  Adjust crop and filters
                </button>
              )}
            </div>
            {photoError && (
              <p role="alert" className="mt-2 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
                {photoError}
              </p>
            )}
            {editing && (
              <PhotoEditor
                source={editing.source}
                initial={editing.settings}
                saving={upload.isPending}
                error={upload.error?.message}
                onSave={savePhoto}
                onClose={() => {
                  upload.reset()
                  setEditing(null)
                }}
              />
            )}
          </section>

          <form onSubmit={onSubmit} className="space-y-6">
            <section id="profile-basics" className={sectionClass + ' space-y-4'}>
              <h2 className="text-xl font-bold">Basics</h2>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field
                  label="First name"
                  name="firstName"
                  autoComplete="given-name"
                  maxLength={80}
                  required
                  value={draft.firstName}
                  onChange={(e) => setDraft({ ...draft, firstName: e.target.value })}
                />
                <Field
                  label="Last name"
                  name="lastName"
                  autoComplete="family-name"
                  maxLength={80}
                  required
                  value={draft.lastName}
                  onChange={(e) => setDraft({ ...draft, lastName: e.target.value })}
                />
              </div>
              <Field
                label="Email"
                name="email"
                type="email"
                autoComplete="email"
                required
                value={draft.email}
                onChange={(e) => setDraft({ ...draft, email: e.target.value })}
              />
              {emailChanged && (
                <div className="space-y-2">
                  <Field
                    label="Current password"
                    name="currentPassword"
                    type="password"
                    autoComplete="current-password"
                    required
                    value={draft.currentPassword ?? ''}
                    onChange={(e) => setDraft({ ...draft, currentPassword: e.target.value })}
                  />
                  <p className="text-sm text-slate-500">
                    We'll send a confirmation link to the new address and a notice to your current one. Until you confirm,
                    you can't make offers, bid, message, or sign NDAs.
                  </p>
                </div>
              )}
            </section>

            <section id="profile-about" className={sectionClass + ' space-y-6'}>
              <h2 className="text-xl font-bold">About you</h2>
              <div>
                <label className="block text-sm font-medium text-slate-700">
                  About me
                  <textarea
                    name="about"
                    maxLength={2000}
                    rows={5}
                    value={draft.about}
                    onChange={(e) => setDraft({ ...draft, about: e.target.value })}
                    className={fieldClass}
                    placeholder="What you build, what you're looking for, and how you work."
                  />
                </label>
                <p className="mt-1 text-right text-xs text-slate-500">
                  {draft.about.trim().length} / {minAboutLength} characters recommended
                </p>
              </div>

              <fieldset id="profile-expertise" className="scroll-mt-24">
                <legend className="text-sm font-medium text-slate-700">My expertise</legend>
                <p className="mt-1 text-sm text-slate-500">List qualifications, such as skills, roles, or credentials. Up to {maxExpertise}.</p>
                {draft.expertise.length > 0 && (
                  <ul className="mt-3 flex flex-wrap gap-2">
                    {draft.expertise.map((item) => (
                      <li key={item} className="flex items-center gap-1 rounded-full bg-slate-100 py-1 pr-1 pl-3 text-sm">
                        {item}
                        <button
                          type="button"
                          className="rounded-full px-2 py-0.5 text-slate-500 hover:bg-slate-200 hover:text-slate-800"
                          aria-label={`Remove ${item}`}
                          onClick={() => setDraft({ ...draft, expertise: draft.expertise.filter((q) => q !== item) })}
                        >
                          ×
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
                <div className="mt-3 flex gap-2">
                  <input
                    aria-label="Add a qualification"
                    value={qualification}
                    maxLength={80}
                    onChange={(e) => setQualification(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') {
                        e.preventDefault()
                        addQualification()
                      }
                    }}
                    className={fieldClass + ' mt-0'}
                    placeholder="Full-stack engineering"
                  />
                  <button
                    type="button"
                    onClick={addQualification}
                    className="shrink-0 rounded-md border border-slate-300 px-4 font-semibold text-slate-800 hover:bg-slate-50"
                  >
                    Add
                  </button>
                </div>
              </fieldset>
            </section>

            <div className="space-y-3">
              <FormError error={update.error} />
              {saved && !update.isPending && <p className="text-sm font-medium text-emerald-700">Profile saved.</p>}
              <SubmitButton pending={update.isPending}>Save profile</SubmitButton>
            </div>
          </form>

          <IdentityPanel user={user} />

          {showBackgroundChecks && <CheckrPanel user={user} />}
        </div>
      </div>
      ) : (
      <div role="tabpanel" id="password-panel" aria-labelledby="password-tab" className="mt-8">
        <PasswordPanel />
      </div>
      )}
    </div>
  )
}

function ProfileTabs({ tab, onSelect }: { tab: ProfileTab; onSelect: (tab: ProfileTab) => void }) {
  function onKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    e.preventDefault()
    const index = profileTabs.findIndex((item) => item.id === tab)
    const delta = e.key === 'ArrowRight' ? 1 : -1
    const next = profileTabs[(index + delta + profileTabs.length) % profileTabs.length]
    if (next) onSelect(next.id)
  }

  return (
    <div role="tablist" aria-label="Profile sections" className="mt-8 flex gap-6 border-b border-slate-200">
      {profileTabs.map((item) => {
        const selected = tab === item.id
        return (
          <button
            key={item.id}
            type="button"
            role="tab"
            id={`${item.id}-tab`}
            aria-controls={`${item.id}-panel`}
            aria-selected={selected}
            tabIndex={selected ? 0 : -1}
            onKeyDown={onKeyDown}
            onClick={() => onSelect(item.id)}
            className={`-mb-px border-b-2 pb-3 text-sm font-semibold ${
              selected ? 'border-brand-700 text-brand-800' : 'border-transparent text-slate-500 hover:text-slate-800'
            }`}
          >
            {item.label}
          </button>
        )
      })}
    </div>
  )
}

function PasswordPanel() {
  return (
    <section className={sectionClass + ' max-w-xl'}>
      <h2 className="text-xl font-bold">Password</h2>
      <p className="mt-2 text-sm text-slate-600">At least 12 characters. Other browsers are signed out.</p>
      <PasswordForm />
    </section>
  )
}

function PasswordForm() {
  const change = useChangePassword()
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const [saved, setSaved] = useState(false)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSaved(false)
    if (newPassword !== confirmPassword) {
      setMismatch(true)
      return
    }
    setMismatch(false)
    change.mutate(
      { currentPassword, newPassword },
      {
        onSuccess: () => {
          setCurrentPassword('')
          setNewPassword('')
          setConfirmPassword('')
          setSaved(true)
        },
      },
    )
  }

  return (
    <form onSubmit={onSubmit} className="mt-6 max-w-md space-y-4">
      <Field
        label="Current password"
        name="currentPassword"
        type="password"
        autoComplete="current-password"
        required
        value={currentPassword}
        onChange={(e) => setCurrentPassword(e.target.value)}
      />
      <Field
        label="New password"
        name="newPassword"
        type="password"
        autoComplete="new-password"
        required
        minLength={12}
        maxLength={256}
        value={newPassword}
        onChange={(e) => setNewPassword(e.target.value)}
      />
      <Field
        label="Confirm new password"
        name="confirmPassword"
        type="password"
        autoComplete="new-password"
        required
        minLength={12}
        maxLength={256}
        value={confirmPassword}
        onChange={(e) => setConfirmPassword(e.target.value)}
      />
      {mismatch && <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">New passwords don't match.</p>}
      <FormError error={change.error} />
      {saved && <p role="status" className="text-sm font-medium text-emerald-700">Password updated.</p>}
      <button
        type="submit"
        disabled={change.isPending}
        className="rounded-md bg-brand-700 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-800 disabled:opacity-60"
      >
        {change.isPending ? 'Updating…' : 'Update password'}
      </button>
    </form>
  )
}

function ProfileChecklist({ user }: { user: User }) {
  const backgroundChecks = useShowBackgroundChecks(user.backgroundCheckStatus)
  const steps = profileChecklist(user, { backgroundChecks })
  const done = steps.filter((s) => s.done).length
  const left = steps.length - done
  return (
    <section className="rounded-2xl border border-slate-200 p-6" aria-labelledby="profile-checklist-title">
      <div className="flex items-start justify-between gap-4">
        <h2 id="profile-checklist-title" className="text-xl font-bold">
          Get ready to sell
        </h2>
        <p className="font-mono text-sm whitespace-nowrap text-slate-600">
          {done} / {steps.length} done
        </p>
      </div>
      <p className="mt-1 text-sm text-slate-500">
        {left === 0
          ? 'Your profile is complete. Buyers can see who they are dealing with.'
          : 'Buyers check the seller before they make an offer. Each step checks itself off when you save.'}
      </p>
      <div
        className="mt-4 h-2 rounded-full bg-slate-100"
        role="progressbar"
        aria-label="Profile completeness"
        aria-valuemin={0}
        aria-valuemax={steps.length}
        aria-valuenow={done}
      >
        <div className="h-full rounded-full bg-brand-600 transition-[width]" style={{ width: `${(done / steps.length) * 100}%` }} />
      </div>
      <ul className="mt-4 divide-y divide-slate-200">
        {steps.map((step) => (
          <li key={step.key} className="flex gap-3 py-3">
            <span
              className={`mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md ${step.done ? 'bg-brand-600 text-white' : 'border-2 border-slate-300'}`}
              aria-hidden="true"
            >
              {step.done && <CheckIcon className="size-3.5" />}
            </span>
            <div className="min-w-0 flex-1">
              <p className={`font-medium ${step.done ? 'text-slate-500 line-through decoration-slate-300' : ''}`}>
                {step.title}
                <span className="sr-only">{step.done ? ' (done)' : ' (to do)'}</span>
              </p>
              {!step.done && (
                <>
                  <p className="text-sm text-slate-500">{step.detail}</p>
                  <a href={`#${step.target}`} className="mt-1 inline-block text-sm font-semibold text-brand-700 hover:text-brand-800">
                    Go to step<span className="sr-only">: {step.title}</span>
                  </a>
                </>
              )}
            </div>
          </li>
        ))}
      </ul>
    </section>
  )
}

function Avatar({ user, name, onEdit }: { user: User; name: string; onEdit: () => void }) {
  return (
    <button
      type="button"
      onClick={onEdit}
      aria-label={user.avatarUrl ? 'Edit your profile photo' : 'Add a profile photo'}
      title={user.avatarUrl ? 'Adjust crop and filters' : 'Add a photo'}
      className="shrink-0 rounded-full focus:ring-2 focus:ring-brand-600 focus:ring-offset-2 focus:outline-none"
    >
      {user.avatarUrl ? (
        <img src={user.avatarUrl} alt="" className="size-16 rounded-full object-cover" />
      ) : (
        <span className="flex size-16 items-center justify-center rounded-full bg-brand-50 text-lg font-semibold text-brand-700" aria-hidden="true">
          {initials(name || user.email)}
        </span>
      )}
    </button>
  )
}

function IdentityPanel({ user }: { user: User }) {
  const start = useStartIdentityVerification()
  const { mutate: refresh } = useRefreshIdentityVerification()
  const [params, setParams] = useSearchParams()
  const returned = params.get('identity') === 'returned'
  const status = user.kycStatus

  // Stripe sends the user back here. Ask for the result in case the webhook
  // hasn't arrived, then drop the marker so a reload doesn't repeat it.
  useEffect(() => {
    if (!returned) return
    refresh()
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.delete('identity')
        return next
      },
      { replace: true },
    )
  }, [returned, refresh, setParams])

  useEffect(() => {
    if (status !== 'pending') return
    const id = window.setInterval(() => refresh(), 15_000)
    return () => window.clearInterval(id)
  }, [status, refresh])

  function onStart() {
    start.mutate(undefined, {
      onSuccess: (res) => {
        if (isStripeVerifyURL(res.verificationUrl)) window.location.assign(res.verificationUrl)
      },
    })
  }

  return (
    <section id="profile-identity" className={sectionClass} aria-live="polite">
      <h2 className="flex items-center gap-2 text-xl font-bold">
        Identity verification
        {status === 'verified' && <IdentityBadge decorative />}
      </h2>
      <p className="mt-2 text-sm text-slate-600">
        Verify your identity with{' '}
        <a href="https://stripe.com/identity" className="font-semibold text-brand-700" target="_blank" rel="noreferrer">
          Stripe Identity
        </a>
        . You photograph a government ID and take a selfie on Stripe's site. When Stripe confirms they match, an identity
        badge appears next to your name. We never see or store your ID.
      </p>
      <IdentityStatusCopy status={status} error={user.identityError} />
      {canVerify(status) && (
        <div className="mt-4 space-y-3">
          <FormError error={start.error} />
          <button
            type="button"
            onClick={onStart}
            disabled={start.isPending}
            className="rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60"
          >
            {start.isPending ? 'Please wait…' : status === 'rejected' ? 'Try Again' : 'Verify Identity'}
          </button>
        </div>
      )}
    </section>
  )
}

function canVerify(status: KYCStatus): boolean {
  switch (status) {
    case 'unverified':
    case 'rejected':
      return true
    case 'pending':
    case 'verified':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function IdentityStatusCopy({ status, error }: { status: KYCStatus; error: string }) {
  switch (status) {
    case 'unverified':
      return null
    case 'pending':
      return (
        <p className="mt-3 text-sm text-slate-700">
          Stripe is checking your ID. This usually takes a few minutes, and this page updates when it's done.
        </p>
      )
    case 'verified':
      return <p className="mt-3 text-sm text-emerald-800">Your identity is verified. The identity badge shows next to your name.</p>
    case 'rejected':
      return (
        <p className="mt-3 text-sm text-slate-700">
          {error || "Stripe couldn't verify your identity."} You can try again.
        </p>
      )
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function CheckrPanel({ user }: { user: User }) {
  const start = useStartBackgroundCheck()
  const offer = useBackgroundCheckOffer()
  const [workState, setWorkState] = useState('')
  const [workCity, setWorkCity] = useState('')
  const status = user.backgroundCheckStatus
  const continueURL = isCheckrURL(user.checkrInvitationUrl) ? user.checkrInvitationUrl : ''

  function openInvitation(url: string) {
    const popup = window.open('about:blank', '_blank')
    if (popup) {
      popup.opener = null
      popup.location.href = url
      return
    }
    window.location.href = url
  }

  function onStart(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const popup = window.open('about:blank', '_blank')
    start.mutate(
      { workState, workCity },
      {
        onSuccess: (res) => {
          if (!isCheckrURL(res.invitationUrl)) {
            popup?.close()
            return
          }
          if (popup) {
            popup.opener = null
            popup.location.href = res.invitationUrl
          } else {
            window.location.href = res.invitationUrl
          }
        },
        onError: () => popup?.close(),
      },
    )
  }

  return (
    <section id="profile-background" className={sectionClass} aria-live="polite">
      <h2 className="flex items-center gap-2 text-xl font-bold">
        Background check
        {status === 'clear' && <VerifiedBadge decorative />}
      </h2>
      <p className="mt-2 text-sm text-slate-600">
        Run a background check with{' '}
        <a href="https://checkr.com/" className="font-semibold text-brand-700" target="_blank" rel="noreferrer">
          Checkr
        </a>
        . When Checkr reports a clear result, a green check appears on your profile. Checkr collects your consent and
        personal details on their site. We never see your Social Security number.
      </p>
      <StatusCopy status={status} continueURL={continueURL} onOpen={openInvitation} />
      {canStart(status) && offer.data && mustPay(offer.data) && <PayForCheck offer={offer.data} />}
      {canStart(status) && offer.data && !mustPay(offer.data) && (
        <form onSubmit={onStart} className="mt-4 space-y-3">
          <label className="block text-sm font-medium text-slate-700">
            Work state
            <select
              name="workState"
              required
              value={workState}
              onChange={(e) => setWorkState(e.target.value)}
              className={fieldClass}
            >
              <option value="">Select a state</option>
              {usStates.map((state) => (
                <option key={state.code} value={state.code}>
                  {state.name}
                </option>
              ))}
            </select>
          </label>
          <p className="text-sm text-slate-500">Checkr needs a US work location to run the check.</p>
          <label className="block text-sm font-medium text-slate-700">
            City <span className="font-normal text-slate-500">(optional)</span>
            <input value={workCity} maxLength={80} onChange={(e) => setWorkCity(e.target.value)} className={fieldClass} />
          </label>
          <FormError error={start.error} />
          <button
            type="submit"
            disabled={start.isPending || workState === ''}
            className="rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60"
          >
            {start.isPending ? 'Please wait…' : 'Start Background Check'}
          </button>
        </form>
      )}
    </section>
  )
}

/** True when the next check has to be bought before it can start. */
function mustPay(offer: BackgroundCheckOffer): boolean {
  return offer.available && offer.paymentRequired && !offer.paid
}

/** The person pays for their own check: Checkr bills Product Exit for each report. */
function PayForCheck({ offer }: { offer: BackgroundCheckOffer }) {
  const checkout = useCheckout()
  if (!offer.forSale) {
    return <p className="mt-4 text-sm text-slate-700">Background checks are not on sale at the moment.</p>
  }
  const price = formatMoney(offer.amountCents, offer.currency.toUpperCase(), 'en-US', { trimZeroFraction: true })
  return (
    <div className="mt-4 space-y-3">
      <p className="text-sm text-slate-600">
        A background check costs {price}, paid once. If the Checkr invitation expires before you finish it, you can start
        again without paying again.
      </p>
      <FormError error={checkout.error} />
      <button
        type="button"
        aria-disabled={checkout.isPending || checkout.isSuccess}
        onClick={() => {
          if (checkout.isPending || checkout.isSuccess) return
          checkout.mutate({ productKey: offer.productKey, returnPath: '/profile' })
        }}
        className="rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 aria-disabled:opacity-60"
      >
        {checkout.isPending || checkout.isSuccess ? 'Opening checkout…' : `Pay ${price} for a background check`}
      </button>
    </div>
  )
}

function canStart(status: BackgroundCheckStatus): boolean {
  switch (status) {
    case 'none':
    case 'expired':
    case 'canceled':
    case 'consider':
      return true
    case 'pending':
    case 'suspended':
    case 'clear':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function StatusCopy({
  status,
  continueURL,
  onOpen,
}: {
  status: BackgroundCheckStatus
  continueURL: string
  onOpen: (url: string) => void
}) {
  switch (status) {
    case 'none':
      return null
    case 'pending':
      return (
        <p className="mt-3 text-sm text-slate-700">
          Your background check is in progress.
          {continueURL && (
            <>
              {' '}
              <button type="button" className="font-semibold text-brand-700" onClick={() => onOpen(continueURL)}>
                Continue on Checkr
              </button>
            </>
          )}
        </p>
      )
    case 'suspended':
      return (
        <p className="mt-3 text-sm text-slate-700">
          Checkr needs more information before this check can finish.
          {continueURL && (
            <>
              {' '}
              <button type="button" className="font-semibold text-brand-700" onClick={() => onOpen(continueURL)}>
                Continue on Checkr
              </button>
            </>
          )}
        </p>
      )
    case 'clear':
      return <p className="mt-3 text-sm text-emerald-800">Your background check is clear. The green check shows on your profile.</p>
    case 'consider':
      return (
        <p className="mt-3 text-sm text-slate-700">
          Checkr finished this check without a clear result, so the green check is not shown. You can start another check.
        </p>
      )
    case 'expired':
      return <p className="mt-3 text-sm text-slate-700">Your Checkr invitation expired. Start a new background check.</p>
    case 'canceled':
      return <p className="mt-3 text-sm text-slate-700">The previous background check was canceled. You can start a new one.</p>
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}
