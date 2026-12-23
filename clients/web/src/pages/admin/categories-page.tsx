import { useState, type FormEvent } from 'react'
import { ApiError } from '../../lib/api'
import { categoryIntroMax, useAdminCategories, useUpdateCategoryIntro, validateIntro } from '../../features/admin/categories-api'
import type { CategoryPage } from '../../features/marketplace/schemas'

/** Admin: edit the intro paragraph at the top of each /c/<category> landing page. */
export function AdminCategoriesPage() {
  const categories = useAdminCategories()
  const [editing, setEditing] = useState<string | null>(null)
  return (
    <div className="space-y-8">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Category pages</h2>
        <p className="mt-2 max-w-3xl text-slate-600">
          The intro paragraph shown at the top of each category landing page and used in its search-result description.
        </p>
      </header>
      {categories.isPending ? (
        <p className="text-slate-500" aria-busy="true">Loading…</p>
      ) : categories.isLoadingError ? (
        <p role="alert" className="text-red-700">{categories.error.message}</p>
      ) : (
        <ul className="divide-y divide-slate-200 rounded-2xl border border-slate-200 bg-white">
          {categories.data.map((c) => (
            <li key={c.category} className="p-5">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0">
                  <p className="font-semibold text-ink">{c.label}</p>
                  <p className="mt-1 text-sm text-slate-600">
                    /c/{c.category} · {c.listings} live {c.listings === 1 ? 'listing' : 'listings'} · {c.intro ? 'Intro set' : 'No intro'}
                  </p>
                  {editing !== c.category && c.intro && <p className="mt-2 max-w-3xl text-sm text-slate-700">{c.intro}</p>}
                </div>
                {editing !== c.category && (
                  <button
                    type="button"
                    onClick={() => setEditing(c.category)}
                    aria-label={`Edit ${c.label}`}
                    className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50"
                  >
                    Edit
                  </button>
                )}
              </div>
              {editing === c.category && <IntroForm page={c} onDone={() => setEditing(null)} />}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function IntroForm({ page, onDone }: { page: CategoryPage; onDone: () => void }) {
  const save = useUpdateCategoryIntro()
  const [intro, setIntro] = useState(page.intro)
  const [touched, setTouched] = useState(false)
  const invalid = validateIntro(intro)
  const error = save.error instanceof ApiError ? save.error.message : save.error ? 'The intro could not be saved.' : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTouched(true)
    if (invalid) return
    save.mutate({ category: page.category, intro }, { onSuccess: onDone })
  }

  return (
    <form onSubmit={submit} className="mt-4 space-y-3" noValidate>
      <label className="block text-sm font-medium text-slate-700" htmlFor={`intro-${page.category}`}>Intro</label>
      <textarea
        id={`intro-${page.category}`}
        value={intro}
        onChange={(e) => setIntro(e.target.value)}
        rows={5}
        aria-invalid={touched && invalid ? true : undefined}
        className="w-full rounded-lg border border-slate-300 px-3 py-2"
      />
      <p className="text-xs text-slate-500">{intro.trim().length} / {categoryIntroMax}</p>
      {touched && invalid && <p role="alert" className="text-sm text-red-700">{invalid}</p>}
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      <div className="flex gap-3">
        <button type="submit" disabled={save.isPending} className="rounded-lg bg-ink px-4 py-2 font-semibold text-white disabled:opacity-60">
          {save.isPending ? 'Saving…' : 'Save'}
        </button>
        <button type="button" onClick={onDone} className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Cancel</button>
      </div>
    </form>
  )
}
