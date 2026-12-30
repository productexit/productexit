import { useId, type ReactNode } from 'react'
import { CheckField, ColorField, ImageField, NumberField, SelectField, TokenField } from './fields'
import { alignments, type Item } from './items'
import type { EmailVariable } from './schemas'

type Settings = Item['block']
type Props = { block: Settings; variables: EmailVariable[]; onChange: (change: Partial<Settings>) => void }

const row = 'flex flex-wrap items-end gap-4'

/** The settings of one block, for its type. A box's own blocks are edited in the block list. */
export function BlockFields(props: Props) {
  const { block, variables, onChange } = props
  return (
    <div className="space-y-4">
      <TypeFields {...props} />
      <details open={!!block.showIf || undefined}>
        <summary className="cursor-pointer text-sm font-semibold text-slate-700">Spacing and visibility</summary>
        <div className={`mt-3 ${row}`}>
          <NumberField label="Space above" max={120} value={block.spaceAbove ?? 0} onChange={(spaceAbove) => onChange({ spaceAbove })} />
          <NumberField label="Space below" max={120} value={block.spaceBelow ?? 0} onChange={(spaceBelow) => onChange({ spaceBelow })} />
          <SelectField
            label="Show"
            value={block.showIf ?? ''}
            options={[{ value: '', label: 'Always' }, ...variables.map((v) => ({ value: v.name, label: `Only when ${v.name} has a value` }))]}
            onChange={(showIf) => onChange({ showIf })}
          />
        </div>
      </details>
    </div>
  )
}

function TypeFields({ block, variables, onChange }: Props): ReactNode {
  const id = useId()
  const align = <SelectField label="Align" value={block.align ?? 'left'} options={alignments} onChange={(v) => onChange({ align: v === 'left' ? '' : v })} />
  const color = (label: string, key: 'color' | 'textColor' | 'borderColor') => (
    <ColorField label={label} clearable value={block[key] ?? ''} onChange={(v) => onChange({ [key]: v })} />
  )
  const size = <NumberField label="Text size" min={10} max={48} placeholder="Auto" value={block.size ?? 0} onChange={(v) => onChange({ size: v })} />

  switch (block.type) {
    case 'heading':
      return (
        <>
          <TokenField label="Heading" value={block.text ?? ''} variables={variables} onChange={(text) => onChange({ text })} />
          <div className={row}>{align}{size}{color('Color', 'color')}</div>
        </>
      )
    case 'text':
      return (
        <>
          <TokenField label="Text" multiline formatting value={block.text ?? ''} variables={variables} onChange={(text) => onChange({ text })} />
          <div className={row}>{align}{size}{color('Color', 'color')}</div>
        </>
      )
    case 'button':
      return (
        <>
          <TokenField label="Button label" value={block.label ?? ''} variables={variables} onChange={(label) => onChange({ label })} />
          <TokenField label="Button link" value={block.url ?? ''} variables={variables} onChange={(url) => onChange({ url })} />
          <div className={row}>{align}{size}{color('Button color', 'color')}{color('Label color', 'textColor')}</div>
          <CheckField label="Full width" checked={block.full ?? false} onChange={(full) => onChange({ full })} />
          <CheckField label="Show the address below, for people whose button doesn’t work" checked={block.paste ?? false} onChange={(paste) => onChange({ paste })} />
        </>
      )
    case 'image':
      return (
        <>
          <ImageField label="Image file" src={block.src ?? ''} onChange={(src) => onChange({ src })} />
          <TokenField label="Description, for people who can’t see it" value={block.alt ?? ''} variables={variables} onChange={(alt) => onChange({ alt })} />
          <TokenField label="Link (optional)" value={block.url ?? ''} variables={variables} onChange={(url) => onChange({ url })} />
          <div className={row}>
            {align}
            <NumberField label="Width" min={16} max={552} placeholder="Full" value={block.width ?? 0} onChange={(width) => onChange({ width })} />
          </div>
        </>
      )
    case 'stats': {
      const stats = block.stats ?? []
      const set = (at: number, change: Partial<(typeof stats)[number]>) => onChange({ stats: stats.map((s, i) => (i === at ? { ...s, ...change } : s)) })
      return (
        <>
          {stats.map((s, i) => (
            <fieldset key={i} className="space-y-3 rounded-lg border border-slate-200 p-3">
              <legend className="px-1 text-sm font-semibold">Figure {i + 1}</legend>
              <TokenField label={`Value ${i + 1}`} value={s.value} variables={variables} onChange={(value) => set(i, { value })} />
              <TokenField label={`Label ${i + 1}`} value={s.label} variables={[]} onChange={(label) => set(i, { label })} />
              {stats.length > 1 && (
                <button type="button" aria-label={`Remove figure ${i + 1}`} onClick={() => {
                  onChange({ stats: stats.filter((_, at) => at !== i) })
                  requestAnimationFrame(() => document.getElementById(`${id}-add`)?.focus())
                }} className="text-sm font-semibold text-red-700 hover:underline">Remove</button>
              )}
            </fieldset>
          ))}
          {stats.length < 4 && (
            <button type="button" id={`${id}-add`} onClick={() => onChange({ stats: [...stats, { value: '0', label: 'Label' }] })} className="rounded-md border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50">Add a figure</button>
          )}
          <div className={row}>{size}{color('Background', 'color')}{color('Figure color', 'textColor')}{color('Border', 'borderColor')}</div>
        </>
      )
    }
    case 'box':
      return <div className={row}>{color('Background', 'color')}{color('Border', 'borderColor')}</div>
    case 'apps':
      return <div className={row}>{align}</div>
    case 'divider':
      return <div className={row}>{color('Color', 'color')}</div>
    case 'spacer':
      return <div className={row}><NumberField label="Height" min={1} max={120} value={block.height ?? 24} onChange={(height) => onChange({ height })} /></div>
    default: {
      const exhaustive: never = block.type
      return exhaustive
    }
  }
}
