import { useMemo, useRef, useState } from 'react'
import { FormError } from '../../components/form'
import { useDesignPreview, useEmailDesign, useResetEmailDesign, useSaveEmailDesign, useSendDesignTest } from './api'
import { contrastRatio } from './contrast'
import { EmailPreviewPane } from './email-preview'
import { ColorField, control, ImageField, NumberField, SelectField } from './fields'
import { alignments } from './items'
import type { EmailDesign, EmailDesignView, EmailTemplate } from './schemas'
import { SplitPane } from './split-pane'
import { useUnsavedGuard } from './use-unsaved-guard'

type ColorKey = { [K in keyof EmailDesign]: K extends `${string}Color` ? K : never }[keyof EmailDesign]

const colors: { key: ColorKey; label: string }[] = [
  { key: 'pageColor', label: 'Page background' },
  { key: 'contentColor', label: 'Email background' },
  { key: 'headerColor', label: 'Header background' },
  { key: 'headerTextColor', label: 'Header text' },
  { key: 'textColor', label: 'Text' },
  { key: 'linkColor', label: 'Links' },
  { key: 'buttonColor', label: 'Button' },
  { key: 'buttonTextColor', label: 'Button text' },
]

const pairs: { text: ColorKey; on: ColorKey; name: string }[] = [
  { text: 'headerTextColor', on: 'headerColor', name: 'Header text' },
  { text: 'textColor', on: 'contentColor', name: 'Text' },
  { text: 'linkColor', on: 'contentColor', name: 'Link text' },
  { text: 'buttonTextColor', on: 'buttonColor', name: 'Button text' },
]

const card = 'space-y-4 rounded-2xl border border-slate-200 bg-white p-5'
const legend = 'float-left mb-4 w-full text-lg font-bold'

/** The look every email shares. */
export function DesignEditor({ templates }: { templates: EmailTemplate[] }) {
  const query = useEmailDesign()
  if (query.isPending) return <p className="text-slate-500 animate-loading">Loading the design…</p>
  if (query.isLoadingError) return <FormError error={query.error} />
  return <Editor view={query.data} templates={templates} />
}

function Editor({ view, templates }: { view: EmailDesignView; templates: EmailTemplate[] }) {
  const [design, setDesign] = useState(view.design)
  const editable = templates.filter((t) => t.editable)
  const [shown, setShown] = useState(() => (editable.find((t) => t.key === 'listing_weekly_report') ?? editable[0])?.key ?? '')
  // Restore default goes away once it has worked, so focus moves to the result.
  const name = useRef<HTMLInputElement>(null)
  const results = useRef<HTMLDivElement>(null)
  const showResult = () => requestAnimationFrame(() => results.current?.focus())
  const save = useSaveEmailDesign()
  const reset = useResetEmailDesign()
  const test = useSendDesignTest()
  const preview = useDesignPreview(design, shown)
  const changed = useMemo(() => (Object.keys(design) as (keyof EmailDesign)[]).some((k) => design[k] !== view.design[k]), [design, view.design])
  useUnsavedGuard(changed)
  const set = (change: Partial<EmailDesign>) => setDesign((d) => ({ ...d, ...change }))
  const hard = pairs.filter((p) => (contrastRatio(design[p.text], design[p.on]) ?? 21) < 4.5)

  return (
    <SplitPane
      preview={
        <div className="space-y-3">
          <SelectField label="Show it on" value={shown} options={editable.map((t) => ({ value: t.key, label: t.name }))} onChange={setShown} />
          <EmailPreviewPane preview={preview} />
        </div>
      }
      editor={
        <div className="space-y-5">
          <p className="text-slate-600">Every email uses this design. Changes apply to the next email sent.</p>
          <fieldset className={card}>
            <legend className={legend}>Header</legend>
            <div className="clear-both space-y-4">
              <ImageField label="Logo" src={design.logoUrl} onChange={(logoUrl) => set({ logoUrl })} />
              {design.logoUrl && (
                <button type="button" onClick={() => { set({ logoUrl: '' }); name.current?.focus() }} className="text-sm font-semibold text-brand-700 hover:underline">Use the name as text instead</button>
              )}
              <label className="block text-sm font-medium text-slate-700">
                Name, or the logo’s description
                <input ref={name} value={design.logoAlt} maxLength={200} onChange={(e) => set({ logoAlt: e.target.value })} className={`${control} mt-1 w-full`} />
              </label>
              <div className="flex flex-wrap gap-4">
                <NumberField label="Logo width" min={40} max={552} value={design.logoWidth} onChange={(logoWidth) => set({ logoWidth })} />
                <SelectField label="Align" value={design.headerAlign} options={alignments} onChange={(v) => set({ headerAlign: v as EmailDesign['headerAlign'] })} />
              </div>
            </div>
          </fieldset>
          <fieldset className={card}>
            <legend className={legend}>Colors</legend>
            <div className="clear-both grid gap-4 sm:grid-cols-2">
              {colors.map((c) => <ColorField key={c.key} label={c.label} value={design[c.key]} onChange={(v) => set({ [c.key]: v })} />)}
            </div>
            <div role="status" className="space-y-1 text-sm text-amber-900 empty:hidden">
              {hard.map((p) => <p key={p.name} className="rounded-md bg-amber-50 px-3 py-2">{p.name} is hard to read on its background. Pick colors that are further apart.</p>)}
            </div>
          </fieldset>
          <fieldset className={card}>
            <legend className={legend}>Text and shape</legend>
            <div className="clear-both flex flex-wrap gap-4">
              <SelectField label="Font" value={design.font} options={view.fonts.map((f) => ({ value: f.key, label: f.label }))} onChange={(font) => set({ font })} />
              <NumberField label="Button corners" max={40} value={design.buttonRadius} onChange={(buttonRadius) => set({ buttonRadius })} />
              <NumberField label="Email corners" max={40} value={design.contentRadius} onChange={(contentRadius) => set({ contentRadius })} />
            </div>
          </fieldset>
          <fieldset className={card}>
            <legend className={legend}>Footer</legend>
            <label className="clear-both block text-sm font-medium text-slate-700">
              Footer text, such as your postal address
              <textarea rows={3} maxLength={1000} value={design.footerText} onChange={(e) => set({ footerText: e.target.value })} className={`${control} mt-1 w-full`} />
            </label>
            <p className="text-sm text-slate-500">The unsubscribe and settings links are added below it by themselves.</p>
          </fieldset>
          <div className="sticky bottom-0 -mx-1 space-y-2 border-t border-slate-200 bg-slate-50 px-1 py-3">
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                aria-disabled={!changed || save.isPending}
                onClick={() => { if (changed && !save.isPending) save.mutate(design) }}
                className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-50"
              >
                {save.isPending ? 'Saving…' : 'Save'}
              </button>
              <button type="button" aria-disabled={test.isPending} onClick={() => { if (!test.isPending) test.mutate({ design, key: shown }) }} className="rounded-lg border border-slate-300 bg-white px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-50">
                {test.isPending ? 'Sending…' : 'Send me a test'}
              </button>
              {view.customized && (
                <button
                  type="button"
                  aria-disabled={reset.isPending}
                  onClick={() => {
                    if (reset.isPending || !window.confirm('Restore the built-in design for every email?')) return
                    save.reset()
                    reset.mutate(undefined, { onSuccess: (v) => { setDesign(v.design); showResult() } })
                  }}
                  className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100"
                >
                  Restore default
                </button>
              )}
            </div>
            <div ref={results} tabIndex={-1} className="space-y-2 outline-none empty:hidden">
              <FormError error={save.error ?? test.error ?? reset.error} />
              {save.isSuccess && !changed && <p role="status" className="text-sm text-green-700">Saved. Every email uses it now.</p>}
              {reset.isSuccess && !view.customized && !changed && <p role="status" className="text-sm text-green-700">Restored</p>}
              {test.isSuccess && <p role="status" className="text-sm text-green-700">Test sent to {test.data.sentTo}</p>}
            </div>
          </div>
        </div>
      }
    />
  )
}
