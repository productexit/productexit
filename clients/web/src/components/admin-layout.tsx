import { Suspense, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { useStaffQueues } from '../features/admin/listings-api'
import { adminSectionFor, visibleAdminNav } from '../features/admin/nav'
import { useAuth } from '../features/auth/auth-context'
import { RouteFallback } from './route-fallback'

function navClass({ isActive }: { isActive: boolean }): string {
  return `flex items-center gap-2 rounded-lg px-3 py-1.5 text-[15px] ${
    isActive ? 'bg-white font-semibold text-ink shadow-sm ring-1 ring-slate-200' : 'text-slate-700 hover:bg-white/70 hover:text-ink'
  }`
}

/**
 * Admin portal chrome: a grouped section menu beside the page, with a breadcrumb
 * above it. Support staff see only the sections they can open.
 */
export function AdminLayout() {
  const auth = useAuth()
  const { pathname } = useLocation()
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  const queues = useStaffQueues()
  const groups = visibleAdminNav(isAdmin)
  const section = adminSectionFor(pathname)
  // The menu folds away on small screens; it closes again whenever the page changes.
  const [menu, setMenu] = useState<{ open: boolean; at: string }>({ open: false, at: pathname })
  const open = menu.open && menu.at === pathname
  // The email editor stands beside its list and its preview, so it gets a wider page.
  const width = pathname.startsWith('/admin/emails') ? 'max-w-[110rem]' : 'max-w-7xl'

  return (
    <div className="bg-slate-50">
      <div className={`mx-auto flex ${width} flex-col gap-6 px-6 py-8 lg:flex-row lg:gap-10 lg:px-10`}>
        <aside className="shrink-0 lg:w-56">
          <div className="flex items-center justify-between">
            <Link to="/admin" className="font-display text-3xl">Admin</Link>
            <button
              type="button"
              aria-expanded={open}
              aria-controls="admin-nav"
              onClick={() => setMenu({ open: !open, at: pathname })}
              className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-semibold lg:hidden"
            >
              {open ? 'Close menu' : 'Menu'}
            </button>
          </div>
          <nav id="admin-nav" aria-label="Admin" className={`mt-4 space-y-5 lg:block ${open ? 'block' : 'hidden'}`}>
            {groups.map((group) => (
              <div key={group.label} role="group" aria-labelledby={`admin-nav-${group.label}`}>
                <p id={`admin-nav-${group.label}`} className="px-3 pb-1 text-[11px] font-semibold tracking-wider text-slate-500 uppercase">
                  {group.label}
                </p>
                <ul className="space-y-0.5">
                  {group.items.map((item) => {
                    const count = item.badge && queues.data ? queues.data[item.badge] : 0
                    return (
                      <li key={item.to}>
                        <NavLink to={item.to} end={item.end} className={navClass}>
                          {item.label}
                          {count > 0 && (
                            <span className="ml-auto rounded-full bg-red-600 px-2 text-xs font-semibold text-white" aria-label={`${count} waiting`}>
                              {count}
                            </span>
                          )}
                        </NavLink>
                      </li>
                    )
                  })}
                </ul>
              </div>
            ))}
          </nav>
        </aside>
        <div className="min-w-0 flex-1">
          {section && section.item.to !== '/admin' && (
            <nav aria-label="Breadcrumb" className="mb-3 text-sm text-slate-500">
              <ol className="flex flex-wrap items-center gap-1.5">
                <li><Link to="/admin" className="hover:text-ink">Admin</Link></li>
                <li aria-hidden="true">/</li>
                <li>{section.group.label}</li>
                {pathname !== section.item.to && (
                  <>
                    <li aria-hidden="true">/</li>
                    <li><Link to={section.item.to} className="hover:text-ink">{section.item.label}</Link></li>
                  </>
                )}
              </ol>
            </nav>
          )}
          <Suspense fallback={<RouteFallback />}>
            <Outlet />
          </Suspense>
        </div>
      </div>
    </div>
  )
}
