import { useState, type ReactNode } from 'react'

/** Editor and preview side by side on a wide screen, one at a time on a smaller one. */
export function SplitPane({ editor, preview }: { editor: ReactNode; preview: ReactNode }) {
  const [shown, setShown] = useState<'edit' | 'preview'>('edit')
  return (
    <>
      <div role="group" aria-label="Show" className="mt-4 flex w-fit gap-1 rounded-lg bg-slate-200/70 p-1 min-[1400px]:hidden">
        {(['edit', 'preview'] as const).map((v) => (
          <button key={v} type="button" aria-pressed={shown === v} onClick={() => setShown(v)} className={`rounded-md px-4 py-1.5 text-sm font-semibold ${shown === v ? 'bg-white shadow-sm' : 'text-slate-700 hover:text-ink'}`}>
            {v === 'edit' ? 'Edit' : 'See preview'}
          </button>
        ))}
      </div>
      <div className="mt-4 grid items-start gap-6 min-[1400px]:grid-cols-2">
        <div className={`min-w-0 ${shown === 'edit' ? '' : 'hidden min-[1400px]:block'}`}>{editor}</div>
        <div className={`min-w-0 min-[1400px]:sticky min-[1400px]:top-22 ${shown === 'preview' ? '' : 'hidden min-[1400px]:block'}`}>{preview}</div>
      </div>
    </>
  )
}
