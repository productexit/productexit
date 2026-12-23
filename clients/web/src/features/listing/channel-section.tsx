import type { ReactNode } from 'react'
import { formatCount, money, utcDate } from '../../lib/format'
import { ExternalLink } from '../links/external-link'
import type { ListingChannel } from '../marketplace/schemas'

type Figure = { label: string; value: string; note: string; reviewed?: boolean }

/** The numbers buyers can see. Null ones are left out, like every other hidden or unstated figure. */
function channelFigures(channel: ListingChannel, currency: string): Figure[] {
  const figures: Figure[] = []
  if (channel.subscribers !== null) figures.push({ label: 'Subscribers', value: formatCount(channel.subscribers), note: 'Self-reported' })
  if (channel.monthlyViews !== null) figures.push({ label: 'Monthly views', value: formatCount(channel.monthlyViews), note: 'Self-reported' })
  if (channel.monthlyRevenueCents !== null) {
    figures.push({
      label: 'Monthly revenue',
      value: money(channel.monthlyRevenueCents, currency),
      ...(channel.revenueReviewedAt ? { note: 'Reviewed by staff', reviewed: true } : { note: 'Self-reported' }),
    })
  }
  if (channel.monthlyProfitCents !== null) figures.push({ label: 'Monthly profit', value: money(channel.monthlyProfitCents, currency), note: 'Self-reported' })
  return figures
}

function strikesText(n: number): string {
  if (n === 0) return 'None'
  return `${n} active ${n === 1 ? 'strike' : 'strikes'}`
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className="mt-0.5 text-[17px] break-words">{children}</dd>
    </div>
  )
}

const columns = ['', 'sm:grid-cols-1', 'sm:grid-cols-2', 'sm:grid-cols-3', 'sm:grid-cols-4'] as const

/** A YouTube channel's own facts, in place of the SaaS metrics and tech sections. */
export function ChannelSection({ channel, currency }: { channel: ListingChannel; currency: string }) {
  const figures = channelFigures(channel, currency)
  return (
    <>
      {figures.length > 0 && (
        <dl className={`grid overflow-hidden rounded-2xl border border-slate-200 bg-slate-200 ${columns[figures.length]}`} style={{ gap: 1 }}>
          {figures.map((f) => (
            <div key={f.label} className="bg-white px-6 py-5">
              <dt className="text-sm text-slate-500">{f.label}</dt>
              <dd className="mt-1.5">
                <span className="block font-mono text-[28px] leading-tight font-medium">{f.value}</span>
                <span className={`mt-1 block text-xs font-medium ${f.reviewed ? 'text-brand-700' : 'text-amber-700'}`}>{f.note}</span>
              </dd>
            </div>
          ))}
        </dl>
      )}

      <section aria-labelledby="channel-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
        <h2 id="channel-heading" className="text-2xl font-bold tracking-tight">The channel</h2>
        <dl className="mt-5 grid gap-x-8 gap-y-5 sm:grid-cols-2">
          {channel.channelUrl !== null && (
            <Fact label="Channel">
              <ExternalLink url={channel.channelUrl} className="font-semibold break-all text-brand-700 hover:underline">
                {channel.channelUrl.replace(/^https?:\/\/(www\.)?/, '')}
              </ExternalLink>
            </Fact>
          )}
          <Fact label="Niche">{channel.niche}</Fact>
          <Fact label="Monetization">{channel.monetized ? 'In the YouTube Partner Program' : 'Not in the YouTube Partner Program'}</Fact>
          <Fact label="Strikes">{strikesText(channel.activeStrikes)}</Fact>
          <Fact label="Brand Account">{channel.brandAccount ? 'Yes' : 'No. The seller has to move it to one before it can change owner.'}</Fact>
        </dl>
        {channel.contentNotes && (
          <>
            <h3 className="mt-6 font-semibold">Content notes</h3>
            <p className="mt-2 text-[17px] leading-relaxed whitespace-pre-line text-slate-700">{channel.contentNotes}</p>
          </>
        )}
        {channel.revenueReviewedAt && (
          <div className="mt-6 rounded-xl bg-slate-50 p-4 text-[15px] leading-relaxed text-slate-700">
            <p className="font-semibold text-ink">Revenue reviewed by staff on {utcDate(channel.revenueReviewedAt)}</p>
            <p className="mt-1">
              Our staff compared the seller’s revenue exports with the figure above on that date. It isn’t a guarantee, and the revenue isn’t
              read from YouTube or AdSense. Check it yourself before you buy.
            </p>
          </div>
        )}
      </section>

      <section aria-labelledby="channel-transfer-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
        <h2 id="channel-transfer-heading" className="text-2xl font-bold tracking-tight">How the transfer works</h2>
        <ol className="mt-4 list-decimal space-y-2 pl-5 text-[17px] leading-relaxed text-slate-700">
          <li>The seller adds you to the channel’s Brand Account.</li>
          <li>Google makes a new person wait 7 days before they can become the primary owner.</li>
          <li>The seller then makes you the primary owner, and the channel is yours.</li>
        </ol>
        <p className="mt-4 text-[17px] leading-relaxed text-slate-700">
          The seller’s AdSense account doesn’t transfer. You link your own to earn from the channel after the sale.
        </p>
      </section>
    </>
  )
}
