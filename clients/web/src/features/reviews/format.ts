/** "under an hour", "about 3 hours", "about 2 days". */
export function responseTimeLabel(seconds: number): string {
  if (seconds < 3600) return 'under an hour'
  const hours = Math.round(seconds / 3600)
  if (hours < 24) return `about ${hours} ${hours === 1 ? 'hour' : 'hours'}`
  const days = Math.round(hours / 24)
  return `about ${days} ${days === 1 ? 'day' : 'days'}`
}
