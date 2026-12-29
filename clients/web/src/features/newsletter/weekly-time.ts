/** 14 → "2:00 PM". */
export function hourLabel(hour: number): string {
  return `${hour % 12 || 12}:00 ${hour < 12 ? 'AM' : 'PM'}`
}

/** The weekly UTC time as the reader's clock shows it next, such as "Monday, 2:00 AM". */
export function localWeeklyTime(weekday: number, hour: number, now = new Date()): string {
  const at = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate(), hour))
  at.setUTCDate(at.getUTCDate() + ((weekday - at.getUTCDay() + 7) % 7))
  return at.toLocaleString('en-US', { weekday: 'long', hour: 'numeric', minute: '2-digit' })
}
