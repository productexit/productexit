import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { FactList } from '../components/fact-list'
import { formatBps, usePublicSettings, type PublicSettings } from '../features/platform/api'
import { aboutChecks, aboutChecksIntro, aboutIntro, aboutLimits, aboutSections } from '../lib/page-copy'

/** The API's words for the same setting (escrowFeePayer in legal_fees.go). */
const escrowPayer: Record<PublicSettings['escrowFeePayer'], string> = {
  buyer: 'the buyer',
  seller: 'the seller',
  split: 'the buyer and the seller, split equally',
}

const SUPPORT_EMAIL = 'support@productexit.com'

function Section({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <section className="mt-10">
      <h2 className="font-display text-2xl">{heading}</h2>
      <div className="mt-3 leading-relaxed text-slate-600">{children}</div>
    </section>
  )
}

/** /about: who runs Product Exit, how a sale works, what it costs and what is checked. */
export function AboutPage() {
  const settings = usePublicSettings().data
  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-5xl">About Product Exit</h1>
      <p className="mt-4 text-lg leading-relaxed text-slate-600">{aboutIntro}</p>
      {aboutSections.map((s) => <Section key={s.heading} heading={s.heading}><p>{s.body}</p></Section>)}
      <Section heading="What it costs">
        <p>
          Browsing and listing are free. When a sale closes, the seller pays a success fee
          {settings && `, normally ${formatBps(settings.successFeeBps, 'en-US')} of the sale price`}.
          {settings && ` The Escrow.com fee is paid by ${escrowPayer[settings.escrowFeePayer]}.`}{' '}
          <Link to="/legal/fees" className="font-semibold text-brand-700">All fees</Link>
        </p>
      </Section>
      <Section heading="What we check">
        <p>{aboutChecksIntro}</p>
        <FactList facts={aboutChecks} className="mt-3" />
      </Section>
      <Section heading={aboutLimits.heading}><p>{aboutLimits.body}</p></Section>
      <Section heading="Contact">
        <p><a href={`mailto:${SUPPORT_EMAIL}`} className="font-semibold text-brand-700">{SUPPORT_EMAIL}</a></p>
      </Section>
    </div>
  )
}
