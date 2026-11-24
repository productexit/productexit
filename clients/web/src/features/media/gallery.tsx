import { useState } from 'react'
import { ChevronLeftIcon, ChevronRightIcon, PlayIcon } from '../../components/icons'
import type { MediaImage, MediaVideo } from './schemas'

type Item = { kind: 'video'; video: MediaVideo } | { kind: 'image'; image: MediaImage; n: number }

/**
 * The listing's media stage. The featured video, when there is one, opens
 * first as the main highlight; screenshots follow and can be browsed with the
 * arrows or the thumbnails. Renders nothing without media.
 */
export function ListingGallery({ name, video, images }: { name: string; video: MediaVideo | null; images: MediaImage[] }) {
  const items: Item[] = [...(video ? [{ kind: 'video', video } as const] : []), ...images.map((image, i) => ({ kind: 'image', image, n: i + 1 }) as const)]
  const [index, setIndex] = useState(0)
  const current = Math.min(index, items.length - 1)
  const item = items[current]
  if (!item) return null

  const many = items.length > 1
  const go = (i: number) => setIndex((i + items.length) % items.length)

  return (
    <section
      aria-roledescription="carousel"
      aria-label={`${name} media`}

      className="space-y-3"
    >
      <div className="relative aspect-video overflow-hidden rounded-2xl border border-slate-200 bg-slate-900">
        {item.kind === 'video' ? (
          <iframe
            key={item.video.embedUrl}
            src={item.video.embedUrl}
            title={`${name} video`}
            className="absolute inset-0 size-full"
            allow="accelerometer; autoplay; clipboard-write; encrypted-media; picture-in-picture; fullscreen"
            allowFullScreen
            referrerPolicy="strict-origin-when-cross-origin"
            loading="lazy"
          />
        ) : (
          <img
            key={item.image.id}
            src={item.image.url}
            alt={`${name} screenshot ${item.n} of ${images.length}`}
            className="absolute inset-0 size-full object-contain"
          />
        )}
        {many && (
          <>
            <button
              type="button"
              aria-label="Previous"
              onClick={() => go(current - 1)}
              className="press absolute top-1/2 left-3 grid size-10 -translate-y-1/2 place-items-center rounded-full bg-white/90 text-ink shadow hover:bg-white"
            >
              <ChevronLeftIcon className="size-5" />
            </button>
            <button
              type="button"
              aria-label="Next"
              onClick={() => go(current + 1)}
              className="press absolute top-1/2 right-3 grid size-10 -translate-y-1/2 place-items-center rounded-full bg-white/90 text-ink shadow hover:bg-white"
            >
              <ChevronRightIcon className="size-5" />
            </button>
            <p aria-live="polite" className="absolute right-3 bottom-3 rounded-full bg-black/60 px-2.5 py-1 text-xs font-semibold text-white">
              {current + 1} / {items.length}
            </p>
          </>
        )}
      </div>

      {many && (
        <ul className="flex gap-2 overflow-x-auto pb-1" aria-label="Choose media">
          {items.map((it, i) => (
            <li key={it.kind === 'video' ? 'video' : it.image.id} className="shrink-0">
              <button
                type="button"
                aria-label={it.kind === 'video' ? 'Featured video' : `Screenshot ${it.n}`}
                aria-current={i === current}
                onClick={() => setIndex(i)}
                className={`press relative block h-16 w-28 overflow-hidden rounded-lg border-2 bg-slate-100 ${i === current ? 'border-brand-600' : 'border-transparent opacity-80 hover:opacity-100'}`}
              >
                {it.kind === 'video' ? (
                  <span className="grid size-full place-items-center bg-slate-900 text-white">
                    <PlayIcon className="size-6" />
                  </span>
                ) : (
                  <img src={it.image.url} alt="" loading="lazy" className="size-full object-cover" />
                )}
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
