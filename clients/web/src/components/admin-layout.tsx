import { NavLink, Outlet } from 'react-router'

const nav = [
  { to: '/admin/users', label: 'People', hint: 'Look up, suspend, grant roles' },
  { to: '/admin/integrations', label: 'Integrations', hint: 'Stripe, Checkr, Escrow.com, email' },
  { to: '/admin/emails', label: 'Email templates', hint: 'What people receive' },
] as const

/** Admin portal chrome: a title and a section menu beside the page. */
export function AdminLayout() {
  return (
    <div className="bg-slate-50">
      <div className="mx-auto flex max-w-6xl flex-col gap-8 px-6 py-10 lg:flex-row lg:px-10">
        <aside className="shrink-0 lg:w-60">
          <h1 className="font-display text-4xl">Admin</h1>
          <nav aria-label="Admin" className="mt-6">
            <ul className="flex gap-1 overflow-x-auto lg:flex-col">
              {nav.map((item) => (
                <li key={item.to}>
                  <NavLink
                    to={item.to}
                    className={({ isActive }) =>
                      `block rounded-xl border px-4 py-3 whitespace-nowrap ${
                        isActive
                          ? 'border-slate-200 bg-white font-semibold shadow-sm'
                          : 'border-transparent text-slate-700 hover:bg-white/70 hover:text-ink'
                      }`
                    }
                  >
                    {item.label}
                    <span className="hidden text-sm font-normal text-slate-500 lg:block">{item.hint}</span>
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
        </aside>
        <main className="min-w-0 flex-1">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
