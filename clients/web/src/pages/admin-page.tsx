import { useId, useState, type FormEvent } from 'react'
import { useAdminUsers, useSetPlatformRole, type AdminUser } from '../features/admin/api'
import { useAuth } from '../features/auth/auth-context'
import { formatCount, shortDate } from '../lib/format'
import { platformRoleSchema, type PlatformRole } from '../lib/schemas'

const roles = platformRoleSchema.options

function roleLabel(role: PlatformRole): string {
  switch (role) {
    case 'user':
      return 'User'
    case 'support':
      return 'Support'
    case 'admin':
      return 'Admin'
    default: {
      const exhaustive: never = role
      return exhaustive
    }
  }
}

/** Admin portal: grant platform roles. Everyone starts as a user. */
export function AdminPage() {
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const people = useAdminUsers(query)

  function onSearch(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setQuery(draft.trim())
  }

  return (
    <div className="bg-slate-50">
      <div className="mx-auto max-w-5xl px-6 py-12 lg:px-10">
        <h1 className="font-display text-5xl">Admin</h1>
        <p className="mt-2 max-w-2xl text-lg text-slate-600">
          Everyone starts as a user. Grant admin to open this portal, or support for staff who don't grant roles.
        </p>

        <form onSubmit={onSearch} className="mt-8 flex flex-wrap gap-2">
          <label htmlFor="admin-search" className="sr-only">Search by name or email</label>
          <input
            id="admin-search"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="Name or email"
            className="min-w-64 flex-1 rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
          <button type="submit" className="press rounded-lg bg-ink px-4 py-2 text-[15px] font-semibold text-white hover:bg-ink-soft">
            Search
          </button>
        </form>

        <section className="mt-6 rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="people-heading">
          <h2 id="people-heading" className="text-2xl font-bold tracking-tight">People</h2>
          {people.isPending ? (
            <p className="mt-4 text-slate-500 animate-loading">Loading people…</p>
          ) : people.isError ? (
            <p role="alert" className="mt-4 text-red-700">{people.error.message}</p>
          ) : (
            <PeopleTable people={people.data.users} total={people.data.total} query={query} />
          )}
        </section>
      </div>
    </div>
  )
}

function PeopleTable({ people, total, query }: { people: AdminUser[]; total: number; query: string }) {
  const summary = query
    ? `${formatCount(total)} matching "${query}"`
    : `${formatCount(total)} ${total === 1 ? 'account' : 'accounts'}`

  return (
    <>
      <p className="mt-2 text-slate-500">{summary}</p>
      {people.length === 0 ? (
        <p className="mt-4 text-slate-600">No accounts match that search.</p>
      ) : (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[36rem] text-left">
            <thead>
              <tr className="border-b border-slate-200 text-sm text-slate-500">
                <th scope="col" className="py-2 pr-4 font-medium">Name</th>
                <th scope="col" className="py-2 pr-4 font-medium">Email</th>
                <th scope="col" className="py-2 pr-4 font-medium">Joined</th>
                <th scope="col" className="py-2 font-medium">Role</th>
              </tr>
            </thead>
            <tbody>
              {people.map((person) => (
                <PersonRow key={person.id} person={person} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

function PersonRow({ person }: { person: AdminUser }) {
  const auth = useAuth()
  const setRole = useSetPlatformRole()
  const selectId = useId()
  const pending = setRole.isPending && setRole.variables?.userId === person.id
  const error = setRole.isError && setRole.variables?.userId === person.id ? setRole.error : null

  return (
    <tr className="border-b border-slate-100 last:border-0">
      <td className="py-3 pr-4 font-medium whitespace-nowrap">{person.displayName}</td>
      <td className="py-3 pr-4 text-slate-600">{person.email}</td>
      <td className="py-3 pr-4 whitespace-nowrap text-slate-600">{shortDate(person.createdAt)}</td>
      <td className="py-3">
        <label htmlFor={selectId} className="sr-only">Role for {person.displayName}</label>
        <select
          id={selectId}
          value={person.platformRole}
          disabled={setRole.isPending}
          onChange={(e) => {
            const platformRole = platformRoleSchema.parse(e.target.value)
            setRole.mutate(
              { userId: person.id, platformRole },
              {
                onSuccess: (updated) => {
                  if (auth.status === 'authenticated' && auth.user.id === updated.id) {
                    auth.setUser({ ...auth.user, platformRole: updated.platformRole })
                  }
                },
              },
            )
          }}
          className="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none disabled:opacity-60"
        >
          {roles.map((role) => (
            <option key={role} value={role}>{roleLabel(role)}</option>
          ))}
        </select>
        {pending && <p className="mt-1 text-sm text-slate-500">Saving…</p>}
        {error && <p role="alert" className="mt-1 text-sm text-red-700">{error.message}</p>}
      </td>
    </tr>
  )
}
