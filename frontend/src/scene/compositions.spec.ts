import { describe, expect, it } from 'vitest'

import { RINGS } from '@/chart/chartGeometry'

import { compositions, CREATION_RINGS, creationLayout, type CompositionName, type SceneOrientation } from './compositions'
import type { Size } from './layout'
import { frameOf } from './sceneStore'

// SCR-02 §0.1: the intake camera only tilts and pulls back. The plate is a
// 1280-pixel master with the planet painted on it, so no frame may enlarge
// it past the hero, and no frame may show the cut top edge or the lit
// right edge of the plate. The other edges are veiled.

const intakeSteps: CompositionName[] = ['intake.name', 'intake.date', 'intake.place', 'intake.time']

const viewports: (Size & { orientation: SceneOrientation; reference: boolean })[] = [
  { width: 1440, height: 900, orientation: 'landscape', reference: true },
  { width: 1920, height: 1080, orientation: 'landscape', reference: true },
  { width: 1280, height: 720, orientation: 'landscape', reference: true },
  { width: 1024, height: 768, orientation: 'landscape', reference: true },
  { width: 2560, height: 1080, orientation: 'landscape', reference: true },
  { width: 390, height: 844, orientation: 'portrait', reference: false },
  { width: 375, height: 667, orientation: 'portrait', reference: false },
  { width: 768, height: 1024, orientation: 'portrait', reference: false },
]

describe.each(viewports)('intake frames at $width×$height', (viewport) => {
  const hero = frameOf(viewport, compositions.hero[viewport.orientation])

  it.each(intakeSteps)('%s never enlarges the plate past the hero', (name) => {
    const frame = frameOf(viewport, compositions[name][viewport.orientation])
    expect(frame.scale).toBeLessThanOrEqual(hero.scale + 1e-9)
  })

  it.each(intakeSteps)('%s keeps the top and right plate edges off screen', (name) => {
    const { plate, viewport: size } = frameOf(viewport, compositions[name][viewport.orientation])
    expect(plate.y).toBeLessThanOrEqual(0.5)
    expect(plate.x + plate.width).toBeGreaterThanOrEqual(size.width - 0.5)
  })

  it.each(intakeSteps)('%s leaves the question column free of the planet', (name) => {
    const frame = frameOf(viewport, compositions[name][viewport.orientation])
    if (viewport.reference) {
      // Column: 74.5u from the left, up to 560u wide (SCR-02 §0.4).
      const columnRight = (74.5 + 560) * hero.u
      expect(frame.planet.x - frame.planet.r).toBeGreaterThan(columnRight)
    } else {
      expect(frame.planet.y + frame.planet.r).toBeLessThan(viewport.height * 0.3)
    }
  })
})

describe('intake story', () => {
  it('gives every step a frame of its own', () => {
    for (const orientation of ['landscape', 'portrait'] as const) {
      const keys = intakeSteps.map((name) => {
        const c = compositions[name][orientation]
        return [c.planet.x, c.planet.y, c.planet.r, c.orbits.tiltDeg, c.orbits.flattening].join('/')
      })
      expect(new Set(keys).size).toBe(intakeSteps.length)
    }
  })

  it('holds the last frame on the review stub so leaving step 04 does not fly back to the hero', () => {
    expect(compositions.review).toBe(compositions['intake.time'])
  })
})

// SCR-06 «Циферблат рождения»: the planet is the inner circle of the wheel and
// the three orbits are its rings, so the WebGL frame and the SVG wheel must
// agree on one set of radii, and the wheel must fit next to the text.
describe.each(viewports)('creation frame at $width×$height', (viewport) => {
  const hero = frameOf(viewport, compositions.hero[viewport.orientation])
  const frame = frameOf(viewport, compositions.creation[viewport.orientation])
  const radius = frame.planet.r / CREATION_RINGS.planet
  /** Axis labels stand outside the zodiac ring. */
  const labels = 36

  it('never enlarges the plate past the hero', () => {
    expect(frame.scale).toBeLessThanOrEqual(hero.scale + 1e-9)
  })

  it('keeps the whole wheel and its labels on screen', () => {
    expect(frame.planet.x - radius - labels).toBeGreaterThanOrEqual(0)
    expect(frame.planet.x + radius + labels).toBeLessThanOrEqual(viewport.width)
    expect(frame.planet.y - radius - labels).toBeGreaterThanOrEqual(0)
    expect(frame.planet.y + radius).toBeLessThanOrEqual(viewport.height)
  })

  it('puts the wheel where the layout does and leaves room for the text column', () => {
    const layout = creationLayout(viewport)
    expect(frame.planet.x).toBeCloseTo(layout.wheel.x, 6)
    expect(frame.planet.y).toBeCloseTo(layout.wheel.y, 6)
    expect(radius).toBeCloseTo(layout.wheel.r, 6)
    if (layout.stacked) {
      // Under the wheel and its labels, with at least 52px of sky at the sides.
      expect(layout.column.top).toBeGreaterThanOrEqual(frame.planet.y + radius)
      expect(frame.planet.x - radius).toBeGreaterThanOrEqual(52 - 1e-9)
      expect(frame.planet.y + radius).toBeLessThan(viewport.height * 0.66)
    } else {
      // Column at least 360px wide, clear of the wheel's labels.
      expect(layout.column.width).toBeGreaterThanOrEqual(360)
      expect(layout.column.left + layout.column.width + labels).toBeLessThanOrEqual(frame.planet.x - radius)
    }
  })
})

describe('creation layout', () => {
  it('centres text and wheel as one group on a wide screen instead of leaving a gap', () => {
    const { column, wheel } = creationLayout({ width: 1920, height: 1080 })
    const left = column.left
    const right = 1920 - (wheel.x + wheel.r)
    expect(Math.abs(left - right)).toBeLessThan(120)
  })

  it('gives a tablet a wheel of at least half its width', () => {
    expect(creationLayout({ width: 768, height: 1024 }).wheel.r * 2).toBeGreaterThanOrEqual(768 * 0.5)
  })
})

describe('creation rings', () => {
  it('match the radii of the SVG wheel', () => {
    expect(CREATION_RINGS.planet).toBe(RINGS.planet)
    expect(CREATION_RINGS.rings).toEqual([RINGS.aspects, RINGS.bodies, RINGS.zodiacOuter])
  })

  it('turn the orbits into flat circles around the planet', () => {
    for (const orientation of ['landscape', 'portrait'] as const) {
      const { orbits } = compositions.creation[orientation]
      expect(orbits.tiltDeg).toBe(0)
      expect(orbits.flattening).toBe(1)
      expect(orbits.center).toEqual({ x: 0, y: 0 })
      // Radii are in planet radii: ring / planet ring.
      orbits.radii.forEach((r, i) => {
        expect(r * CREATION_RINGS.planet).toBeCloseTo(CREATION_RINGS.rings[i] as number, 9)
      })
    }
  })
})
