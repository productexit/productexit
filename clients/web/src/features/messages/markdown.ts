/**
 * Turns the editor's rich-text DOM into markdown. Messages are stored and
 * rendered as markdown, so this only handles what the toolbar can produce
 * plus what browsers add on their own (div/p per line, br, b/i).
 */

const URL_RE = /\bhttps?:\/\/[^\s<>]+/g

/** Escape markdown punctuation, but leave bare URLs alone so they still autolink. */
function escapeText(text: string): string {
  let out = ''
  let last = 0
  for (const m of text.matchAll(URL_RE)) {
    out += escapeChunk(text.slice(last, m.index))
    out += m[0]
    last = m.index + m[0].length
  }
  return out + escapeChunk(text.slice(last))
}

function escapeChunk(s: string): string {
  return s.replace(/[\\`*_[\]<>~|]/g, '\\$&')
}

function inline(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) {
    // Editors insert non-breaking spaces; they are plain spaces to a reader.
    return escapeText((node.textContent ?? '').replace(/\u00a0/g, ' '))
  }
  if (!(node instanceof HTMLElement)) return ''
  const inner = () => Array.from(node.childNodes).map(inline).join('')
  switch (node.tagName) {
    case 'BR':
      return '  \n'
    case 'B':
    case 'STRONG':
      return wrap(inner(), '**')
    case 'I':
    case 'EM':
      return wrap(inner(), '*')
    case 'S':
    case 'STRIKE':
    case 'DEL':
      return wrap(inner(), '~~')
    case 'CODE':
      return wrap(node.textContent ?? '', '`', false)
    case 'A': {
      const href = node.getAttribute('href') ?? ''
      const text = inner()
      return safeHref(href) && text ? `[${text}](${href.trim().replace(/[()\s]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')}`)})` : text
    }
    default:
      return inner()
  }
}

/** Wrap text in a marker, keeping the markers hugging non-space text as markdown requires. */
function wrap(text: string, mark: string, trim = true): string {
  const body = trim ? text.trim() : text
  if (!body) return text
  const lead = trim ? text.slice(0, text.length - text.trimStart().length) : ''
  const trail = trim ? text.slice(text.trimEnd().length) : ''
  return `${lead}${mark}${body}${mark}${trail}`
}

export function safeHref(href: string): boolean {
  return /^(https?:|mailto:)/i.test(href.trim())
}

/** Add https:// when someone types "example.com"; null when it isn't a usable link. */
export function normalizeUrl(input: string): string | null {
  const v = input.trim()
  if (!v || /\s/.test(v)) return null
  if (/^mailto:/i.test(v)) return v
  const withScheme = /^[a-z][a-z0-9+.-]*:/i.test(v) ? v : `https://${v}`
  try {
    const u = new URL(withScheme)
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : null
  } catch {
    return null
  }
}

/** A paragraph that starts like a heading, quote or list item must not turn into one. */
function escapeLead(text: string): string {
  return text.replace(/^(#{1,6}(?=\s)|[-+>](?=\s))/, '\\$1').replace(/^(\d+)\.(?=\s)/, '$1\\.')
}

const BLOCKS = new Set(['DIV', 'P', 'H1', 'H2', 'H3', 'H4', 'H5', 'H6'])

/** `pad` is the indent of the item it sits in: Markdown nests a list only under its item's text. */
function list(el: HTMLElement, pad: string): string {
  const ordered = el.tagName === 'OL'
  const lines: string[] = []
  let n = 1
  for (const li of Array.from(el.children)) {
    if (li.tagName !== 'LI') continue
    const marker = ordered ? `${n++}. ` : '- '
    const text: string[] = []
    const nested: string[] = []
    for (const child of Array.from(li.childNodes)) {
      if (child instanceof HTMLElement && (child.tagName === 'UL' || child.tagName === 'OL')) {
        nested.push(list(child, pad + ' '.repeat(marker.length)))
      } else {
        text.push(inline(child))
      }
    }
    lines.push(`${pad}${marker}${text.join('').trim()}`)
    lines.push(...nested)
  }
  return lines.join('\n')
}

function block(node: Node): string[] {
  if (node.nodeType === Node.TEXT_NODE) {
    const t = inline(node)
    return t.trim() ? [t] : []
  }
  if (!(node instanceof HTMLElement)) return []
  if (node.tagName === 'UL' || node.tagName === 'OL') return [list(node, '')]
  if (node.tagName === 'BLOCKQUOTE') {
    const inner = blocks(node).join('\n\n')
    return [inner.split('\n').map((l) => `> ${l}`.trimEnd()).join('\n')]
  }
  if (node.tagName === 'PRE') return ['```\n' + (node.textContent ?? '').replace(/\n$/, '') + '\n```']
  if (BLOCKS.has(node.tagName)) {
    // A div may hold blocks (lists, quotes) as well as text.
    if (Array.from(node.children).some((c) => ['UL', 'OL', 'BLOCKQUOTE', 'PRE', 'DIV', 'P'].includes(c.tagName))) {
      return blocks(node)
    }
    const t = Array.from(node.childNodes).map(inline).join('')
    return t.trim() ? [escapeLead(t.replace(/(\s*\n)+$/g, '').replace(/^\s+/, ''))] : []
  }
  const t = inline(node)
  return t.trim() ? [t] : []
}

/** Consecutive inline nodes at one level form one paragraph. */
function blocks(parent: Node): string[] {
  const out: string[] = []
  let run: Node[] = []
  const flush = () => {
    const t = run.map(inline).join('')
    if (t.trim()) out.push(escapeLead(t.replace(/^\s+/, '').replace(/(\s*\n)+$/g, '')))
    run = []
  }
  for (const child of Array.from(parent.childNodes)) {
    const isBlock =
      child instanceof HTMLElement && (BLOCKS.has(child.tagName) || ['UL', 'OL', 'BLOCKQUOTE', 'PRE'].includes(child.tagName))
    if (isBlock) {
      flush()
      out.push(...block(child))
    } else {
      run.push(child)
    }
  }
  flush()
  return out
}

/** Markdown for the editor's contents. Empty string when there is nothing to send. */
export function htmlToMarkdown(root: HTMLElement): string {
  return blocks(root).join('\n\n').trim()
}
