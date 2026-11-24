import { ExternalLink } from './external-link'
import { SocialIcon } from './social-icon'
import { socialLabel, type LabeledLink, type SocialLink } from './schemas'

const chip =
  'inline-flex items-center gap-2 rounded-full border border-slate-200 bg-white px-4 py-2 text-[15px] font-medium text-ink hover:border-brand-600 hover:text-brand-700'

/** The seller's social profiles and labeled links, shown on the public listing. */
export function ListingLinks({ socials, links }: { socials: SocialLink[]; links: LabeledLink[] }) {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">Links</h2>
      {socials.length > 0 && (
        <div className="mt-4">
          <h3 className="text-sm font-semibold text-slate-500">Socials</h3>
          <ul className="mt-2 flex flex-wrap gap-2">
            {socials.map((s) => (
              <li key={s.platform}>
                <ExternalLink url={s.url} className={chip}>
                  <SocialIcon platform={s.platform} className="size-5" />
                  {socialLabel(s.platform)}
                </ExternalLink>
              </li>
            ))}
          </ul>
        </div>
      )}
      {links.length > 0 && (
        <div className="mt-4">
          {socials.length > 0 && <h3 className="text-sm font-semibold text-slate-500">More</h3>}
          <ul className="mt-2 flex flex-wrap gap-2">
            {links.map((l) => (
              <li key={`${l.label}-${l.url}`}>
                <ExternalLink url={l.url} className={chip}>
                  {l.label}
                </ExternalLink>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  )
}
