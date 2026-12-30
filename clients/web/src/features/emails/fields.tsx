import { useId, useRef } from 'react'
import { FormError } from '../../components/form'
import { useUploadEmailImage } from './api'
import { isHexColor } from './contrast'
import type { EmailVariable } from './schemas'

export const control =
  'block rounded-md border border-slate-300 bg-white px-3 py-2 text-slate-900 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'
const small = 'rounded-md border border-slate-300 bg-white px-2 py-1 text-sm hover:bg-slate-50'

type Wrap = { name: string; show: string; before: string; after: string }
const marks: Wrap[] = [
  { name: 'Bold', show: 'B', before: '**', after: '**' },
  { name: 'Italic', show: 'I', before: '*', after: '*' },
  { name: 'Link', show: 'Link', before: '[', after: '](https://)' },
  { name: 'List item', show: '• List', before: '- ', after: '' },
]

/** Text that can hold placeholders, with a menu that puts one where the cursor is. */
export function TokenField({ label, value, onChange, variables, multiline = false, formatting = false, maxLength }: {
  label: string
  value: string
  onChange: (value: string) => void
  variables: EmailVariable[]
  multiline?: boolean
  formatting?: boolean
  maxLength?: number
}) {
  const id = useId()
  const box = useRef<HTMLInputElement & HTMLTextAreaElement>(null)

  /** Puts text around the selection, or at the cursor, and leaves the selection where it was. */
  const insert = (before: string, after = '') => {
    const el = box.current
    const start = el?.selectionStart ?? value.length
    const end = el?.selectionEnd ?? value.length
    onChange(value.slice(0, start) + before + value.slice(start, end) + after + value.slice(end))
    requestAnimationFrame(() => {
      el?.focus()
      el?.setSelectionRange(start + before.length, end + before.length)
    })
  }
  const shared = { id, ref: box, value, maxLength, onChange: (e: { target: { value: string } }) => onChange(e.target.value), className: `${control} mt-1 w-full` }

  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">{label}</label>
      {multiline ? <textarea {...shared} rows={5} /> : <input {...shared} />}
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {formatting && marks.map((m) => (
          <button key={m.name} type="button" aria-label={m.name} onClick={() => insert(m.before, m.after)} className={small}>{m.show}</button>
        ))}
        {variables.length > 0 && (
          <select
            aria-label={`Insert a placeholder into ${label}`}
            value=""
            onChange={(e) => insert(`{{.${e.target.value}}}`)}
            className={`${small} max-w-52`}
          >
            <option value="">Insert placeholder…</option>
            {variables.map((v) => <option key={v.name} value={v.name}>{v.name}: {v.help}</option>)}
          </select>
        )}
      </div>
    </div>
  )
}

/** A color. With `clearable`, an empty value means the shared design's own color. */
export function ColorField({ label, value, fallback = '#ffffff', clearable = false, onChange }: {
  label: string
  value: string
  fallback?: string
  clearable?: boolean
  onChange: (value: string) => void
}) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">{label}</label>
      <div className="mt-1 flex items-center gap-2">
        <input
          type="color"
          aria-label={`Pick: ${label}`}
          value={isHexColor(value) ? value : fallback}
          onChange={(e) => onChange(e.target.value)}
          className="size-10 shrink-0 cursor-pointer rounded-md border border-slate-300 bg-white p-1"
        />
        <input id={id} value={value} maxLength={7} placeholder={clearable ? 'Design color' : '#1f3a5f'} onChange={(e) => onChange(e.target.value)} className={`${control} w-32 font-mono text-sm`} />
        {clearable && value && (
          <button type="button" aria-label={`Use the design’s color: ${label}`} onClick={() => {
            onChange('')
            document.getElementById(id)?.focus() // this button goes away
          }} className="text-sm font-semibold text-brand-700 hover:underline">Clear</button>
        )}
      </div>
    </div>
  )
}

/** A size in pixels. An empty box is 0, which means the design's own size. */
export function NumberField({ label, value, min = 0, max, placeholder, onChange }: {
  label: string
  value: number
  min?: number
  max: number
  placeholder?: string
  onChange: (value: number) => void
}) {
  return (
    <label className="block max-w-full text-sm font-medium text-slate-700">
      {label}
      <input
        type="number"
        min={min}
        max={max}
        value={value || (placeholder ? '' : 0)}
        placeholder={placeholder}
        onChange={(e) => onChange(Math.round(Number(e.target.value)) || 0)}
        className={`${control} mt-1 w-24`}
      />
    </label>
  )
}

export function SelectField({ label, value, options, onChange }: {
  label: string
  value: string
  options: { value: string; label: string }[]
  onChange: (value: string) => void
}) {
  return (
    <label className="block max-w-full text-sm font-medium text-slate-700">
      {label}
      <select value={value} onChange={(e) => onChange(e.target.value)} className={`${control} mt-1 max-w-full`}>
        {options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
      </select>
    </label>
  )
}

export function CheckField({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="size-4" />
      {label}
    </label>
  )
}

export function ImageField({ label, src, onChange }: { label: string; src: string; onChange: (url: string) => void }) {
  const upload = useUploadEmailImage()
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">{label}</label>
      {src && <img src={src} alt="" className="my-2 max-h-32 max-w-full rounded border border-slate-200 bg-slate-50" />}
      <input
        id={id}
        type="file"
        accept="image/png,image/jpeg,image/gif"
        aria-describedby={`${id}-help`}
        onChange={(e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          // Not mutate's own onSuccess: that is dropped if the block is closed before the upload ends.
          if (file) void upload.mutateAsync(file).then(onChange, () => {})
        }}
        className="mt-1 block w-full text-sm file:mr-3 file:rounded-md file:border file:border-solid file:border-slate-300 file:bg-white file:px-3 file:py-1.5 file:font-semibold"
      />
      <p id={`${id}-help`} role="status" className="mt-1 text-sm text-slate-500">{upload.isPending ? 'Uploading…' : 'PNG, JPEG or GIF, up to 1 MB.'}</p>
      <FormError error={upload.error} />
    </div>
  )
}
