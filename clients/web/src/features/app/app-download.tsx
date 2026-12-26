import { PhoneIcon } from '../../components/icons'

/** No country in the address, so Apple opens the visitor's own store. */
const APP_STORE_URL = 'https://apps.apple.com/app/id6850508304'
const GOOGLE_PLAY_URL = 'https://play.google.com/store/apps/details?id=com.productexit.app'

const button = 'press inline-flex min-h-12 items-center rounded-lg bg-ink px-5 font-semibold text-white hover:bg-ink-soft'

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
        <div className="flex flex-wrap gap-3">
          <a href={APP_STORE_URL} target="_blank" rel="noopener noreferrer" className={button}>Download on the App Store</a>
          <a href={GOOGLE_PLAY_URL} target="_blank" rel="noopener noreferrer" className={button}>Get it on Google Play</a>
        </div>
      </div>
    </section>
  )
}
