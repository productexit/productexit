import { useSearchParams } from 'react-router'
import { DigestForm } from '../features/newsletter/digest-form'

/** Public signup for the weekly digest. Nothing is sent until the emailed link is opened. */
export function NewsletterPage() {
  const [params] = useSearchParams()
  // Where the visitor came from, if the link said. Anything odd is left off.
  const from = params.get('source') ?? ''
  const source = /^[a-z0-9_-]{1,40}$/.test(from) ? from : 'newsletter_page'

  return (
    <div className="mx-auto max-w-xl px-6 py-16">
      <h1 className="font-display text-4xl">The weekly digest</h1>
      <p className="mt-3 mb-8 text-lg text-slate-600">
        Every Monday: the best new software businesses for sale, what recently sold and at what multiple, and one guide.
      </p>
      <DigestForm source={source} eager />
    </div>
  )
}
