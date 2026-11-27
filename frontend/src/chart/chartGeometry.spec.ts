import { describe, expect, it } from 'vitest'

import { chartFixture, CHART_FIXTURE_NAMES } from '@/mocks/chartFixtures'

import { chartGeometry, ChartGeometryError, degreeInSign, longitudeAngle, normalize, polar, spreadLabels, sweep, tryChartGeometry } from './chartGeometry'
import { bodyLine, formatDegree, modeNote, signsPhrase, warningText } from './chartTexts'

const SEP = (7 * Math.PI) / 180
const options = { minLabelSeparation: SEP }
const close = (a: number, b: number) => Math.min(Math.abs(normalize(a) - normalize(b)), Math.PI * 2 - Math.abs(normalize(a) - normalize(b)))

describe('longitudeAngle', () => {
  it('puts the reference at 9 o’clock and grows counter-clockwise', () => {
    expect(longitudeAngle(10, 10)).toBeCloseTo(Math.PI)
    expect(longitudeAngle(100, 10)).toBeCloseTo((3 * Math.PI) / 2) // 6 o'clock: 90° after the left
    const left = polar(1, longitudeAngle(0, 0))
    expect(left.x).toBeCloseTo(-1)
    expect(left.y).toBeCloseTo(0)
    // 90° later the point is at the bottom of the screen (y down): counter-clockwise.
    expect(polar(1, longitudeAngle(90, 0)).y).toBeCloseTo(1)
  })
})

describe('chartGeometry', () => {
  it('orients known charts by the ASC and the others by 0° Aries (Р-D12)', () => {
    const known = chartGeometry(chartFixture('known'), options)
    expect(known.reference).toEqual({ kind: 'asc', longitude: 164.7 })
    expect(known.axes?.find((a) => a.id === 'asc')?.angle).toBeCloseTo(Math.PI)
    for (const name of ['range', 'unknown'] as const) {
      const g = chartGeometry(chartFixture(name), options)
      expect(g.reference).toEqual({ kind: 'aries0', longitude: 0 })
      expect(g.signs[0]?.start).toBeCloseTo(Math.PI)
    }
  })

  it('places every body on its real longitude; aspects end on those angles, not on spread glyphs', () => {
    for (const name of CHART_FIXTURE_NAMES) {
      const chart = chartFixture(name)
      const g = chartGeometry(chart, options)
      const ref = g.reference.longitude
      chart.bodies.forEach((body) => {
        const placed = g.bodies.find((b) => b.id === body.id)
        expect(placed?.angle).toBeCloseTo(longitudeAngle(body.reference_longitude, ref))
      })
      expect(g.aspects).toHaveLength(chart.aspects.length)
      g.aspects.forEach((aspect) => {
        expect(aspect.from).toBeCloseTo(g.bodies.find((b) => b.id === aspect.a)?.angle ?? NaN)
        expect(aspect.to).toBeCloseTo(g.bodies.find((b) => b.id === aspect.b)?.angle ?? NaN)
      })
    }
  })

  it('draws houses and axes only in known (Р-D6, Р-D27); polar has axes without houses', () => {
    expect(chartGeometry(chartFixture('known'), options).houses).toHaveLength(12)
    expect(chartGeometry(chartFixture('stellium'), options).houses).toHaveLength(12)
    const polarChart = chartGeometry(chartFixture('polar'), options)
    expect(polarChart.houses).toBeNull()
    expect(polarChart.axes).not.toBeNull()
    expect(polarChart.warnings).toEqual([{ code: 'houses_unavailable' }])
    for (const name of ['range', 'unknown'] as const) {
      const g = chartGeometry(chartFixture(name), options)
      expect(g.houses).toBeNull()
      expect(g.axes).toBeNull()
    }
  })

  it('gives degrees only in known (Р-D15)', () => {
    expect(chartGeometry(chartFixture('known'), options).bodies.every((b) => b.degree)).toBe(true)
    expect(chartGeometry(chartFixture('range'), options).bodies.every((b) => b.degree === null)).toBe(true)
    expect(chartGeometry(chartFixture('unknown'), options).bodies.every((b) => b.degree === null)).toBe(true)
  })

  it('marks possible signs only from bodies with several, and draws intervals only where sent', () => {
    const range = chartGeometry(chartFixture('range'), options)
    expect(range.signs.filter((s) => s.possible).map((s) => s.id)).toEqual(['aries', 'taurus'])
    expect(range.bodies.filter((b) => b.range).map((b) => b.id)).toEqual(['moon'])
    const unknown = chartGeometry(chartFixture('unknown'), options)
    expect(unknown.bodies.some((b) => b.range)).toBe(false)
    expect(unknown.signs.filter((s) => s.possible).map((s) => s.id)).toEqual(['aries', 'taurus'])
    expect(chartGeometry(chartFixture('known'), options).signs.some((s) => s.possible)).toBe(false)
  })

  it('keeps null retrograde as null (Р-D26)', () => {
    const g = chartGeometry(chartFixture('unknown'), options)
    expect(g.bodies.find((b) => b.id === 'mercury')?.retrograde).toBeNull()
    expect(bodyLine(g.bodies.find((b) => b.id === 'mercury') as (typeof g.bodies)[number]).retrograde).toBe('ретроградность не определена')
  })

  it('spreads the stellium glyphs apart in their real order', () => {
    const g = chartGeometry(chartFixture('stellium'), options)
    const byLongitude = [...g.bodies].sort((a, b) => a.referenceLongitude - b.referenceLongitude)
    const cluster = byLongitude.filter((b) => b.referenceLongitude > 95 && b.referenceLongitude < 110)
    expect(cluster).toHaveLength(5)
    for (let i = 1; i < cluster.length; i++) {
      const prev = cluster[i - 1] as (typeof cluster)[number]
      const cur = cluster[i] as (typeof cluster)[number]
      expect(sweep(prev.labelAngle, cur.labelAngle)).toBeGreaterThanOrEqual(SEP - 1e-9)
      expect(sweep(prev.labelAngle, cur.labelAngle)).toBeLessThan(Math.PI)
    }
    expect(cluster.some((b) => b.displaced)).toBe(true)
    // Bodies far from the cluster stay where they are.
    expect(g.bodies.find((b) => b.id === 'moon')?.displaced).toBe(false)
  })

  it('refuses a chart it cannot draw whole', () => {
    const bad = chartFixture('known')
    bad.bodies[0] = { ...(bad.bodies[0] as (typeof bad.bodies)[number]), reference_longitude: 360 }
    expect(() => chartGeometry(bad, options)).toThrow(ChartGeometryError)
    const missing = chartFixture('known')
    missing.bodies.pop()
    expect(() => chartGeometry(missing, options)).toThrow(ChartGeometryError)
    const orphan = chartFixture('known')
    orphan.bodies = orphan.bodies.filter((b) => b.id !== 'pluto')
    expect(tryChartGeometry(orphan, options)).toBeNull()
  })
})

describe('spreadLabels', () => {
  it('leaves separated angles alone and spreads close ones symmetrically', () => {
    expect(spreadLabels([0, 1, 2], 0.1)).toEqual([0, 1, 2])
    const out = spreadLabels([1, 1.02], 0.1)
    expect(close(out[0] as number, 0.96)).toBeLessThan(1e-9)
    expect(close(out[1] as number, 1.06)).toBeLessThan(1e-9)
  })

  it('handles a cluster across 0', () => {
    const out = spreadLabels([0.01, Math.PI * 2 - 0.01], 0.1)
    expect(close(out[1] as number, Math.PI * 2 - 0.05)).toBeLessThan(1e-9)
    expect(close(out[0] as number, 0.05)).toBeLessThan(1e-9)
  })
})

describe('chart texts', () => {
  it('formats degrees within the sign', () => {
    expect(degreeInSign(71.3)).toEqual({ degrees: 11, minutes: 18 })
    expect(formatDegree(degreeInSign(29.999))).toBe('29°59′')
    expect(formatDegree({ degrees: 5, minutes: 3 })).toBe('5°03′')
  })

  it('names possible signs without choosing one', () => {
    expect(signsPhrase(['aries'])).toBe('Овен')
    expect(signsPhrase(['aries', 'taurus'])).toBe('Овен или Телец')
  })

  it('explains range and unknown, and reads unknown warnings neutrally', () => {
    expect(modeNote('known', { reference_moment: 'birth_moment' })).toBeNull()
    expect(modeNote('range', { reference_moment: 'interval_midpoint', uncertainty_minutes: 60 })).toContain('±60 мин')
    expect(modeNote('unknown', { reference_moment: 'local_noon' })).toContain('дома и асцендент не строятся')
    expect(warningText({ code: 'sign_boundary', body: 'saturn' })).toContain('Сатурн')
    expect(warningText({ code: 'something_new' })).toContain('уточнение')
  })
})
