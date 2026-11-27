import { normalize, sweep, type Angle, type ChartGeometry } from '@/chart/chartGeometry'

/**
 * The choreography of SCR-06 as data (§0.6, §0.18, V2): when each element
 * enters, in milliseconds from the gate «initial finished and the chart
 * arrived». No timers and no animation frames here: the wheel turns the plan
 * into CSS animation delays, the view reads the phase boundaries from it.
 *
 * V2 direction: the instrument is first seen in depth — a tilted system of
 * orbits around the planet — and lies down into the plane of the chart once
 * the bodies have reached their longitudes. Events overlap instead of
 * waiting for each other; nothing on screen stands still before the finale.
 */
export type RenderPhase = 'initial' | 'celestial_arrival' | 'orbital_alignment' | 'chart_reveal' | 'ambient' | 'complete'

/**
 * full    — WebGL high/medium: everything; trails on high only (Р-D35);
 * lite    — WebGL low and the SVG poster: no trails, no motes, lines fade in;
 * reduced — prefers-reduced-motion, a skip, a repeated visit: the final frame at once.
 */
export type CreationMode = 'full' | 'lite' | 'reduced'

export interface Timed {
  at: number
  duration: number
}

export interface BodyCue {
  id: string
  appear: Timed
  /** Travel along the body ring; `from` is where it lights up, a deterministic offset behind the real angle. */
  travel: Timed & { from: Angle; to: Angle }
  /** The moment it stands on its real longitude. */
  arrive: number
  /** Glyph and degree: after arrival and once the chart lies flat (§0.1 п. 3). */
  label: number
}

export interface CreationPlan {
  mode: CreationMode
  phases: { phase: RenderPhase; at: number; duration: number }[]
  /** The three rings of the orbit system, drawn in depth. */
  rings: Timed[]
  /** The tilted system lies down into the plane of the chart; the bodies shrink to markers meanwhile. */
  flatten: Timed
  /** The slow pull of the camera from the immersion to the chart, ending with the flattening. */
  camera: Timed
  bodies: BodyCue[]
  aspects: Timed[]
  zodiac: { ring: Timed; ticks: Timed; signs: Timed[] }
  horizon: Timed | null
  meridian: Timed | null
  houses: Timed[]
  possible: Timed | null
  ranges: Timed | null
  /** The «0° Овна» mark on the left when the reference is not the ASC. */
  referenceMark: Timed | null
  /** One breath of light over the finished chart. */
  finale: Timed
  trails: boolean
  /** Total length from the gate to the ambient frame. */
  end: number
}

const DEG = Math.PI / 180

/** Starting values (MOTION_SPEC §3), tuned in the V2 browser review. */
export const timing = {
  /** `initial`: the camera move from the access frame; CosmosCanvas flies it (cameraRoute). */
  initial: 1400,
  ringStagger: 140,
  ring: 1000,
  appearStart: 200,
  appearStagger: 80,
  appear: 700,
  travelStart: 650,
  travelStagger: 70,
  travel: 2200,
  flattenStart: 2700,
  flatten: 1600,
  /** Labels begin a moment before the plane is fully flat, so the last bodies are not left bare. */
  labelLead: 300,
  labelStagger: 45,
  label: 240,
  aspectLead: 50,
  aspectStagger: 80,
  aspect: 500,
  /** The zodiac starts engraving while the plane is still settling. */
  zodiacLead: 350,
  zodiacRing: 900,
  ticksDelay: 150,
  ticks: 900,
  signsDelay: 200,
  signStagger: 40,
  sign: 400,
  horizonDelay: 750,
  horizon: 700,
  meridianDelay: 1050,
  meridian: 600,
  houseDelay: 1300,
  houseStagger: 45,
  house: 400,
  possibleDelay: 750,
  possible: 800,
  rangeDelay: 950,
  range: 700,
  finale: 900,
  /** The finale never ends before this + its length, so even a sparse chart keeps MOTION_SPEC's 8 s with the camera. */
  finaleFloor: 5700,
} as const

/** Where a body lights up: 40° + 6° per index behind its real angle, never random (§0.7). */
export function travelOffset(index: number): Angle {
  return (40 + 6 * index) * DEG
}

const ends = (t: Timed | null | undefined) => (t ? t.at + t.duration : 0)

function reveal(geometry: ChartGeometry, start: number) {
  const t = timing
  // Signs engrave counter-clockwise from 9 o'clock, the direction longitudes grow.
  const order = [...geometry.signs].map((s, i) => ({ i, d: sweep(Math.PI, s.start) })).sort((a, b) => a.d - b.d)
  const signs = new Array<Timed>(12)
  order.forEach(({ i }, k) => {
    signs[i] = { at: start + t.signsDelay + k * t.signStagger, duration: t.sign }
  })
  const axes = geometry.axes !== null
  const houses = (geometry.houses ?? []).map((_, k) => ({ at: start + t.houseDelay + k * t.houseStagger, duration: t.house }))
  const uncertain = geometry.signs.some((s) => s.possible)
  const ranged = geometry.bodies.some((b) => b.range)
  return {
    zodiac: { ring: { at: start, duration: t.zodiacRing }, ticks: { at: start + t.ticksDelay, duration: t.ticks }, signs },
    horizon: axes ? { at: start + t.horizonDelay, duration: t.horizon } : null,
    meridian: axes ? { at: start + t.meridianDelay, duration: t.meridian } : null,
    houses,
    possible: uncertain ? { at: start + t.possibleDelay, duration: t.possible } : null,
    ranges: ranged ? { at: start + t.rangeDelay, duration: t.range } : null,
    referenceMark: geometry.reference.kind === 'aries0' ? { at: start + t.horizonDelay, duration: t.horizon } : null,
  }
}

/** `trails` defaults to the full mode; the screen keeps them to the high tier only (Р-D35). */
export function planCreation(geometry: ChartGeometry, mode: CreationMode, options: { trails?: boolean } = {}): CreationPlan {
  const t = timing
  const flatten = { at: t.flattenStart, duration: t.flatten }
  const flat = flatten.at + flatten.duration
  const bodies: BodyCue[] = geometry.bodies.map((body, i) => {
    const at = t.travelStart + i * t.travelStagger
    return {
      id: body.id,
      appear: { at: t.appearStart + i * t.appearStagger, duration: t.appear },
      travel: { at, duration: t.travel, from: body.angle - travelOffset(i), to: body.angle },
      arrive: at + t.travel,
      label: Math.max(at + t.travel, flat - t.labelLead + i * t.labelStagger),
    }
  })
  const aspectStart = flat - t.aspectLead
  const aspects = geometry.aspects.map((_, k) => ({ at: aspectStart + k * t.aspectStagger, duration: t.aspect }))
  const revealStart = flat - t.zodiacLead
  const rest = reveal(geometry, revealStart)
  const last = Math.max(
    ...aspects.map(ends),
    ...rest.zodiac.signs.map(ends),
    ends(rest.zodiac.ticks),
    ends(rest.meridian),
    ...rest.houses.map(ends),
    ends(rest.possible),
    ends(rest.ranges),
  )
  // A sparse chart gets a longer breath, not a pause.
  const finaleAt = last - 100
  const finale = { at: finaleAt, duration: Math.max(t.finale, t.finaleFloor + t.finale - finaleAt) }
  return {
    mode,
    phases: [
      { phase: 'celestial_arrival', at: 0, duration: t.travelStart },
      { phase: 'orbital_alignment', at: t.travelStart, duration: flat - t.travelStart },
      { phase: 'chart_reveal', at: flat, duration: ends(finale) - flat },
    ],
    rings: [0, 1, 2].map((k) => ({ at: k * t.ringStagger, duration: t.ring })),
    flatten,
    camera: { at: 0, duration: flat },
    bodies,
    aspects,
    ...rest,
    finale,
    trails: mode === 'full' && (options.trails ?? true),
    end: ends(finale),
  }
}

/** Phase at `elapsed` ms after the gate; `null` elapsed means the gate is still closed. */
export function phaseAt(plan: CreationPlan, elapsed: number | null): RenderPhase {
  if (elapsed === null) return 'initial'
  if (plan.mode === 'reduced' || elapsed >= plan.end) return 'ambient'
  let current: RenderPhase = 'celestial_arrival'
  for (const p of plan.phases) if (elapsed >= p.at) current = p.phase
  return current
}

/** The server's `ready` turns the calm frame into `complete`; it never cuts the choreography short (Р-D21). */
export function mergePhase(render: RenderPhase, ready: boolean): RenderPhase {
  return render === 'ambient' && ready ? 'complete' : render
}

/** The angle a body's group starts its travel at, unwrapped so the CSS rotation runs forward. */
export function unwrappedFrom(cue: BodyCue): Angle {
  return cue.travel.to - normalize(cue.travel.to - cue.travel.from)
}
