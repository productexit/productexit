import { useMemo, useRef, useState } from 'react'
import { FormError } from '../../components/form'
import { longDate } from '../../lib/format'
import { useResetEmailTemplate, useSaveEmailTemplate, useSendTestEmail, useTemplatePreview } from './api'
import { BlockEditor } from './block-editor'
import { EmailPreviewPane } from './email-preview'
import { TokenField } from './fields'
import { fingerprint, toBlocks, toItems } from './items'
import type { EmailTemplate } from './schemas'
import { SplitPane } from './split-pane'
import { useUnsavedGuard } from './use-unsaved-guard'

const outline = 'rounded-lg border border-slate-300 bg-white px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-50'

/** One email: its subject and blocks, beside a live preview. */
export function TemplateEditor({ template }: { template: EmailTemplate }) {
  const [subject, setSubject] = useState(template.subject)
  const [items, setItems] = useState(() => toItems(template.blocks))
  // Restore default goes away once it has worked, so focus moves to the result.
  const results = useRef<HTMLDivElement>(null)
  const showResult = () => requestAnimationFrame(() => results.current?.focus())
  const save = useSaveEmailTemplate()
  const reset = useResetEmailTemplate()
  const test = useSendTestEmail()
  const blocks = useMemo(() => toBlocks(items), [items])
  const edit = { key: template.key, subject, blocks }
  const preview = useTemplatePreview(edit)
  const changed = useMemo(
    () => subject !== template.subject || fingerprint(blocks) !== fingerprint(template.blocks),
    [subject, blocks, template.subject, template.blocks],
  )
  useUnsavedGuard(changed)

  return (
    <div>
      <h3 className="text-2xl font-bold tracking-tight">{template.name}</h3>
      <p className="mt-1 text-slate-600">{template.description}</p>
      <p className="mt-1 text-sm text-slate-500">{template.customized && template.updatedAt ? `Edited ${longDate(template.updatedAt)}` : 'Built-in version'}</p>
      <SplitPane
        preview={<EmailPreviewPane preview={preview} />}
        editor={
          !template.editable ? (
            <p role="note" className="rounded-xl bg-amber-50 px-4 py-3 text-amber-900">
              This email can’t be edited, so nobody can hide a security change from the other admins. It always uses the built-in design.
            </p>
          ) : (
            <div className="space-y-5">
              <TokenField label="Subject" value={subject} maxLength={200} variables={template.variables} onChange={setSubject} />
              <BlockEditor items={items} variables={template.variables} onChange={setItems} />
              <div className="sticky bottom-0 -mx-1 space-y-2 border-t border-slate-200 bg-slate-50 px-1 py-3">
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    aria-disabled={!changed || save.isPending}
                    onClick={() => {
                      if (changed && !save.isPending) save.mutate(edit, { onSuccess: (saved) => setSubject((now) => (now === edit.subject ? saved.subject : now)) })
                    }}
                    className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-50"
                  >
                    {save.isPending ? 'Saving…' : 'Save'}
                  </button>
                  <button type="button" aria-disabled={test.isPending} onClick={() => { if (!test.isPending) test.mutate(edit) }} className={outline}>
                    {test.isPending ? 'Sending…' : 'Send me a test'}
                  </button>
                  {template.customized && (
                    <button
                      type="button"
                      aria-disabled={reset.isPending}
                      onClick={() => {
                        if (reset.isPending || !window.confirm('Restore the built-in version of this email? Your edits are lost.')) return
                        save.reset()
                        reset.mutate(template.key, { onSuccess: (restored) => { setSubject(restored.subject); setItems(toItems(restored.blocks)); showResult() } })
                      }}
                      className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100"
                    >
                      Restore default
                    </button>
                  )}
                </div>
                <div ref={results} tabIndex={-1} className="space-y-2 outline-none empty:hidden">
                  <FormError error={save.error ?? test.error ?? reset.error} />
                  {save.isSuccess && !changed && <p role="status" className="text-sm text-green-700">Saved</p>}
                  {reset.isSuccess && !template.customized && !changed && <p role="status" className="text-sm text-green-700">Restored</p>}
                  {test.isSuccess && <p role="status" className="text-sm text-green-700">Test sent to {test.data.sentTo}</p>}
                </div>
              </div>
            </div>
          )
        }
      />
    </div>
  )
}
