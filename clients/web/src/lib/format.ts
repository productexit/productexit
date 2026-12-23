import { formatMoney } from './money'

const count = new Intl.NumberFormat('en-US')

/** 1940 → "1,940". */
export function formatCount(n: number): string {
  return count.format(n)
}

/** Whole-dollar money where possible: $64,000 (cents shown only if non-zero). */
export function money(cents: number, currency = 'USD'): string {
  return formatMoney(cents, currency, 'en-US', { trimZeroFraction: true })
}

/** The symbol an amount field shows before its input: "$", "€", "A$", "CA$". */
export function currencySymbol(currency: string): string {
  const parts = new Intl.NumberFormat('en-US', { style: 'currency', currency }).formatToParts(0)
  return parts.find((p) => p.type === 'currency')?.value ?? currency
}

/** Left padding that clears currencySymbol(currency) in an amount field. */
export function symbolPadding(currency: string): string {
  return currencySymbol(currency).length > 1 ? 'pl-12' : 'pl-7'
}

/** Compact money for chart labels: $2.1k, $880. */
export function moneyCompact(cents: number, currency = 'USD'): string {
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency,
    notation: 'compact',
    maximumFractionDigits: 1,
  }).format(Math.round(cents / 100))
}

/** Basis points as a percentage: 310 → "3.1%", 10400 → "104%". */
export function percentFromBps(bps: number, digits = 2): string {
  return new Intl.NumberFormat('en-US', { style: 'percent', maximumFractionDigits: digits }).format(bps / 10_000)
}

/** "Nov 12". Add the year when it isn't this year. */
export function shortDate(iso: string, now = new Date()): string {
  const d = new Date(iso)
  return d.toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    ...(d.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }),
  })
}

/** "Nov 12, 2026". */
export function longDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
}

/** "Nov 12, 2026" in UTC: for a calendar date ("2026-11-12") and for dates the server also writes in UTC. */
export function utcDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' })
}

/** "Nov 2026" in UTC. */
export function utcMonth(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/**
 * "Jan 14, 2027" for a dated promotion's `endsAt`, which the server stores as
 * 00:00 UTC of the day after the last featured day. Always shown in UTC so the
 * day matches the date the admin chose.
 */
export function promotionLastDay(endsAt: string): string {
  return new Date(new Date(endsAt).getTime() - 1000).toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC',
  })
}

/** "Nov 26, 2026, 9:12 AM" in the reader's time zone. */
export function longDateTime(iso: string): string {
  return new Date(iso).toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit' })
}

/** "Today, 9:12 am" / "Yesterday" / "Nov 15". */
export function activityTime(iso: string, now = new Date()): string {
  const d = new Date(iso)
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diffDays = Math.round((day(now) - day(d)) / 86_400_000)
  if (diffDays === 0) {
    return `Today, ${d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }).toLowerCase()}`
  }
  if (diffDays === 1) return 'Yesterday'
  return shortDate(iso, now)
}

/** "2 h ago", "6 days ago", "just now". */
export function timeAgo(iso: string, now = new Date()): string {
  const minutes = Math.max(0, Math.round((now.getTime() - new Date(iso).getTime()) / 60_000))
  if (minutes < 1) return 'just now'
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours} h ago`
  const days = Math.round(hours / 24)
  return `${days} ${days === 1 ? 'day' : 'days'} ago`
}

/** Countdown to an end time: "2d 4h", "3h 12m", "12m 30s", or "Ended". */
export function timeLeft(endsAt: string, now = new Date()): string {
  const total = Math.floor((new Date(endsAt).getTime() - now.getTime()) / 1000)
  if (total <= 0) return 'Ended'
  const d = Math.floor(total / 86_400)
  const h = Math.floor((total % 86_400) / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  if (d > 0) return `${d}d ${h}h`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m ${s}s`
}

/** "Priya N." → "PN". */
export function initials(name: string): string {
  const parts = name.replace(/\./g, '').trim().split(/\s+/).filter(Boolean)
  return (parts.slice(0, 2).map((p) => p[0]?.toUpperCase() ?? '').join('') || '?').slice(0, 2)
}

/** What to say when a typed amount can't be read. */
export const amountHint = 'Enter an amount like 2,500 or 2,500.50.'

/**
 * Parse a typed amount, with or without cents ("$69,466.19"), to cents. Returns
 * null for anything it can't read for certain, so an amount is never guessed: a
 * decimal comma ("2,50") or a minus sign is refused.
 */
export function moneyTextToCents(text: string): number | null {
  const t = text.replace(/[\p{Sc}\s]/gu, '')
  if (!/^\d+(,\d+)*(\.\d{1,2})?$/.test(t) || /,(?!\d*,)(?!\d{3}(\.|$))/.test(t)) return null
  const cents = Math.round(Number(t.replaceAll(',', '')) * 100)
  return Number.isSafeInteger(cents) ? cents : null
}

/** What a money field accepts while typing: digits, thousands commas and a decimal point. */
export function moneyKeystrokes(text: string): string {
  return text.replace(/[^\d,.]/g, '')
}

/** Parse a percentage ("5.4", "118%") to basis points. Returns null for empty or invalid input. */
export function percentTextToBps(text: string): number | null {
  const t = text.replace(/[%\s]/g, '')
  if (!/^\d+(\.\d{1,2})?$/.test(t)) return null
  return Math.round(Number(t) * 100)
}

/** Cents as an editable dollar string with no symbol: 6946619 → "69466.19", 890000 → "8900". */
export function centsToText(cents: number | null): string {
  if (cents === null) return ''
  return cents % 100 === 0 ? String(cents / 100) : (cents / 100).toFixed(2)
}

/** Basis points as an editable percent string: 540 → "5.4", 11800 → "118". */
export function bpsToText(bps: number | null): string {
  return bps === null ? '' : String(bps / 100)
}

/** 1536 → "2 KB". */
export function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}
