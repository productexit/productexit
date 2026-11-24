/** Settings for the profile photo editor. Offsets are fractions of the frame so preview and export agree. */
export type PhotoSettings = {
  zoom: number
  offsetX: number
  offsetY: number
  brightness: number
  contrast: number
  saturation: number
  grayscale: number
  sepia: number
}

export const defaultSettings: PhotoSettings = {
  zoom: 1,
  offsetX: 0,
  offsetY: 0,
  brightness: 1,
  contrast: 1,
  saturation: 1,
  grayscale: 0,
  sepia: 0,
}

export type FilterKey = 'brightness' | 'contrast' | 'saturation' | 'grayscale' | 'sepia'

export const filterPresets: { name: string; values: Pick<PhotoSettings, FilterKey> }[] = [
  { name: 'None', values: { brightness: 1, contrast: 1, saturation: 1, grayscale: 0, sepia: 0 } },
  { name: 'Black & white', values: { brightness: 1, contrast: 1.1, saturation: 1, grayscale: 1, sepia: 0 } },
  { name: 'Sepia', values: { brightness: 1, contrast: 1, saturation: 1, grayscale: 0, sepia: 0.8 } },
  { name: 'Vivid', values: { brightness: 1.05, contrast: 1.15, saturation: 1.5, grayscale: 0, sepia: 0 } },
  { name: 'Fade', values: { brightness: 1.1, contrast: 0.85, saturation: 0.8, grayscale: 0, sepia: 0.1 } },
]

export const outputSize = 512
export const minZoom = 1
export const maxZoom = 4

function clamp(n: number, min: number, max: number) {
  return Math.min(max, Math.max(min, n))
}

/** Keep the image covering the whole frame: the offset can't exceed the slack the zoom leaves. */
export function clampOffsets(img: { width: number; height: number }, s: PhotoSettings): PhotoSettings {
  const base = 1 / Math.min(img.width, img.height)
  const maxX = Math.max(0, (img.width * base * s.zoom - 1) / 2)
  const maxY = Math.max(0, (img.height * base * s.zoom - 1) / 2)
  return { ...s, offsetX: clamp(s.offsetX, -maxX, maxX), offsetY: clamp(s.offsetY, -maxY, maxY) }
}

/**
 * Draws the cropped, filtered square. Filters run per pixel instead of through ctx.filter,
 * which Safari lacks, so the preview and the saved file match in every browser.
 */
export function renderPhoto(canvas: HTMLCanvasElement, img: CanvasImageSource & { width: number; height: number }, settings: PhotoSettings, size: number) {
  const s = clampOffsets(img, settings)
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  if (!ctx) return
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 0, size, size)
  ctx.imageSmoothingQuality = 'high'
  const scale = (size / Math.min(img.width, img.height)) * s.zoom
  const w = img.width * scale
  const h = img.height * scale
  ctx.drawImage(img, (size - w) / 2 + s.offsetX * size, (size - h) / 2 + s.offsetY * size, w, h)

  if (s.brightness === 1 && s.contrast === 1 && s.saturation === 1 && s.grayscale === 0 && s.sepia === 0) return
  const frame = ctx.getImageData(0, 0, size, size)
  applyFilters(frame.data, s)
  ctx.putImageData(frame, 0, 0)
}

export function applyFilters(d: Uint8ClampedArray, s: Pick<PhotoSettings, FilterKey>) {
  for (let i = 0; i < d.length; i += 4) {
    let r = (d[i] ?? 0) * s.brightness
    let g = (d[i + 1] ?? 0) * s.brightness
    let b = (d[i + 2] ?? 0) * s.brightness
    r = (r - 128) * s.contrast + 128
    g = (g - 128) * s.contrast + 128
    b = (b - 128) * s.contrast + 128
    const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b
    r = lum + (r - lum) * s.saturation
    g = lum + (g - lum) * s.saturation
    b = lum + (b - lum) * s.saturation
    if (s.grayscale > 0) {
      const l = 0.2126 * r + 0.7152 * g + 0.0722 * b
      r += (l - r) * s.grayscale
      g += (l - g) * s.grayscale
      b += (l - b) * s.grayscale
    }
    if (s.sepia > 0) {
      const sr = 0.393 * r + 0.769 * g + 0.189 * b
      const sg = 0.349 * r + 0.686 * g + 0.168 * b
      const sb = 0.272 * r + 0.534 * g + 0.131 * b
      r += (sr - r) * s.sepia
      g += (sg - g) * s.sepia
      b += (sb - b) * s.sepia
    }
    d[i] = r
    d[i + 1] = g
    d[i + 2] = b
  }
}

export function canvasToBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('Could not export the photo.'))), 'image/jpeg', 0.9)
  })
}

export async function loadImage(blob: Blob): Promise<ImageBitmap> {
  return createImageBitmap(blob)
}

// --- Keeps the original upload and settings so the crop can be adjusted later (this browser only). ---

export type StoredPhoto = { original: Blob; settings: PhotoSettings }

const dbName = 'productexit-photos'
const storeName = 'originals'

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(dbName, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(storeName)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

export async function saveStoredPhoto(userId: string, photo: StoredPhoto): Promise<void> {
  try {
    const db = await openDb()
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(storeName, 'readwrite')
      tx.objectStore(storeName).put(photo, userId)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
    db.close()
  } catch {
    // Storage may be unavailable (private mode); editing later falls back to the saved photo.
  }
}

export async function loadStoredPhoto(userId: string): Promise<StoredPhoto | null> {
  try {
    const db = await openDb()
    const found = await new Promise<StoredPhoto | undefined>((resolve, reject) => {
      const req = db.transaction(storeName).objectStore(storeName).get(userId)
      req.onsuccess = () => resolve(req.result as StoredPhoto | undefined)
      req.onerror = () => reject(req.error)
    })
    db.close()
    return found ? { original: found.original, settings: { ...defaultSettings, ...found.settings } } : null
  } catch {
    return null
  }
}
