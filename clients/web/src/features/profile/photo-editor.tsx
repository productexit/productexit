import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { Dialog } from '../../components/dialog'
import {
  canvasToBlob,
  clampOffsets,
  defaultSettings,
  filterPresets,
  loadImage,
  maxZoom,
  minZoom,
  outputSize,
  renderPhoto,
  type FilterKey,
  type PhotoSettings,
} from './photo-edit'

const previewSize = 320

const sliders: { key: FilterKey; label: string; min: number; max: number }[] = [
  { key: 'brightness', label: 'Brightness', min: 0.5, max: 1.5 },
  { key: 'contrast', label: 'Contrast', min: 0.5, max: 1.5 },
  { key: 'saturation', label: 'Saturation', min: 0, max: 2 },
]

type Panel = 'zoom' | 'filters'

function sameFilters(a: PhotoSettings, b: Pick<PhotoSettings, FilterKey>) {
  return (['brightness', 'contrast', 'saturation', 'grayscale', 'sepia'] as const).every((k) => Math.abs(a[k] - b[k]) < 0.005)
}

/** A small live preview of the current crop with one preset applied. */
function PresetThumb({ image, settings, preset }: { image: ImageBitmap; settings: PhotoSettings; preset: Pick<PhotoSettings, FilterKey> }) {
  const ref = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    if (ref.current) renderPhoto(ref.current, image, { ...settings, ...preset }, 72)
  }, [image, settings, preset])
  return <canvas ref={ref} className="size-16 rounded-full" />
}

/** Crop, zoom, and filter a profile photo. Saving hands back the rendered square and the settings used. */
export function PhotoEditor({
  source,
  initial = defaultSettings,
  saving,
  error,
  onSave,
  onClose,
}: {
  source: Blob
  initial?: PhotoSettings
  saving: boolean
  error?: string | null
  onSave: (result: Blob, settings: PhotoSettings) => void
  onClose: () => void
}) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const [image, setImage] = useState<ImageBitmap | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [settings, setSettings] = useState<PhotoSettings>(initial)
  const [panel, setPanel] = useState<Panel>('zoom')
  const drag = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null)

  useEffect(() => {
    let cancelled = false
    let bitmap: ImageBitmap | null = null
    loadImage(source).then(
      (img) => {
        if (cancelled) return img.close()
        bitmap = img
        setImage(img)
      },
      () => !cancelled && setLoadError(true),
    )
    return () => {
      cancelled = true
      bitmap?.close()
    }
  }, [source])

  useEffect(() => {
    if (image && canvas.current) renderPhoto(canvas.current, image, settings, previewSize)
  }, [image, settings])

  const update = useCallback(
    (patch: Partial<PhotoSettings>) => {
      setSettings((prev) => (image ? clampOffsets(image, { ...prev, ...patch }) : { ...prev, ...patch }))
    },
    [image],
  )

  const zoomBy = (delta: number) => update({ zoom: Math.min(maxZoom, Math.max(minZoom, settings.zoom + delta)) })

  function onPointerDown(e: PointerEvent<HTMLDivElement>) {
    e.currentTarget.setPointerCapture(e.pointerId)
    drag.current = { x: e.clientX, y: e.clientY, ox: settings.offsetX, oy: settings.offsetY }
  }

  function onPointerMove(e: PointerEvent<HTMLDivElement>) {
    const d = drag.current
    if (!d) return
    // Offsets are fractions of the frame, so divide by its on-screen width (it shrinks on narrow screens).
    const frame = e.currentTarget.clientWidth || previewSize
    update({ offsetX: d.ox + (e.clientX - d.x) / frame, offsetY: d.oy + (e.clientY - d.y) / frame })
  }

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const step = 0.02
    const moves: Record<string, Partial<PhotoSettings>> = {
      ArrowLeft: { offsetX: settings.offsetX - step },
      ArrowRight: { offsetX: settings.offsetX + step },
      ArrowUp: { offsetY: settings.offsetY - step },
      ArrowDown: { offsetY: settings.offsetY + step },
    }
    const move = moves[e.key]
    if (!move) return
    e.preventDefault()
    update(move)
  }

  async function save() {
    if (!image) return
    const out = document.createElement('canvas')
    renderPhoto(out, image, settings, outputSize)
    onSave(await canvasToBlob(out), settings)
  }

  return (
    <Dialog title="Edit your photo" onClose={onClose}>
      {loadError ? (
        <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          That image could not be opened. Try a different JPEG, PNG, or WebP photo.
        </p>
      ) : (
        <div className="space-y-5">
          <div>
            {/* A drag surface: pointer and arrow-key panning have no native control to build on. */}
            {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions */}
            <div
              role="application"
              // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
              tabIndex={0}
              aria-label="Photo crop area. Drag or use the arrow keys to move the photo."
              className="relative mx-auto aspect-square w-full max-w-80 cursor-grab touch-none overflow-hidden rounded-xl bg-slate-100 focus:ring-2 focus:ring-brand-600 focus:outline-none active:cursor-grabbing"
              onPointerDown={onPointerDown}
              onPointerMove={onPointerMove}
              onPointerUp={() => (drag.current = null)}
              onPointerCancel={() => (drag.current = null)}
              onKeyDown={onKeyDown}
              onWheel={(e) => zoomBy(-e.deltaY * 0.002)}
            >
              <canvas ref={canvas} className="size-full" />
              {/* The circle shows what the round avatar keeps; everything outside it is dimmed. */}
              <div
                aria-hidden="true"
                className="pointer-events-none absolute inset-0 rounded-full"
                style={{ boxShadow: '0 0 0 9999px rgba(15, 23, 42, 0.5)', outline: '2px solid white', outlineOffset: '-2px' }}
              />
            </div>
            <p className="mt-2 text-center text-sm text-slate-500">Drag to reposition</p>
          </div>

          <div role="tablist" aria-label="Edit options" className="flex gap-1 rounded-lg bg-slate-100 p-1">
            {(['zoom', 'filters'] as const).map((id) => (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={panel === id}
                onClick={() => setPanel(id)}
                className={`flex-1 rounded-md px-3 py-1.5 text-sm font-semibold capitalize ${panel === id ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'}`}
              >
                {id}
              </button>
            ))}
          </div>

          {panel === 'zoom' ? (
            <div role="tabpanel" className="flex items-center gap-3">
              <button
                type="button"
                aria-label="Zoom out"
                onClick={() => zoomBy(-0.25)}
                className="flex size-9 shrink-0 items-center justify-center rounded-full border border-slate-300 text-lg leading-none text-slate-700 hover:bg-slate-100"
              >
                −
              </button>
              <input
                type="range"
                aria-label="Zoom"
                min={minZoom}
                max={maxZoom}
                step={0.01}
                value={settings.zoom}
                onChange={(e) => update({ zoom: Number(e.target.value) })}
                className="w-full accent-brand-700"
              />
              <button
                type="button"
                aria-label="Zoom in"
                onClick={() => zoomBy(0.25)}
                className="flex size-9 shrink-0 items-center justify-center rounded-full border border-slate-300 text-lg leading-none text-slate-700 hover:bg-slate-100"
              >
                +
              </button>
            </div>
          ) : (
            <div role="tabpanel" className="space-y-4">
              {image && (
                <div className="flex gap-3 overflow-x-auto pb-1">
                  {filterPresets.map((p) => {
                    const active = sameFilters(settings, p.values)
                    return (
                      <button
                        key={p.name}
                        type="button"
                        aria-pressed={active}
                        onClick={() => update(p.values)}
                        className="flex shrink-0 flex-col items-center gap-1 text-xs font-medium text-slate-700"
                      >
                        <span className={`rounded-full p-0.5 ${active ? 'ring-2 ring-brand-700' : 'ring-1 ring-slate-200'}`}>
                          <PresetThumb image={image} settings={settings} preset={p.values} />
                        </span>
                        {p.name}
                      </button>
                    )
                  })}
                </div>
              )}
              {sliders.map((s) => (
                <label key={s.key} className="flex items-center gap-3 text-sm font-medium text-slate-700">
                  <span className="w-24 shrink-0">{s.label}</span>
                  <input
                    type="range"
                    min={s.min}
                    max={s.max}
                    step={0.01}
                    value={settings[s.key]}
                    onChange={(e) => update({ [s.key]: Number(e.target.value) })}
                    className="w-full accent-brand-700"
                  />
                </label>
              ))}
            </div>
          )}
        </div>
      )}

      {error && (
        <p role="alert" className="mt-4 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          {error}
        </p>
      )}

      <div className="mt-6 flex items-center justify-between gap-3 border-t border-slate-200 pt-4">
        <button
          type="button"
          onClick={() => update({ ...defaultSettings })}
          disabled={loadError}
          className="rounded-md px-3 py-2 text-sm font-semibold text-slate-600 hover:bg-slate-100 disabled:opacity-50"
        >
          Reset
        </button>
        <div className="flex gap-3">
          <button type="button" onClick={onClose} className="rounded-md px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">
            Cancel
          </button>
          <button
            type="button"
            onClick={save}
            disabled={!image || saving}
            className="rounded-md bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60"
          >
            {saving ? 'Saving…' : 'Save photo'}
          </button>
        </div>
      </div>
    </Dialog>
  )
}
