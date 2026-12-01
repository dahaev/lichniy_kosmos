import { describe, expect, it } from 'vitest'

import { compositionNames, compositions } from './compositions'
import { snapshotOf } from './interpolate'
import { EDGE_RAMP_PX, exposedEdges, platePlacement } from './placement'
import { plates } from './plates'
import { frameOf } from './sceneStore'

const viewports = [
  { width: 1440, height: 900 },
  { width: 1920, height: 1080 },
  { width: 768, height: 1024 },
  { width: 390, height: 844 },
  { width: 375, height: 667 },
]

describe('exposedEdges (Д-2, SCR-06 §0.21)', () => {
  it('stays 0 off screen and ramps over EDGE_RAMP_PX once an edge enters the viewport', () => {
    const plate = { width: 1000, height: 600 }
    const at = (x: number, y: number) => exposedEdges({ x, y, scale: 1, groundVeil: 0, edgeVeil: 0, focusVeil: 0 }, plate, { width: 1000 })
    expect(at(0, 0)).toEqual({ right: 0, top: 0 })
    expect(at(10, -5)).toEqual({ right: 0, top: 0 })
    expect(at(-EDGE_RAMP_PX / 2, EDGE_RAMP_PX / 2)).toEqual({ right: 0.5, top: 0.5 })
    expect(at(-200, 300)).toEqual({ right: 1, top: 1 })
  })

  // The right and top veils must not change any approved frame at rest: they
  // only appear while a camera move exposes the plate's edge. Creation and
  // result keep the planet alone under the focus veil, so a veil there is
  // sky over sky.
  for (const name of compositionNames) {
    for (const orientation of ['landscape', 'portrait'] as const) {
      it(`${name}/${orientation}: no exposed edge at rest outside creation`, () => {
        const composition = compositions[name][orientation]
        for (const viewport of viewports) {
          const snapshot = snapshotOf(frameOf(viewport, composition), composition, { x: 0, y: 0 })
          const placement = platePlacement(snapshot, plates[composition.plate])
          const exposed = exposedEdges(placement, plates[composition.plate], viewport)
          if (composition.focusVeil === 1) continue
          expect({ viewport, ...exposed }).toEqual({ viewport, right: 0, top: 0 })
        }
      })
    }
  }
})
