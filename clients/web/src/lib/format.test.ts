import { describe, expect, it } from 'vitest'
import { activityTime, dollarsToCents, initials, moneyCompact, percentFromBps, timeAgo, timeLeft } from './format'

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
    expect(dollarsToCents('$60,000')).toBe(6_000_000)
    expect(dollarsToCents('')).toBeNull()
  })
})
