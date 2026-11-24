import { describe, expect, it } from 'vitest'
import { applyFilters, clampOffsets, defaultSettings } from './photo-edit'

describe('clampOffsets', () => {
  it('lets a square image at 1x zoom stay put', () => {
    const s = clampOffsets({ width: 400, height: 400 }, { ...defaultSettings, offsetX: 0.4, offsetY: -0.4 })
    expect(s.offsetX).toBeCloseTo(0)
    expect(s.offsetY).toBeCloseTo(0)
  })

  it('limits panning to the slack the zoom leaves', () => {
    const s = clampOffsets({ width: 400, height: 400 }, { ...defaultSettings, zoom: 2, offsetX: 5, offsetY: -5 })
    expect(s.offsetX).toBeCloseTo(0.5)
    expect(s.offsetY).toBeCloseTo(-0.5)
  })

  it('allows sliding along the long side of a wide image', () => {
    const s = clampOffsets({ width: 800, height: 400 }, { ...defaultSettings, offsetX: 9 })
    expect(s.offsetX).toBeCloseTo(0.5)
  })
})

describe('applyFilters', () => {
  it('turns a pixel gray at full grayscale', () => {
    const px = new Uint8ClampedArray([200, 100, 50, 255])
    applyFilters(px, { ...defaultSettings, grayscale: 1 })
    expect(px[0]).toBe(px[1])
    expect(px[1]).toBe(px[2])
    expect(px[3]).toBe(255)
  })

  it('leaves pixels alone with default settings', () => {
    const px = new Uint8ClampedArray([200, 100, 50, 255])
    applyFilters(px, defaultSettings)
    expect([...px]).toEqual([200, 100, 50, 255])
  })
})
