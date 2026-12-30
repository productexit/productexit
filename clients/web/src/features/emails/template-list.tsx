import { useEffect, useRef, useState } from 'react'
import { NavLink } from 'react-router'
import type { EmailTemplate } from './schemas'

/** Every email under its topic, with a search over names, descriptions and subjects. */
export function TemplateList({ templates }: { templates: EmailTemplate[] }) {
  const [search, setSearch] = useState('')
  const list = useRef<HTMLElement>(null)
  // The open email can be far down the list. Only the list scrolls, never the page.
  useEffect(() => {
    const open = list.current?.querySelector<HTMLElement>('[aria-current="page"]')
    if (list.current && open) list.current.scrollTop = open.getBoundingClientRect().top - list.current.getBoundingClientRect().top - 80
  }, [])
  const words = search.trim().toLowerCase().split(/\s+/)
  const found = templates.filter((t) => {
    const text = `${t.name} ${t.description} ${t.subject} ${t.group}`.toLowerCase()
    return words.every((w) => text.includes(w))
  })
  const groups = [...new Set(found.map((t) => t.group))]

  return (
    <div>
      <input
        type="search"
        aria-label="Search emails"
        placeholder="Search emails"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        className="block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
      />
      <nav ref={list} aria-label="Emails" className="mt-3 space-y-4 lg:max-h-[calc(100vh-10rem)] lg:overflow-y-auto lg:pr-1">
        {found.length === 0 && <p className="text-slate-600">No email matches “{search.trim()}”.</p>}
        {groups.map((group) => (
          <section key={group} aria-label={group}>
            <h3 className="px-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">{group}</h3>
            <ul className="mt-1">
              {found.filter((t) => t.group === group).map((t) => (
                <li key={t.key}>
                  <NavLink
                    to={`/admin/emails/${t.key}`}
                    className={({ isActive }) =>
                      `flex items-baseline justify-between gap-2 rounded-lg px-2 py-1.5 text-[15px] ${isActive ? 'bg-white font-semibold shadow-sm ring-1 ring-slate-200' : 'text-slate-700 hover:bg-white hover:text-ink'}`
                    }
                  >
                    <span>{t.name}</span>
                    {t.customized && <span className="shrink-0 rounded-full bg-brand-100 px-2 text-xs font-semibold text-brand-800">Edited</span>}
                  </NavLink>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </nav>
    </div>
  )
}
