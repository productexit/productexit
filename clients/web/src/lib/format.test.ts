import { describe, expect, it } from 'vitest'
import {
  activityTime,
  bpsToText,
  centsToText,
  initials,
  moneyTextToCents,
  moneyCompact,
  percentFromBps,
  percentTextToBps,
  timeAgo,
  timeLeft,
} from './format'

describe('format', () => {
  it('formats compact money and percentages', () => {
    expect(moneyCompact(214_000)).toBe('$2.1K')
    expect(moneyCompact(88_000)).toBe('$880')
    expect(percentFromBps(310)).toBe('3.1%')
    expect(percentFromBps(10_400)).toBe('104%')
  })

  it('formats relative times', () => {
    const now = new Date('2026-11-23T12:00:00')
    expect(timeAgo('2026-11-23T10:00:00', now)).toBe('2 h ago')
    expect(timeAgo('2026-11-17T12:00:00', now)).toBe('6 days ago')
    expect(activityTime('2026-11-22T08:00:00', now)).toBe('Yesterday')
    expect(activityTime('2026-11-23T09:12:00', now)).toBe('Today, 9:12 am')
  })

  it('counts down to an end time', () => {
    const now = new Date('2026-11-23T12:00:00Z')
    expect(timeLeft('2026-11-25T16:30:00Z', now)).toBe('2d 4h')
    expect(timeLeft('2026-11-23T15:12:00Z', now)).toBe('3h 12m')
    expect(timeLeft('2026-11-23T12:12:30Z', now)).toBe('12m 30s')
    expect(timeLeft('2026-11-23T11:00:00Z', now)).toBe('Ended')
  })

  it('derives initials and parses dollars', () => {
    expect(initials('Priya N.')).toBe('PN')
    expect(initials('marcus')).toBe('M')
  })

  it('parses and prints stat inputs with cents and percents', () => {
    expect(moneyTextToCents('$69,466.19')).toBe(6_946_619)
    expect(moneyTextToCents('8900')).toBe(890_000)
    expect(moneyTextToCents('12.5')).toBe(1_250)
    expect(moneyTextToCents('')).toBeNull()
    expect(moneyTextToCents('1.234')).toBeNull()
    expect(moneyTextToCents('abc')).toBeNull()
    expect(moneyTextToCents('$60,000')).toBe(6_000_000)
    expect(moneyTextToCents('2500.50')).toBe(250_050)
    expect(moneyTextToCents('€2,500.00')).toBe(250_000)
    // A minus sign or a decimal comma is refused, never read as another amount.
    expect(moneyTextToCents('-500')).toBeNull()
    expect(moneyTextToCents('2,50')).toBeNull()
    expect(moneyTextToCents('2500,50')).toBeNull()
    expect(percentTextToBps('5.4%')).toBe(540)
    expect(percentTextToBps('118')).toBe(11_800)
    expect(percentTextToBps('-1')).toBeNull()
    expect(centsToText(6_946_619)).toBe('69466.19')
    expect(centsToText(890_000)).toBe('8900')
    expect(centsToText(null)).toBe('')
    expect(bpsToText(540)).toBe('5.4')
    expect(bpsToText(11_800)).toBe('118')
  })
})
