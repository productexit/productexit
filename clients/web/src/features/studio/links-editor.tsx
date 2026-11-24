import { useState, type FormEvent } from 'react'
import {
  MAX_LABELED_LINKS,
  MAX_LINK_LABEL,
  SOCIAL_PLATFORMS,
  socialLabel,
  socialPlaceholder,
  type LabeledLink,
  type SocialPlatform,
} from '../links/schemas'
import { useSetLinks } from './api'
import { EditorShell, inputClass, Labeled } from './editors'
import type { StudioProduct } from './schemas'

function initialSocials(product: StudioProduct): Record<SocialPlatform, string> {
  const out = Object.fromEntries(SOCIAL_PLATFORMS.map((p) => [p, ''])) as Record<SocialPlatform, string>
  for (const s of product.socials) out[s.platform] = s.url
  return out
}

/** Social profiles (one per platform) and labeled links shown on the listing. */
export function LinksEditor({ product, onDone }: { product: StudioProduct; onDone: () => void }) {
  const save = useSetLinks(product.id)
  const [socials, setSocials] = useState(() => initialSocials(product))
  const [links, setLinks] = useState<LabeledLink[]>(() => product.links.map((l) => ({ ...l })))

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    save.mutate({ socials, links }, { onSuccess: onDone })
  }

  function setLink(i: number, patch: Partial<LabeledLink>) {
    setLinks((ls) => ls.map((l, j) => (j === i ? { ...l, ...patch } : l)))
  }

  return (
    <EditorShell onSubmit={onSubmit} onCancel={onDone} pending={save.isPending} error={save.error}>
      <fieldset className="space-y-3">
        <legend className="text-[15px] font-semibold">Socials</legend>
        <p className="text-sm text-slate-500">Paste a link to the product’s profile. Leave a platform empty to skip it.</p>
        <div className="grid gap-3 sm:grid-cols-2">
          {SOCIAL_PLATFORMS.map((p) => (
            <Labeled key={p} label={socialLabel(p)}>
              {(id) => (
                <input
                  id={id}
                  type="url"
                  value={socials[p]}
                  onChange={(e) => setSocials((s) => ({ ...s, [p]: e.target.value }))}
                  placeholder={socialPlaceholder(p)}
                  maxLength={300}
                  className={inputClass}
                />
              )}
            </Labeled>
          ))}
        </div>
      </fieldset>

      <fieldset className="space-y-3 border-t border-slate-200 pt-4">
        <legend className="text-[15px] font-semibold">Other links</legend>
        <p className="text-sm text-slate-500">
          Docs, a demo, a press mention, anything buyers should see. Up to {MAX_LABELED_LINKS}.
        </p>
        {links.map((l, i) => (
          <div key={i} className="grid gap-2 sm:grid-cols-[12rem_1fr_auto] sm:items-end">
            <Labeled label={`Label ${i + 1}`}>
              {(id) => (
                <input
                  id={id}
                  value={l.label}
                  onChange={(e) => setLink(i, { label: e.target.value })}
                  placeholder="Live demo"
                  maxLength={MAX_LINK_LABEL}
                  className={inputClass}
                />
              )}
            </Labeled>
            <Labeled label={`Link ${i + 1}`}>
              {(id) => (
                <input
                  id={id}
                  type="url"
                  value={l.url}
                  onChange={(e) => setLink(i, { url: e.target.value })}
                  placeholder="https://example.com"
                  maxLength={300}
                  className={inputClass}
                />
              )}
            </Labeled>
            <button
              type="button"
              aria-label={`Remove link ${i + 1}`}
              onClick={() => setLinks((ls) => ls.filter((_, j) => j !== i))}
              className="rounded-lg px-3 py-2 text-sm font-semibold text-red-700 hover:bg-red-50"
            >
              Remove
            </button>
          </div>
        ))}
        <button
          type="button"
          disabled={links.length >= MAX_LABELED_LINKS}
          onClick={() => setLinks((ls) => [...ls, { label: '', url: '' }])}
          className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
        >
          Add a link
        </button>
      </fieldset>
    </EditorShell>
  )
}
