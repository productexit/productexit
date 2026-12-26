/** Buyers and search engines see the tagline beside the name, so it has to say what is for sale. */
export function TaglineHint({ id, channel }: { id: string; channel: boolean }) {
  return (
    <p id={id} className="mt-1 text-sm text-slate-500">
      {channel
        ? 'Say what the channel covers and who watches it, like “Budgeting videos for new graduates”.'
        : 'Say what it is and who it’s for, like “Cron monitoring for small dev teams”. A slogan doesn’t tell buyers what’s for sale.'}
    </p>
  )
}
