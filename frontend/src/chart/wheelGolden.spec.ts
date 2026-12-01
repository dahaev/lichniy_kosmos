import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

import { chartGeometry } from './chartGeometry'
import type { Chart } from './types'

/**
 * Shared wheel fixtures (SCR-06 Р-D20, ARCH §14): the Go renderer of the PDF
 * writes backend/testdata/wheel from the golden charts of ASTRO-02; this test
 * proves the site puts every body, glyph and house cusp on the same angles.
 */
const root = path.resolve(process.cwd(), '../backend/testdata')
const names = readdirSync(path.join(root, 'wheel')).filter((f) => f.endsWith('.json'))

interface WheelGolden {
  separation_deg: number
  reference: number
  bodies: Record<string, [number, number]>
  houses?: number[]
  possible_signs: string[]
}

describe('wheel geometry matches the PDF renderer', () => {
  it('has fixtures', () => {
    expect(names.length).toBeGreaterThan(3)
  })
  for (const name of names) {
    it(name, () => {
      const chart = JSON.parse(readFileSync(path.join(root, 'charts', name), 'utf8')) as Chart
      const golden = JSON.parse(readFileSync(path.join(root, 'wheel', name), 'utf8')) as WheelGolden
      const g = chartGeometry(chart, { minLabelSeparation: (golden.separation_deg * Math.PI) / 180 })
      expect(g.reference.longitude).toBeCloseTo(golden.reference, 6)
      for (const body of g.bodies) {
        const [angle, label] = golden.bodies[body.id] ?? [NaN, NaN]
        expect(body.angle).toBeCloseTo(angle, 5)
        expect(body.labelAngle).toBeCloseTo(label, 5)
      }
      expect((g.houses ?? []).map((h) => h.angle)).toEqual((golden.houses ?? []).map((a) => expect.closeTo(a, 5) as unknown as number))
      expect(g.signs.filter((s) => s.possible).map((s) => s.id)).toEqual(golden.possible_signs)
    })
  }
})
