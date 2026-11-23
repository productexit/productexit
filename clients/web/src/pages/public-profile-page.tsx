import { Link, useParams } from 'react-router'
import { IdentityBadge, VerifiedBadge } from '../components/verified-badge'
import { useAuth } from '../features/auth/auth-context'
import { profileName, usePublicProfile } from '../features/profile/api'
import { ApiError } from '../lib/api'
import { initials } from '../lib/format'

export function PublicProfilePage() {
  const { userId = '' } = useParams()
  const profile = usePublicProfile(userId)
  const auth = useAuth()

  if (profile.isPending) return <p className="mx-auto max-w-2xl px-6 py-16 text-slate-500 animate-loading">Loading profile…</p>
  if (profile.isError) {
    const notFound = profile.error instanceof ApiError && profile.error.status === 404
    return (
      <div className="mx-auto max-w-2xl px-6 py-24 text-center">
        <h1 className="text-3xl font-bold">{notFound ? 'Profile not found' : "We couldn't load this profile"}</h1>
        <p className="mt-3 text-slate-600">{notFound ? 'This account may have been removed.' : profile.error.message}</p>
      </div>
    )
  }

  const person = profile.data
  const name = profileName(person)
  const mine = auth.status === 'authenticated' && auth.user.id === person.id

  return (
    <div className="mx-auto max-w-2xl px-6 py-12">
      <div className="flex items-center gap-4">
        {person.avatarUrl ? (
          <img src={person.avatarUrl} alt="" className="size-20 rounded-full object-cover" />
        ) : (
          <span className="flex size-20 items-center justify-center rounded-full bg-brand-50 text-xl font-semibold text-brand-700" aria-hidden="true">
            {initials(name)}
          </span>
        )}
        <div>
          <h1 className="flex items-center gap-2 text-3xl font-bold">
            {name}
            {person.identityVerified && <IdentityBadge />}
            {person.backgroundClear && <VerifiedBadge />}
          </h1>
          <p className="mt-1 text-slate-500">
            {[person.headline, `member since ${new Date(person.memberSince).getFullYear()}`].filter(Boolean).join(' · ')}
          </p>
        </div>
      </div>

      {(person.identityVerified || person.backgroundClear) && (
        <ul className="mt-6 space-y-1 text-sm text-emerald-800">
          {person.identityVerified && <li>Identity verified with Stripe Identity.</li>}
          {person.backgroundClear && <li>Background check clear with Checkr.</li>}
        </ul>
      )}

      <section className="mt-8">
        <h2 className="text-lg font-bold">About me</h2>
        <p className="mt-2 whitespace-pre-wrap text-slate-700">{person.about || 'No bio yet.'}</p>
      </section>

      {person.expertise.length > 0 && (
        <section className="mt-8">
          <h2 className="text-lg font-bold">My expertise</h2>
          <ul className="mt-3 flex flex-wrap gap-2">
            {person.expertise.map((item) => (
              <li key={item} className="rounded-full bg-slate-100 px-3 py-1 text-sm">
                {item}
              </li>
            ))}
          </ul>
        </section>
      )}

      {mine && (
        <p className="mt-8">
          <Link to="/profile" className="font-semibold text-brand-700">
            Edit profile
          </Link>
        </p>
      )}
    </div>
  )
}
