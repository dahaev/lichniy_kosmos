import { describe, expect, it } from 'vitest'

import { chartGeometry, normalize } from '@/chart/chartGeometry'
import { chartFixture } from '@/mocks/chartFixtures'

import { mergePhase, phaseAt, planCreation, timing, travelOffset, unwrappedFrom } from './creationTimeline'

const geometry = (name: Parameters<typeof chartFixture>[0]) => chartGeometry(chartFixture(name), { minLabelSeparation: 0.12 })

describe('planCreation', () => {
  it('lights bodies Sun → Pluto, then moves each to its real angle from a deterministic offset', () => {
    const g = geometry('known')
    const plan = planCreation(g, 'full')
    expect(plan.bodies.map((b) => b.id)).toEqual(g.bodies.map((b) => b.id))
    plan.bodies.forEach((cue, i) => {
      expect(cue.appear.at).toBe(timing.appearStart + i * timing.appearStagger)
      expect(cue.travel.at).toBeGreaterThan(cue.appear.at)
      expect(cue.travel.to).toBe(g.bodies[i]?.angle)
      expect(normalize(cue.travel.to - unwrappedFrom(cue))).toBeCloseTo(travelOffset(i))
      expect(cue.arrive).toBe(cue.travel.at + cue.travel.duration)
      // Glyph and degree never before the body stands on its longitude (§0.1 п. 3).
      expect(cue.label).toBeGreaterThanOrEqual(cue.arrive)
    })
    // Same chart, same plan: nothing random.
    expect(planCreation(geometry('known'), 'full')).toEqual(plan)
  })

  it('lays the orbit system flat only after the travel has begun, and reveals the chart once every body has arrived', () => {
    const plan = planCreation(geometry('known'), 'full')
    const lastArrival = Math.max(...plan.bodies.map((b) => b.arrive))
    expect(plan.flatten.at).toBeGreaterThan(plan.bodies[0]?.travel.at ?? Infinity)
    expect(plan.flatten.at + plan.flatten.duration).toBeGreaterThan(lastArrival)
    expect(plan.aspects[0]?.at).toBeGreaterThan(lastArrival)
    plan.aspects.slice(1).forEach((a, k) => {
      expect(a.at).toBeGreaterThan(plan.aspects[k]?.at ?? Infinity)
    })
    expect(plan.zodiac.ring.at).toBeGreaterThan(lastArrival)
    expect(plan.end).toBe(plan.finale.at + plan.finale.duration)
  })

  it('leaves no dead pause: from the gate to the end something is always moving', () => {
    for (const name of ['known', 'range', 'unknown', 'polar', 'stellium'] as const) {
      const plan = planCreation(geometry(name), 'full')
      const spans = [
        ...plan.rings,
        ...plan.bodies.flatMap((b) => [b.appear, b.travel]),
        plan.flatten,
        ...plan.aspects,
        plan.zodiac.ring,
        plan.zodiac.ticks,
        ...plan.zodiac.signs,
        ...[plan.horizon, plan.meridian, plan.possible, plan.ranges].flatMap((t) => (t ? [t] : [])),
        ...plan.houses,
        plan.finale,
      ].sort((a, b) => a.at - b.at)
      let covered = 0
      for (const s of spans) {
        expect(s.at).toBeLessThanOrEqual(covered + 150)
        covered = Math.max(covered, s.at + s.duration)
      }
      expect(covered).toBe(plan.end)
    }
  })

  it('draws the horizon only with axes; marks 0° Aries otherwise', () => {
    const known = planCreation(geometry('known'), 'full')
    expect(known.horizon).not.toBeNull()
    expect(known.referenceMark).toBeNull()
    expect(known.houses).toHaveLength(12)
    for (const name of ['range', 'unknown'] as const) {
      const plan = planCreation(geometry(name), 'full')
      expect(plan.horizon).toBeNull()
      expect(plan.meridian).toBeNull()
      expect(plan.houses).toHaveLength(0)
      expect(plan.referenceMark).not.toBeNull()
      expect(plan.possible).not.toBeNull()
    }
    expect(planCreation(geometry('range'), 'full').ranges).not.toBeNull()
    expect(planCreation(geometry('unknown'), 'full').ranges).toBeNull()
  })

  it('keeps the choreography inside MOTION_SPEC’s 8–15 s with the camera move', () => {
    for (const name of ['known', 'range', 'unknown', 'polar', 'stellium'] as const) {
      const total = timing.initial + planCreation(geometry(name), 'full').end
      expect(total).toBeGreaterThanOrEqual(8000)
      expect(total).toBeLessThanOrEqual(15000)
    }
  })

  it('trails only in full', () => {
    expect(planCreation(geometry('known'), 'full').trails).toBe(true)
    expect(planCreation(geometry('known'), 'lite').trails).toBe(false)
  })
})

describe('phases', () => {
  const plan = planCreation(geometry('known'), 'full')

  it('holds initial until the gate, then walks the phases', () => {
    expect(phaseAt(plan, null)).toBe('initial')
    expect(phaseAt(plan, 0)).toBe('celestial_arrival')
    expect(phaseAt(plan, plan.bodies[0]?.travel.at ?? 0)).toBe('orbital_alignment')
    expect(phaseAt(plan, plan.flatten.at + plan.flatten.duration)).toBe('chart_reveal')
    expect(phaseAt(plan, plan.end)).toBe('ambient')
  })

  it('goes straight to ambient when reduced', () => {
    expect(phaseAt(planCreation(geometry('known'), 'reduced'), 0)).toBe('ambient')
  })

  it('turns ambient into complete only when ready, never cutting the choreography short', () => {
    expect(mergePhase('ambient', true)).toBe('complete')
    expect(mergePhase('ambient', false)).toBe('ambient')
    expect(mergePhase('orbital_alignment', true)).toBe('orbital_alignment')
  })
})
