import { RINGS, type Angle } from '@/chart/chartGeometry'
import type { SceneFrame } from '@/scene/layout'
import { CREATION_RINGS } from '@/scene/compositions'

/**
 * Smallest angle between two body glyphs on a wheel of this radius. The hero
 * of SCR-07 must spread the glyphs exactly as the final frame of SCR-06 does
 * (Р-E10), so this is the formula of `CreationView` and must stay equal to it.
 */
export function labelSeparation(radius: number, showDegrees: boolean): Angle {
  const glyph = radius < 220 ? 17 : 22
  return Math.max(6 * (Math.PI / 180), glyph / (radius * RINGS.glyphs), showDegrees ? 36 / (radius * RINGS.degrees) : 0)
}

/** The wheel of the hero stands on the scene planet, as in SCR-06: the planet is its inner circle. */
export function heroWheel(frame: SceneFrame | null): { x: number; y: number; radius: number; size: number } | null {
  if (!frame) return null
  const radius = frame.planet.r / CREATION_RINGS.planet
  return { x: frame.planet.x, y: frame.planet.y, radius, size: radius * 2 }
}

/** Degrees get their own track between the glyphs and the zodiac; below this radius it is too narrow (SCR-06 Р-D40). */
export function heroShowsDegrees(stacked: boolean, radius: number): boolean {
  return !stacked && radius >= 300
}
