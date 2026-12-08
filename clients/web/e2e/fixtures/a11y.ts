import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page } from '@playwright/test'

// Automated WCAG 2.1 A/AA scan. Fails on serious and critical violations only.
// This does not replace a manual screen reader and keyboard pass.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']

export const PHONE = { width: 390, height: 844 }
export const DESKTOP = { width: 1280, height: 720 }

export async function scan(page: Page, label: string) {
  await page.waitForLoadState('networkidle')
  // Page transitions fade content in; scanning mid-fade reports false contrast
  // failures. Wait for finite animations to end (skeleton shimmers loop).
  await page.waitForFunction(() =>
    document.getAnimations().every((a) => a.playState !== 'running' || a.effect?.getTiming().iterations === Infinity),
  )
  const { violations } = await new AxeBuilder({ page }).withTags(TAGS).analyze()
  const blocking = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')
  const summary = blocking.map(
    (v) =>
      `${v.id} (${v.impact}): ${v.help}\n` +
      v.nodes.slice(0, 3).map((n) => `    ${n.target.join(' ')}`).join('\n'),
  )
  expect.soft(summary, label).toEqual([])
}

// Scans at desktop width, then at phone width, and restores desktop.
export async function scanBoth(page: Page, label: string) {
  await page.setViewportSize(DESKTOP)
  await scan(page, `${label} (desktop)`)
  await page.setViewportSize(PHONE)
  await scan(page, `${label} (phone)`)
  await page.setViewportSize(DESKTOP)
}

export type Focused = { tag: string; role: string; name: string; visible: boolean }

// What has focus, named roughly the way assistive tech would: aria-label,
// aria-labelledby, a <label>, then text. `visible` is true when the element
// draws a focus indicator (an outline or a box-shadow ring).
export async function focused(page: Page): Promise<Focused> {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null
    if (!el || el === document.body) return { tag: 'body', role: '', name: '', visible: false }
    const byIds = (ids: string | null) =>
      (ids ?? '')
        .split(/\s+/)
        .map((id) => document.getElementById(id)?.textContent ?? '')
        .join(' ')
        .trim()
    const input = el as HTMLInputElement
    const label = input.labels?.[0]?.textContent ?? ''
    const name = (el.getAttribute('aria-label') || byIds(el.getAttribute('aria-labelledby')) || label || el.textContent || '')
      .replace(/\s+/g, ' ')
      .trim()
    const style = getComputedStyle(el)
    const outline = style.outlineStyle !== 'none' && parseFloat(style.outlineWidth) > 0
    const ring = style.boxShadow !== 'none' && style.boxShadow !== ''
    return { tag: el.tagName.toLowerCase(), role: el.getAttribute('role') ?? '', name, visible: outline || ring }
  })
}

async function isFocused(target: Locator): Promise<boolean> {
  return target.evaluate((el) => el === document.activeElement).catch(() => false)
}

// Presses Tab (or Shift+Tab) until `target` has focus and returns every stop on
// the way. Fails when `target` is not reached in `max` presses, which means it
// cannot be reached with the keyboard. Each stop must show a focus indicator.
export async function tabTo(page: Page, target: Locator, { max = 120, back = false } = {}): Promise<Focused[]> {
  const stops: Focused[] = []
  for (let i = 0; i < max; i++) {
    await page.keyboard.press(back ? 'Shift+Tab' : 'Tab')
    const now = await focused(page)
    stops.push(now)
    expect.soft(now.visible, `no visible focus indicator on <${now.tag}> "${now.name.slice(0, 60)}"`).toBe(true)
    if (await isFocused(target)) return stops
  }
  throw new Error(
    `could not reach ${target.toString()} with ${back ? 'Shift+' : ''}Tab in ${max} presses. Last stops:\n` +
      stops.slice(-8).map((s) => `  <${s.tag}> ${s.name.slice(0, 60)}`).join('\n'),
  )
}
