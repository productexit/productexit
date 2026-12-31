import { useEffect, useId, useRef, useState } from 'react'
import { BlockFields } from './block-fields'
import { blockName, blockSummary, newItem, type Item } from './items'
import { blockTypes, type BlockType, type EmailVariable } from './schemas'

const inBox: BlockType[] = ['heading', 'text', 'button', 'image']
const tool = 'grid size-8 shrink-0 place-items-center rounded-md text-slate-600 hover:bg-slate-100 hover:text-ink aria-disabled:opacity-30'

/** An email's blocks: open one to edit it, move them with the buttons or by dragging, and add more. */
export function BlockEditor({ items, variables, nested = false, onChange }: {
  items: Item[]
  variables: EmailVariable[]
  nested?: boolean
  /** Takes a change to make to the newest blocks, so a slow upload can't bring old ones back. */
  onChange: (change: (now: Item[]) => Item[]) => void
}) {
  const [open, setOpen] = useState<string | null>(null)
  const [dragged, setDragged] = useState<string | null>(null)
  const [said, setSaid] = useState('')
  const id = useId()
  // The element to focus after the list has changed: a moved or deleted block takes focus with it.
  const focusNext = useRef<string | null>(null)
  useEffect(() => {
    if (!focusNext.current) return
    document.getElementById(focusNext.current)?.focus()
    focusNext.current = null
  })

  const move = (from: number, to: number, focus?: string) => {
    const item = items[from]
    if (!item || to < 0 || to >= items.length || from === to) return
    focusNext.current = focus ?? null
    setSaid(`${blockName(item.block.type)} is now ${to + 1} of ${items.length}`)
    onChange((now) => {
      const next = now.filter((x) => x.id !== item.id)
      next.splice(to, 0, item)
      return next
    })
  }

  const remove = (at: number) => {
    const item = items[at]
    if (!item) return
    const neighbor = items[at + 1] ?? items[at - 1]
    focusNext.current = neighbor ? `${neighbor.id}-toggle` : `${id}-add`
    setSaid(`${blockName(item.block.type)} deleted`)
    onChange((now) => now.filter((x) => x.id !== item.id))
  }

  const add = (type: BlockType) => {
    const item = newItem(type)
    setOpen(item.id)
    setSaid(`${blockName(type)} added`)
    focusNext.current = `${item.id}-toggle`
    onChange((now) => [...now, item])
  }

  return (
    <div>
      <ul aria-label={nested ? 'Blocks in the box' : 'Blocks'} className="space-y-2">
        {items.map((item, i) => {
          const name = blockName(item.block.type)
          const expanded = open === item.id
          return (
            // Dragging is an extra for the mouse; the Move buttons do the same from the keyboard.
            // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
            <li
              key={item.id}
              onDragOver={(e) => {
                if (dragged && dragged !== item.id) e.preventDefault()
              }}
              onDrop={(e) => {
                const from = items.findIndex((x) => x.id === dragged)
                if (from < 0) return
                e.preventDefault()
                e.stopPropagation()
                move(from, i)
                setDragged(null)
              }}
              className={`rounded-xl border bg-white ${dragged === item.id ? 'border-brand-600 opacity-60' : 'border-slate-200'}`}
            >
              <div className="flex items-center gap-1 p-1.5">
                <span
                  aria-hidden="true"
                  draggable
                  onDragStart={(e) => {
                    e.stopPropagation()
                    e.dataTransfer.effectAllowed = 'move'
                    e.dataTransfer.setData('text/plain', item.id)
                    setDragged(item.id)
                  }}
                  onDragEnd={() => setDragged(null)}
                  className="cursor-grab px-1.5 text-slate-400 select-none"
                >
                  ⠿
                </span>
                <button
                  type="button"
                  id={`${item.id}-toggle`}
                  aria-expanded={expanded}
                  onClick={() => setOpen(expanded ? null : item.id)}
                  className="flex min-w-0 flex-1 items-baseline gap-2 rounded-md px-1.5 py-1.5 text-left hover:bg-slate-50"
                >
                  <span className="shrink-0 text-sm font-semibold">{name}</span>
                  <span className="truncate text-sm text-slate-500">{blockSummary(item)}</span>
                </button>
                <button type="button" id={`${item.id}-up`} aria-label={`Move ${name} up`} aria-disabled={i === 0} onClick={() => move(i, i - 1, `${item.id}-up`)} className={tool}>↑</button>
                <button type="button" id={`${item.id}-down`} aria-label={`Move ${name} down`} aria-disabled={i === items.length - 1} onClick={() => move(i, i + 1, `${item.id}-down`)} className={tool}>↓</button>
                <button type="button" aria-label={`Delete ${name}`} onClick={() => remove(i)} className={`${tool} hover:text-red-700`}>✕</button>
              </div>
              {expanded && (
                <div className="space-y-4 border-t border-slate-100 p-4">
                  {item.block.type === 'box' && (
                    <BlockEditor nested items={item.items} variables={variables} onChange={(change) => onChange((now) => now.map((x) => (x.id === item.id ? { ...x, items: change(x.items) } : x)))} />
                  )}
                  <BlockFields
                    block={item.block}
                    variables={variables}
                    onChange={(change) => onChange((now) => now.map((x) => (x.id === item.id ? { ...x, block: { ...x.block, ...change } } : x)))}
                  />
                </div>
              )}
            </li>
          )
        })}
      </ul>
      <p role="status" aria-label={nested ? 'Box changes' : 'Block changes'} className="sr-only">{said}</p>
      <div role="group" aria-labelledby={`${id}-add`} className="mt-3 rounded-xl border border-dashed border-slate-300 p-3">
        <p id={`${id}-add`} tabIndex={-1} className="text-sm font-semibold text-slate-700 outline-none">{nested ? 'Add to the box' : 'Add a block'}</p>
        <div className="mt-2 flex flex-wrap gap-1.5">
          {(nested ? inBox : blockTypes).map((type) => (
            <button key={type} type="button" aria-label={`Add ${blockName(type)}`} onClick={() => add(type)} className="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-sm font-medium hover:bg-slate-50">
              {blockName(type)}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
