import { useBoostPreview } from './api'
import { formatLabel } from './labels'
import { boostFormats, type BoostCopy, type BoostFormat } from './schemas'

/** One format inside a plain mock of a sponsored post: not Meta's UI, just enough to read it as an ad. */
function AdFrame({ format, url, copy }: { format: BoostFormat; url: string | undefined; copy: BoostCopy }) {
  const image = useBoostPreview(url)
  // A vertical image is kept narrow so it doesn't fill the screen.
  const aspect = format === 'square' ? 'aspect-square w-full' : format === 'vertical' ? 'mx-auto aspect-[9/16] w-full max-w-56' : 'aspect-[1200/628] w-full'
  return (
    <figure className="flex flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
      <figcaption className="border-b border-slate-100 px-3 py-2 text-xs font-semibold text-slate-600">{formatLabel(format)}</figcaption>
      <div className="px-3 pt-3">
        <p className="text-sm font-semibold text-ink">Product Exit</p>
        <p className="text-xs text-slate-500">Sponsored · Featured on Product Exit</p>
        <p className="mt-2 text-sm whitespace-pre-wrap text-slate-800">{copy.primaryText}</p>
      </div>
      <div className={`mt-2 ${aspect} bg-slate-100`}>
        {image.url ? (
          <img src={image.url} alt={`${format} ad: ${copy.headline}`} className="size-full object-cover" />
        ) : (
          <p className={`flex size-full items-center justify-center p-3 text-center text-xs ${image.failed ? 'text-red-700' : 'text-slate-500'}`}>
            {image.failed ? "The image couldn't be loaded." : url ? 'Loading image…' : 'No image yet.'}
          </p>
        )}
      </div>
      <div className="flex items-center justify-between gap-3 bg-slate-50 px-3 py-2">
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-ink">{copy.headline}</p>
          {copy.description && <p className="truncate text-xs text-slate-600">{copy.description}</p>}
        </div>
        <span className="shrink-0 rounded-md bg-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-800">Learn more</span>
      </div>
    </figure>
  )
}

/** The three formats of a boost's ad, as they will run. `narrow` stacks them for a sidebar card. */
export function AdPreviews({ previewUrls, copy, narrow = false }: { previewUrls: Record<string, string>; copy: BoostCopy; narrow?: boolean }) {
  return (
    <div className={`mt-4 grid gap-4 ${narrow ? '' : 'sm:grid-cols-2 xl:grid-cols-3'}`}>
      {boostFormats.map((f) => <AdFrame key={f} format={f} url={previewUrls[f]} copy={copy} />)}
    </div>
  )
}
