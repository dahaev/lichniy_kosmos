import { BODY_IDS, SIGN_IDS, type AspectKind, type BodyId, type Chart, type ChartMode, type SignId } from './types'

/**
 * Chart → geometry of the wheel: the only place where longitudes become
 * angles (SCR-06 §0.7, Р-D10). Deterministic and free of astronomy: signs,
 * possible signs, intervals, aspects, houses and angles are drawn exactly as
 * the server sent them. WebGL, the SVG wheel and SCR-07 share this model, so
 * a body lands on the same pixel in every renderer.
 *
 * Unit system: centre (0, 0), radius 1 = outer edge of the zodiac band.
 * Angles in radians, counter-clockwise, 0 = 3 o'clock (y up); `polar`
 * returns screen coordinates (y down).
 */
export type Angle = number

/** Radii of the instrument, in fractions of the zodiac's outer radius. */
export const RINGS = {
  zodiacOuter: 1,
  zodiacInner: 0.86,
  /** Degrees between the glyphs and the zodiac band, on their own track so they never cover a glyph. */
  degrees: 0.8,
  /** Body glyphs sit between the body ring and the zodiac band. */
  glyphs: 0.72,
  /** The ring the bodies travel and stop on. */
  bodies: 0.615,
  /** House numbers between the aspect circle and the body ring. */
  houseNumbers: 0.557,
  /** Aspect chords are drawn inside this circle. */
  aspects: 0.5,
  /** The planet plate fills the centre up to here (scene composition `creation`). */
  planet: 0.3,
} as const

export type ChartReferenceKind = 'aries0' | 'asc'

export interface SignSector {
  id: SignId
  start: Angle
  end: Angle
  /** Middle of the sector, for the glyph. */
  mid: Angle
  /** One of the signs a body with several possible signs may be in (range/unknown only). */
  possible: boolean
}

export interface BodyPlacement {
  id: BodyId
  index: number
  referenceLongitude: number
  /** The real longitude on screen: where the body's mark stands. */
  angle: Angle
  /** Where its glyph stands after spreading (Р-D7); equals `angle` unless moved. */
  labelAngle: Angle
  displaced: boolean
  sign: SignId
  possibleSigns: SignId[]
  /** `null`: the server could not tell (range/unknown); never replaced by false. */
  retrograde: boolean | null
  /** Arc of the longitude interval, only when the server sent one. */
  range: { from: Angle; to: Angle } | null
  /** Degree within the sign; shown only in `known` (Р-D15). */
  degree: { degrees: number; minutes: number } | null
}

export interface AspectLine {
  a: BodyId
  b: BodyId
  kind: AspectKind
  /** End points: the real angles of both bodies, never the spread glyphs. */
  from: Angle
  to: Angle
}

export interface HouseCusp {
  number: number
  angle: Angle
  /** Middle of the house, for its number. */
  mid: Angle
}

export interface AxisAngle {
  id: 'asc' | 'mc' | 'dsc' | 'ic'
  angle: Angle
}

export interface ChartGeometry {
  mode: ChartMode
  reference: { kind: ChartReferenceKind; longitude: number }
  signs: SignSector[]
  bodies: BodyPlacement[]
  aspects: AspectLine[]
  houses: HouseCusp[] | null
  axes: AxisAngle[] | null
  warnings: { code: string; body?: BodyId }[]
}

export interface GeometryOptions {
  /** Smallest angle between two body glyphs before they are spread apart. */
  minLabelSeparation: Angle
}

export class ChartGeometryError extends Error {
  override name = 'ChartGeometryError'
}

const TAU = Math.PI * 2
const DEG = Math.PI / 180

export function normalize(angle: Angle): Angle {
  const a = angle % TAU
  return a < 0 ? a + TAU : a
}

/** Longitude → angle: the reference stands at 9 o'clock, longitudes grow counter-clockwise (Р-D12). */
export function longitudeAngle(longitude: number, reference: number): Angle {
  return normalize(Math.PI + (longitude - reference) * DEG)
}

export function polar(radius: number, angle: Angle): { x: number; y: number } {
  return { x: radius * Math.cos(angle), y: -radius * Math.sin(angle) }
}

/** Counter-clockwise distance from `from` to `to`, 0…2π. */
export function sweep(from: Angle, to: Angle): Angle {
  return normalize(to - from)
}

function validLongitude(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 && value < 360
}

/** A wheel is drawn whole or not at all: a partial chart would mislead (§0.7). */
function validate(chart: Chart): void {
  if (chart.bodies.length !== BODY_IDS.length) throw new ChartGeometryError(`expected ${String(BODY_IDS.length)} bodies, got ${String(chart.bodies.length)}`)
  const seen = new Set<string>()
  for (const body of chart.bodies) {
    if (!BODY_IDS.includes(body.id)) throw new ChartGeometryError(`unknown body ${body.id}`)
    if (seen.has(body.id)) throw new ChartGeometryError(`duplicate body ${body.id}`)
    seen.add(body.id)
    if (!validLongitude(body.reference_longitude)) throw new ChartGeometryError(`${body.id}: longitude out of range`)
    if (!SIGN_IDS.includes(body.sign)) throw new ChartGeometryError(`${body.id}: unknown sign`)
    if (body.longitude_range && (!validLongitude(body.longitude_range.from) || !validLongitude(body.longitude_range.to))) {
      throw new ChartGeometryError(`${body.id}: interval out of range`)
    }
  }
  for (const aspect of chart.aspects) {
    if (!seen.has(aspect.a) || !seen.has(aspect.b)) throw new ChartGeometryError(`aspect ${aspect.a}-${aspect.b} names a missing body`)
  }
  for (const house of chart.houses ?? []) {
    if (!validLongitude(house.longitude)) throw new ChartGeometryError(`house ${String(house.number)}: longitude out of range`)
  }
  if (chart.angles && ![chart.angles.asc, chart.angles.mc, chart.angles.dsc, chart.angles.ic].every(validLongitude)) {
    throw new ChartGeometryError('angles out of range')
  }
}

/** Р-D12: ASC on the left in `known` when it was calculated, 0° Aries otherwise. */
function referenceOf(chart: Chart): ChartGeometry['reference'] {
  if (chart.mode === 'known' && chart.angles) return { kind: 'asc', longitude: chart.angles.asc }
  return { kind: 'aries0', longitude: 0 }
}

/** Display formatting only: the degree within the sign, to the minute. */
export function degreeInSign(longitude: number): { degrees: number; minutes: number } {
  const total = Math.round((longitude % 30) * 60)
  const wrapped = total >= 30 * 60 ? 30 * 60 - 1 : total
  return { degrees: Math.floor(wrapped / 60), minutes: wrapped % 60 }
}

/**
 * Spreads glyphs that would overlap, keeping their order around the circle
 * (Р-D7). Clusters of glyphs closer than `separation` are laid out evenly,
 * centred on the cluster's mean angle; clusters that then touch are merged
 * and laid out again until none overlap.
 */
export function spreadLabels(angles: readonly Angle[], separation: Angle): Angle[] {
  const n = angles.length
  if (n === 0) return []
  if (n * separation >= TAU) return angles.map((_, i) => normalize((i / n) * TAU))
  const order = angles.map((angle, index) => ({ angle: normalize(angle), index })).sort((a, b) => a.angle - b.angle)
  // Start the walk after the widest gap, so no cluster wraps through the start.
  let widest = 0
  let gapAt = 0
  order.forEach((item, i) => {
    const next = order[(i + 1) % n] as (typeof order)[number]
    const gap = i === n - 1 ? next.angle + TAU - item.angle : next.angle - item.angle
    if (gap > widest) {
      widest = gap
      gapAt = (i + 1) % n
    }
  })
  const base = (order[gapAt] as (typeof order)[number]).angle
  const walk = Array.from({ length: n }, (_, k) => {
    const item = order[(gapAt + k) % n] as (typeof order)[number]
    return { index: item.index, angle: base + sweep(base, item.angle) }
  })

  type Cluster = { first: number; count: number; center: number }
  let clusters: Cluster[] = walk.map((item, i) => ({ first: i, count: 1, center: item.angle }))
  const span = (c: Cluster) => (c.count - 1) * separation
  for (let changed = true; changed; ) {
    changed = false
    const merged: Cluster[] = []
    for (const cluster of clusters) {
      const previous = merged.at(-1)
      if (previous && cluster.center - span(cluster) / 2 - (previous.center + span(previous) / 2) < separation - 1e-9) {
        const count = previous.count + cluster.count
        let sum = 0
        for (let k = previous.first; k < previous.first + count; k++) sum += (walk[k] as (typeof walk)[number]).angle
        merged[merged.length - 1] = { first: previous.first, count, center: sum / count }
        changed = true
      } else {
        merged.push(cluster)
      }
    }
    clusters = merged
  }

  const result = new Array<Angle>(n)
  for (const cluster of clusters) {
    const start = cluster.center - span(cluster) / 2
    for (let k = 0; k < cluster.count; k++) {
      const item = walk[cluster.first + k] as (typeof walk)[number]
      result[item.index] = normalize(start + k * separation)
    }
  }
  return result
}

function angularDistance(a: Angle, b: Angle): number {
  const d = Math.abs(normalize(a) - normalize(b))
  return Math.min(d, TAU - d)
}

export function chartGeometry(chart: Chart, options: GeometryOptions): ChartGeometry {
  validate(chart)
  const reference = referenceOf(chart)
  const at = (longitude: number) => longitudeAngle(longitude, reference.longitude)

  // Several possible signs exist only where the server says the time interval allows them (Р-D14).
  const uncertainSigns = new Set<SignId>(chart.bodies.filter((b) => b.possible_signs.length > 1).flatMap((b) => b.possible_signs))
  const signs: SignSector[] = SIGN_IDS.map((id, i) => {
    const start = at(i * 30)
    return { id, start, end: normalize(start + 30 * DEG), mid: normalize(start + 15 * DEG), possible: uncertainSigns.has(id) }
  })

  const ordered = BODY_IDS.map((id) => chart.bodies.find((b) => b.id === id) as Chart['bodies'][number])
  const angles = ordered.map((b) => at(b.reference_longitude))
  const labels = spreadLabels(angles, options.minLabelSeparation)
  const bodies: BodyPlacement[] = ordered.map((body, index) => {
    const angle = angles[index] as Angle
    const labelAngle = labels[index] as Angle
    return {
      id: body.id,
      index,
      referenceLongitude: body.reference_longitude,
      angle,
      labelAngle,
      displaced: angularDistance(angle, labelAngle) > 1e-6,
      sign: body.sign,
      possibleSigns: [...body.possible_signs],
      retrograde: body.retrograde,
      range: body.longitude_range ? { from: at(body.longitude_range.from), to: at(body.longitude_range.to) } : null,
      degree: chart.mode === 'known' ? degreeInSign(body.reference_longitude) : null,
    }
  })
  const angleOf = new Map(bodies.map((b) => [b.id, b.angle]))
  const aspects: AspectLine[] = chart.aspects.map((aspect) => ({
    a: aspect.a,
    b: aspect.b,
    kind: aspect.kind,
    from: angleOf.get(aspect.a) as Angle,
    to: angleOf.get(aspect.b) as Angle,
  }))

  // Houses and axes only in `known` (Р-D27; unknown never has them, Р-D6).
  const known = chart.mode === 'known'
  const cusps = known && chart.houses?.length === 12 ? [...chart.houses].sort((a, b) => a.number - b.number) : null
  const houses = cusps
    ? cusps.map((house, i) => {
        const angle = at(house.longitude)
        const next = at((cusps[(i + 1) % 12] as (typeof cusps)[number]).longitude)
        return { number: house.number, angle, mid: normalize(angle + sweep(angle, next) / 2) }
      })
    : null
  const axes =
    known && chart.angles
      ? (['asc', 'mc', 'dsc', 'ic'] as const).map((id) => ({ id, angle: at((chart.angles as NonNullable<Chart['angles']>)[id]) }))
      : null

  return {
    mode: chart.mode,
    reference,
    signs,
    bodies,
    aspects,
    houses,
    axes,
    warnings: chart.warnings.map((w) => ({ code: w.code, ...(w.body ? { body: w.body } : {}) })),
  }
}

/** Safe wrapper for screens: an invalid chart draws nothing and is reported once. */
export function tryChartGeometry(chart: Chart, options: GeometryOptions): ChartGeometry | null {
  try {
    return chartGeometry(chart, options)
  } catch (cause) {
    if (cause instanceof ChartGeometryError) {
      console.error('[chart]', cause.message)
      return null
    }
    throw cause
  }
}
