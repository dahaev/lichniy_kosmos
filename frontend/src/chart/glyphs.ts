import type { BodyId, SignId } from './types'

/**
 * TEMPORARY hairline glyphs of the bodies and signs (Р-D23, Q16): drawn on
 * the 24-unit grid of CosmosIcon, stroked, never filled except the Sun's
 * centre. SVG, not Unicode: iOS turns ♈…♓ into emoji (SCR-06 §0.10).
 */
export interface Glyph {
  /** Stroked paths. */
  strokes: readonly string[]
  /** Filled paths (dots). */
  fills?: readonly string[]
}

function circle(cx: number, cy: number, r: number): string {
  return `M${String(cx - r)} ${String(cy)}a${String(r)} ${String(r)} 0 1 0 ${String(2 * r)} 0a${String(r)} ${String(r)} 0 1 0 ${String(-2 * r)} 0`
}

export const bodyGlyphs: Record<BodyId, Glyph> = {
  sun: { strokes: [circle(12, 12, 7.5)], fills: [circle(12, 12, 1.5)] },
  moon: { strokes: ['M14.5 4.2a8 8 0 1 0 0 15.6a10 10 0 0 1 0-15.6z'] },
  mercury: { strokes: [circle(12, 12.5, 4.2), 'M12 16.7V22M9.4 19.6h5.2', 'M8.2 3.5a4 4 0 0 0 7.6 0'] },
  venus: { strokes: [circle(12, 9, 5.2), 'M12 14.2V22M8.6 18.4h6.8'] },
  mars: { strokes: [circle(9.5, 14.5, 5.5), 'M13.4 10.6 20 4M14.6 4H20v5.4'] },
  jupiter: { strokes: ['M5 8.4C5 5.6 7.2 4 9.6 4c2.6 0 4.4 1.8 4.4 4.1 0 3.2-3.6 5.9-9 8.4H20.5', 'M16.5 3.5v17'] },
  saturn: { strokes: ['M8.5 2.5V16M5.5 5.5h6', 'M8.5 11.5c1-2.2 3-3.6 5.2-3.6 2.4 0 3.8 1.7 3.8 3.9 0 3-3.4 4.4-3.4 7 0 1.3.9 2 2 2'] },
  uranus: { strokes: ['M6 3v11M18 3v11M6 8.5h12M12 3v13.3', circle(12, 19, 2.3)] },
  neptune: { strokes: ['M5 4v4.2a7 7 0 0 0 14 0V4', 'M12 3v18.5M8.6 18h6.8'] },
  pluto: { strokes: ['M6.5 4.5a5.5 5.5 0 0 0 11 0', circle(12, 5.5, 2.3), 'M12 10v12M8.6 16.6h6.8'] },
}

export const signGlyphs: Record<SignId, Glyph> = {
  aries: { strokes: ['M12 21V9.5C12 5.6 10 3 7.4 3 5.2 3 3.6 4.8 3.6 7c0 2.4 1.4 3.8 2.6 4', 'M12 9.5C12 5.6 14 3 16.6 3c2.2 0 3.8 1.8 3.8 4 0 2.4-1.4 3.8-2.6 4'] },
  taurus: { strokes: [circle(12, 15, 5.5), 'M4 3.5c1 3.6 4 6 8 6s7-2.4 8-6'] },
  gemini: { strokes: ['M5 3.5c4 1.4 10 1.4 14 0M5 20.5c4-1.4 10-1.4 14 0', 'M9 4.4v15.2M15 4.4v15.2'] },
  cancer: { strokes: [circle(7, 9.2, 2.6), 'M4.4 9.2C5.4 6.1 8.4 4.5 12 4.5c3.3 0 6 1.2 7.5 3.5', circle(17, 14.8, 2.6), 'M19.6 14.8c-1 3.1-4 4.7-7.6 4.7-3.3 0-6-1.2-7.5-3.5'] },
  leo: { strokes: [circle(7, 15.5, 2.8), 'M9.6 14.5C8.6 11.8 8 10 8 8.4a4.5 4.5 0 0 1 9 0c0 3-3 6-3 9.6 0 1.9 1.2 3 2.7 3 1 0 1.8-.5 2.5-1.2'] },
  virgo: {
    strokes: [
      'M3.8 6.5c1.2 0 2 .8 2 2V18',
      'M5.8 9c0-1.6 1-2.5 2.3-2.5s2.3.9 2.3 2.5v9',
      'M10.4 9c0-1.6 1-2.5 2.3-2.5S15 7.4 15 9v8.4c0 1.7.8 3.1 2.6 3.1',
      'M15 13.2c2.5-1.1 5-.3 5 2.1 0 2.8-3.2 4.3-6 5.3',
    ],
  },
  libra: { strokes: ['M4 19.5h16', 'M4 15.5h4.6a4.6 4.6 0 1 1 6.8 0H20'] },
  scorpio: {
    strokes: [
      'M3.5 6.5c1.2 0 2 .8 2 2V18',
      'M5.5 9c0-1.6 1-2.5 2.3-2.5s2.3.9 2.3 2.5v9',
      'M10.1 9c0-1.6 1-2.5 2.3-2.5s2.3.9 2.3 2.5v8.5c0 1.6 1 2.5 2.5 2.5h3.3',
      'M18.3 17.6 20.7 20l-2.4 2.4',
    ],
  },
  sagittarius: { strokes: ['M4 20 20 4', 'M12.5 4H20v7.5', 'M7 12.5l4.5 4.5'] },
  capricorn: { strokes: ['M3.5 6c1.5 0 2.5 1 3 3l3 9 3-11c.6-2 1.8-3 3.3-3 2 0 3.2 1.5 3.2 3.7 0 2.6-1.3 4.9-2.8 7', circle(17.3, 17.6, 2.6)] },
  aquarius: { strokes: ['M3 10.2l3-3 3 3 3-3 3 3 3-3 3 3', 'M3 16.2l3-3 3 3 3-3 3 3 3-3 3 3'] },
  pisces: { strokes: ['M5.5 3.5C8.5 5.9 10 8.8 10 12s-1.5 6.1-4.5 8.5', 'M18.5 3.5C15.5 5.9 14 8.8 14 12s1.5 6.1 4.5 8.5', 'M6.5 12h11'] },
}
