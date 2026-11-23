import { describe, expect, it } from 'vitest'
import { htmlToMarkdown, normalizeUrl } from './markdown'

function md(html: string): string {
  const el = document.createElement('div')
  el.innerHTML = html
  return htmlToMarkdown(el)
}

describe('htmlToMarkdown', () => {
  it('handles inline formatting', () => {
    expect(md('Is the <b>MRR</b> <i>verified</i>?')).toBe('Is the **MRR** *verified*?')
    expect(md('use <code>npm i</code> first')).toBe('use `npm i` first')
  })

  it('keeps emphasis markers against the text', () => {
    expect(md('<b>bold </b>next')).toBe('**bold** next')
  })

  it('formats links and refuses unsafe ones', () => {
    expect(md('see <a href="https://example.com/a_b">the docs</a>')).toBe('see [the docs](https://example.com/a_b)')
    expect(md('<a href="javascript:alert(1)">click</a>')).toBe('click')
    expect(md('<a href="https://e.com/a(b)">x</a>')).toBe('[x](https://e.com/a%28b%29)')
  })

  it('leaves bare URLs unescaped so they autolink', () => {
    expect(md('go to https://example.com/a_b_c now')).toBe('go to https://example.com/a_b_c now')
  })

  it('escapes markdown the user typed literally', () => {
    expect(md('2 * 3 * 4')).toBe('2 \\* 3 \\* 4')
    expect(md('# not a heading')).toBe('\\# not a heading')
  })

  it('turns each line div into a paragraph and br into a hard break', () => {
    expect(md('one<div>two</div><div>three<br>four</div>')).toBe('one\n\ntwo\n\nthree  \nfour')
  })

  it('handles lists, nesting and quotes', () => {
    expect(md('<ul><li>a</li><li>b<ul><li>c</li></ul></li></ul>')).toBe('- a\n- b\n  - c')
    expect(md('<ol><li>a</li><li>b</li></ol>')).toBe('1. a\n2. b')
    expect(md('<blockquote>quoted</blockquote>after')).toBe('> quoted\n\nafter')
  })

  it('is empty for whitespace-only content', () => {
    expect(md('<div><br></div>')).toBe('')
    expect(md('&nbsp;')).toBe('')
  })
})

describe('normalizeUrl', () => {
  it('adds https and rejects junk', () => {
    expect(normalizeUrl('example.com/x')).toBe('https://example.com/x')
    expect(normalizeUrl('http://a.co')).toBe('http://a.co/')
    expect(normalizeUrl('javascript:alert(1)')).toBeNull()
    expect(normalizeUrl('two words')).toBeNull()
    expect(normalizeUrl('')).toBeNull()
  })
})
