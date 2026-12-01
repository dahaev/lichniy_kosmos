import { afterEach, describe, expect, it } from 'vitest'

import type { ChartGeometry } from '@/chart/chartGeometry'

import { cinemaVersion, defaultCinema, igniteOrder, replayRequested, revealTitle, skyTitle, sweepFraction, v3, v3Phases } from './cinemaV3'

afterEach(() => {
  sessionStorage.clear()
})

describe('SCR-06 version: V3 by default, V2 as the fallback', () => {
  it('builds V3 unless rolled back with VITE_CREATION_CINEMA=v2', () => {
    expect(defaultCinema(undefined)).toBe('v3')
    expect(defaultCinema('v3')).toBe('v3')
    expect(defaultCinema('v2')).toBe('v2')
  })

  it('is V3 unless asked in dev, remembers the choice for the tab and can go back', () => {
    expect(cinemaVersion('')).toBe('v3')
    expect(cinemaVersion('?cinema=v2')).toBe('v2')
    expect(cinemaVersion('')).toBe('v2')
    expect(cinemaVersion('?cinema=v3')).toBe('v3')
    expect(cinemaVersion('?cinema=nonsense')).toBe('v3')
  })

  it('falls back to the build default', () => {
    expect(cinemaVersion('', 'v2')).toBe('v2')
  })

  it('replays only on an explicit flag', () => {
    expect(replayRequested('')).toBe(false)
    expect(replayRequested('?replay=1')).toBe(true)
  })
})

describe('V3 timeline', () => {
  it('runs the phases in order and ends after the reveal, inside MOTION_SPEC 8–15 s with the camera', () => {
    const phases = v3Phases()
    expect(phases.map((p) => p.phase)).toEqual(['celestial_arrival', 'orbital_alignment', 'chart_reveal'])
    for (let i = 1; i < phases.length; i++) expect(phases[i]?.at).toBeGreaterThan(phases[i - 1]?.at ?? 0)
    expect(v3.end).toBeGreaterThan(v3.reveal)
    expect(v3.end + 1400).toBeGreaterThanOrEqual(8000)
    expect(v3.end + 1400).toBeLessThanOrEqual(15000)
  })

  it('keeps a breath between the rise and the reveal', () => {
    expect(v3.rise.at + v3.rise.duration).toBeLessThanOrEqual(v3.breath.at)
    expect(v3.breath.at + v3.breath.duration).toBeLessThanOrEqual(v3.sweep.at)
  })

  it('tilts no further than the far half of the body ring can clear the planet', () => {
    expect(0.615 * Math.cos((v3.tiltFrom * Math.PI) / 180)).toBeGreaterThan(0.3)
  })
})

describe('sweep and ignition order', () => {
  it('reads counter-clockwise on screen from the left', () => {
    expect(sweepFraction(Math.PI)).toBeCloseTo(0)
    expect(sweepFraction(Math.PI / 2)).toBeCloseTo(0.25)
    expect(sweepFraction(0)).toBeCloseTo(0.5)
    expect(sweepFraction(-Math.PI / 2)).toBeCloseTo(0.75)
  })

  it('lights the Sun first, then the bodies along the zodiac from it', () => {
    const body = (id: string, angle: number) => ({ id, angle }) as ChartGeometry['bodies'][number]
    const geometry = { bodies: [body('moon', 1), body('sun', 2), body('mars', 0.5), body('venus', 2.5)] } as ChartGeometry
    const order = igniteOrder(geometry)
    expect(order.get('sun')).toBe(0)
    expect([...order.entries()].sort((a, b) => a[1] - b[1]).map(([id]) => id)).toEqual(['sun', 'moon', 'mars', 'venus'])
  })
})

describe('the reveal title', () => {
  it('turns to the person without the name SCR-07 opens with', () => {
    expect(revealTitle({ kind: 'known', value: '14:30' })).toEqual({ line: 'Твоё небо', accent: 'в 14:30.' })
    expect(revealTitle({ kind: 'unknown' })).toEqual({ line: 'Твоё небо', accent: 'в этот день.' })
  })
})

describe('the sky title', () => {
  it('names the place and the date, without inflecting the place', () => {
    expect(skyTitle({ birth_date: '1990-03-12', place: { name: 'Казань' } })).toEqual({ line: 'Казань,', accent: '12 марта 1990.' })
    expect(skyTitle({ birth_date: '1985-07-01', place: { name: 'Нижний Новгород' } }).line).toBe('Нижний Новгород,')
  })
})
