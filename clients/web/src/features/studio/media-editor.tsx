import { useId, useRef, useState, type FormEvent } from 'react'
import { MAX_GALLERY_IMAGES } from '../media/schemas'
import { useAddImage, useDeleteImage, useReorderImages, useSetVideo } from './api'
import { inputClass, Labeled } from './editors'
import type { StudioProduct } from './schemas'

const MAX_IMAGE_BYTES = 2 << 20
const IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp']

function VideoField({ product }: { product: StudioProduct }) {
  const setVideo = useSetVideo(product.id)
  const [url, setUrl] = useState(product.video?.url ?? '')
  const saved = product.video?.url ?? ''

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setVideo.mutate(url.trim(), {
      onSuccess: (p) => setUrl(p.video?.url ?? ''),
    })
  }

  return (
    <form onSubmit={onSubmit} className="space-y-2">
      <Labeled label="Featured video">
        {(id) => (
          <input
            id={id}
            type="url"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://www.youtube.com/watch?v=…"
            maxLength={300}
            className={inputClass}
          />
        )}
      </Labeled>
      <p className="text-sm text-slate-500">A YouTube, Vimeo or Loom link. It plays first on your listing, ahead of the photos.</p>
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          disabled={setVideo.isPending || url.trim() === saved}
          className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
        >
          {setVideo.isPending ? 'Saving…' : 'Save video'}
        </button>
        {saved && (
          <button
            type="button"
            disabled={setVideo.isPending}
            onClick={() => setVideo.mutate('', { onSuccess: () => setUrl('') })}
            className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
          >
            Remove video
          </button>
        )}
      </div>
      {setVideo.error && (
        <p role="alert" className="text-sm text-red-700">
          {setVideo.error.message}
        </p>
      )}
      {product.video && <p className="text-sm font-medium text-brand-700">Saved as a {product.video.provider} video.</p>}
    </form>
  )
}

/** Photos and the featured video buyers see at the top of the listing. */
export function MediaEditor({ product, onDone }: { product: StudioProduct; onDone: () => void }) {
  const add = useAddImage(product.id)
  const remove = useDeleteImage(product.id)
  const reorder = useReorderImages(product.id)
  const fileInput = useRef<HTMLInputElement>(null)
  const [fileError, setFileError] = useState('')
  const id = useId()
  const images = product.images
  const busy = add.isPending || remove.isPending || reorder.isPending

  async function onPick(files: FileList | null) {
    setFileError('')
    const picked = Array.from(files ?? [])
    const room = MAX_GALLERY_IMAGES - images.length
    if (picked.length > room) {
      setFileError(room > 0 ? `You can add ${room} more image${room === 1 ? '' : 's'}.` : `A gallery holds up to ${MAX_GALLERY_IMAGES} images.`)
      return
    }
    if (picked.some((f) => !IMAGE_TYPES.includes(f.type) || f.size > MAX_IMAGE_BYTES)) {
      setFileError('Use JPEG, PNG, or WebP images under 2 MB each.')
      return
    }
    for (const file of picked) {
      try {
        await add.mutateAsync(file)
      } catch {
        return // the mutation's error is shown below
      }
    }
  }

  function move(from: number, to: number) {
    const ids = images.map((i) => i.id)
    ids.splice(to, 0, ...ids.splice(from, 1))
    reorder.mutate(ids)
  }

  const error = fileError || add.error?.message || remove.error?.message || reorder.error?.message
  return (
    <div className="mt-3 animate-enter space-y-5 rounded-xl bg-slate-50 p-4">
      <VideoField product={product} />

      <div className="space-y-3 border-t border-slate-200 pt-4">
        <div>
          <p className="text-[15px] font-semibold">Photos</p>
          <p className="text-sm text-slate-500">
            Screenshots and product shots. Buyers can flip through them on your listing. Up to {MAX_GALLERY_IMAGES}, JPEG, PNG or WebP, 2 MB each.
          </p>
        </div>

        {images.length > 0 && (
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {images.map((img, i) => (
              <li key={img.id} className="overflow-hidden rounded-lg border border-slate-200 bg-white">
                <img src={img.url} alt={`Preview ${i + 1}`} className="aspect-video w-full object-cover" />
                <div className="flex items-center justify-between gap-1 p-1.5">
                  <span className="pl-1 text-xs font-semibold text-slate-500">{i + 1}</span>
                  <span className="flex gap-1">
                    <button
                      type="button"
                      disabled={busy || i === 0}
                      aria-label={`Move photo ${i + 1} earlier`}
                      onClick={() => move(i, i - 1)}
                      className="rounded px-2 py-1 text-sm hover:bg-slate-100 disabled:opacity-30"
                    >
                      ←
                    </button>
                    <button
                      type="button"
                      disabled={busy || i === images.length - 1}
                      aria-label={`Move photo ${i + 1} later`}
                      onClick={() => move(i, i + 1)}
                      className="rounded px-2 py-1 text-sm hover:bg-slate-100 disabled:opacity-30"
                    >
                      →
                    </button>
                    <button
                      type="button"
                      disabled={busy}
                      aria-label={`Remove photo ${i + 1}`}
                      onClick={() => remove.mutate(img.id)}
                      className="rounded px-2 py-1 text-sm font-semibold text-red-700 hover:bg-red-50 disabled:opacity-30"
                    >
                      Remove
                    </button>
                  </span>
                </div>
              </li>
            ))}
          </ul>
        )}

        <label htmlFor={id} className="sr-only">
          Add photos
        </label>
        <input
          id={id}
          ref={fileInput}
          type="file"
          multiple
          accept={IMAGE_TYPES.join(',')}
          className="sr-only"
          onChange={(e) => {
            void onPick(e.target.files)
            e.target.value = ''
          }}
        />
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={busy || images.length >= MAX_GALLERY_IMAGES}
            onClick={() => fileInput.current?.click()}
            className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
          >
            {add.isPending ? 'Uploading…' : 'Add photos'}
          </button>
          <button type="button" onClick={onDone} className="rounded-lg px-4 py-2 text-sm font-semibold text-slate-600 hover:text-ink">
            Done
          </button>
        </div>
      </div>
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {error}
        </p>
      )}
    </div>
  )
}
