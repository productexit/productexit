import { PhoneIcon } from '../../components/icons'

/** No country in the address, so Apple opens the visitor's own store. */
const APP_STORE_URL = 'https://apps.apple.com/app/id6850508304'
const GOOGLE_PLAY_URL = 'https://play.google.com/store/apps/details?id=com.productexit.app'

/**
 * The stores' own artwork, unmodified (public/badges). Their rules: Apple's badge first, at least 40px high, the Google
 * one no smaller, a quarter of the height clear all round, and no effects on it. The footer carries the trademark line.
 */
const badges = [
  { label: 'Download on the App Store', url: APP_STORE_URL, src: '/badges/app-store.svg', width: 144 },
  { label: 'Get it on Google Play', url: GOOGLE_PLAY_URL, src: '/badges/google-play.svg', width: 162 },
]

/** A short note on the homepage with links to the phone apps. */
export function AppDownload() {
  return (
    <section aria-labelledby="app-heading" className="bg-brand-50">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-6 px-6 py-10 lg:px-10">
        <div className="flex max-w-xl gap-4">
          <PhoneIcon className="mt-0.5 size-7 shrink-0 text-brand-600" />
          <div>
            <h2 id="app-heading" className="text-xl font-extrabold tracking-tight">Get the Product Exit app</h2>
            <p className="mt-1 leading-relaxed text-slate-600">
              Browse listings, make offers and message sellers from your iPhone or Android phone.
            </p>
          </div>
        </div>
        <div className="flex flex-wrap gap-4">
          {badges.map(({ label, url, src, width }) => (
            <a key={src} href={url} target="_blank" rel="noopener noreferrer" className="shrink-0">
              <img src={src} alt={label} width={width} height={48} className="block h-12 w-auto" />
            </a>
          ))}
        </div>
      </div>
    </section>
  )
}
