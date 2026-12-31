import type { Block, BlockType } from './schemas'

/** A block being edited. The id keeps its fields and focus with it when blocks move. */
export type Item = { id: string; block: Omit<Block, 'blocks'>; items: Item[] }

let lastId = 0
const nextId = () => `block-${++lastId}`

export const toItems = (blocks: Block[]): Item[] => blocks.map(({ blocks: inner, ...block }) => ({ id: nextId(), block, items: toItems(inner ?? []) }))

/** The blocks to send. Empty settings are left out, so a setting that was changed and put back is no change. */
export const toBlocks = (items: Item[]): Block[] =>
  items.map(({ block, items: inner }) => {
    const kept = Object.entries(block).filter(([, v]) => v !== undefined && v !== '' && v !== 0 && v !== false)
    const out: Block = { ...Object.fromEntries(kept), type: block.type }
    return block.type === 'box' ? { ...out, blocks: toBlocks(inner) } : out
  })

/** The same text for the same blocks, whatever order their settings are in. */
export function fingerprint(blocks: Block[]): string {
  return JSON.stringify(toBlocks(toItems(blocks)), (_, value: unknown) =>
    value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b))) : value,
  )
}

export const alignments = [{ value: 'left', label: 'Left' }, { value: 'center', label: 'Center' }, { value: 'right', label: 'Right' }]

export function blockName(type: BlockType): string {
  switch (type) {
    case 'heading':
      return 'Heading'
    case 'text':
      return 'Text'
    case 'button':
      return 'Button'
    case 'image':
      return 'Image'
    case 'stats':
      return 'Stats'
    case 'box':
      return 'Box'
    case 'apps':
      return 'App badges'
    case 'divider':
      return 'Divider'
    case 'spacer':
      return 'Space'
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

export function newItem(type: BlockType): Item {
  const block = (extra: Omit<Block, 'type' | 'blocks'> = {}): Item => ({ id: nextId(), block: { type, spaceBelow: 16, ...extra }, items: [] })
  switch (type) {
    case 'heading':
      return block({ text: 'New heading' })
    case 'text':
      return block({ text: 'New text' })
    case 'button':
      return block({ label: 'Open Product Exit', url: 'https://productexit.com' })
    case 'image':
    case 'apps':
      return block()
    case 'stats':
      return block({ stats: [{ value: '0', label: 'Label' }] })
    case 'box':
      return { ...block(), items: [newItem('text')] }
    case 'divider':
      return block({ spaceAbove: 8 })
    case 'spacer':
      return block({ height: 24, spaceBelow: 0 })
    default: {
      const exhaustive: never = type
      return exhaustive
    }
  }
}

/** One line that tells blocks of the same type apart. */
export function blockSummary({ block, items }: Item): string {
  switch (block.type) {
    case 'heading':
    case 'text':
      return block.text ?? ''
    case 'button':
      return block.label ?? ''
    case 'image':
      return block.alt ?? ''
    case 'stats':
      return (block.stats ?? []).map((s) => s.label).join(', ')
    case 'box':
      return items.map(blockSummary).filter(Boolean).join(' · ')
    case 'apps':
      return 'App Store and Google Play'
    case 'divider':
    case 'spacer':
      return ''
    default: {
      const exhaustive: never = block.type
      return exhaustive
    }
  }
}
