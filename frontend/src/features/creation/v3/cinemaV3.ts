import type { ChartGeometry } from '@/chart/chartGeometry'

import type { CreationPlan, RenderPhase } from '../creationTimeline'

/*
 * SCR-06 V3 «Небо рождения» — the creation animation approved by the owner
 * on 01.12.2026 (CREATIVE-01), the default in every build. V2 (Р-D37–Р-D43)
 * stays as the fallback until the final technical acceptance:
 *
 *   VITE_CREATION_CINEMA=v2   build-time rollback to V2, any build;
 *   ?cinema=v2 | ?cinema=v3   dev only, remembered for the tab;
 *   ?replay=1                 dev only: play the choreography again for an
 *                             order already seen or ready (playback, M09).
 *
 * The same ChartWheel draws the final frame of both versions from the same
 * Chart, so V2 and V3 end on one picture and hand over to SCR-07 alike.
 *
 * Five acts, ms from the gate (the camera has landed and the chart is known):
 *   I    Immersion  — before the gate: the title names the sky («Казань, /
 *                     12 марта 1990.»), the way home steps back.
 *   II   Birth      — 0…1.7 s: the orbit plane lies far and steeply tilted,
 *                     the rings engrave, the ten bodies ignite from the Sun.
 *   III  Magic      — 1.4…4.6 s: the bodies orbit to their real longitudes
 *                     while the plane rises towards the viewer (orthographic;
 *                     the far half passes behind the planet).
 *   ·    Breath     — 4.6…5.0 s.
 *   IV   Reveal     — 5.0…7.1 s: a pass of light engraves the zodiac, the
 *                     houses and the axes; the planet lights up; aspects
 *                     ignite from the Sun outwards; glyphs and degrees settle.
 *   V    Revelation — 7.0 s on: «Твоё небо / в 14:30.», then the table after a
 *                     short silence; ambient from 8.4 s.
 */

export type CinemaVersion = 'v2' | 'v3'

const KEY = 'lk.dev.cinema'

/** The build default: V3 unless the build is rolled back with VITE_CREATION_CINEMA=v2. */
export function defaultCinema(flag: string | undefined = import.meta.env.VITE_CREATION_CINEMA): CinemaVersion {
  return flag === 'v2' ? 'v2' : 'v3'
}

export function cinemaVersion(search: string = window.location.search, fallback: CinemaVersion = defaultCinema()): CinemaVersion {
  if (!import.meta.env.DEV) return fallback
  const wanted = new URLSearchParams(search).get('cinema')
  try {
    if (wanted === 'v2' || wanted === 'v3') sessionStorage.setItem(KEY, wanted)
    const kept = sessionStorage.getItem(KEY)
    return kept === 'v2' || kept === 'v3' ? kept : fallback
  } catch {
    return wanted === 'v2' || wanted === 'v3' ? wanted : fallback
  }
}

/** Dev playback of an order already seen or ready; never in production builds. */
export function replayRequested(search: string = window.location.search): boolean {
  return import.meta.env.DEV && new URLSearchParams(search).get('replay') === '1'
}

export const v3 = {
  /** Plane: far, nearly edge-on, rolled; rises to the flat chart. */
  /*
   * Below ~60° the far half of the body ring still clears the top of the
   * planet (0.615·cos θ > 0.3), so the bodies pass behind it only near the
   * middle instead of vanishing for half the orbit.
   */
  tiltFrom: 56,
  rollFrom: -14,
  scaleFrom: 0.74,
  /** In-plane offset of the bodies; they orbit back to their real longitudes. */
  spinFrom: -48,
  rings: { at: 0, stagger: 160, duration: 1300 },
  ignite: { at: 280, stagger: 150, duration: 1100 },
  /* Review 1: the orbit and the rise end together, so the plane never stands still before the breath. */
  orbit: { at: 0, duration: 4600 },
  rise: { at: 1400, duration: 3200 },
  breath: { at: 4600, duration: 400 },
  /* The reveal takes its time: ring and signs → axes → planet → aspects → glyphs, one beat each. */
  sweep: { at: 5000, duration: 1500 },
  planet: { at: 5500, duration: 1300 },
  aspects: { at: 6000, stagger: 70, duration: 700 },
  labels: { at: 6500, stagger: 45, duration: 600 },
  reveal: 7000,
  /* The table follows the title after a short silence (CreationView, `.creation--v3`). */
  end: 8400,
} as const

/** V3 phases on the same RenderPhase scale the view reads (§0.6). */
export function v3Phases(): CreationPlan['phases'] {
  return [
    { phase: 'celestial_arrival', at: 0, duration: v3.rise.at },
    { phase: 'orbital_alignment', at: v3.rise.at, duration: v3.reveal - v3.rise.at },
    { phase: 'chart_reveal', at: v3.reveal, duration: v3.end - v3.reveal },
  ] satisfies { phase: RenderPhase; at: number; duration: number }[]
}

export function withV3Timing(plan: CreationPlan): CreationPlan {
  return { ...plan, phases: v3Phases(), end: v3.end }
}

const TAU = Math.PI * 2

/**
 * The sweep starts at the left of the wheel (the ASC in `known`, 0° Aries
 * otherwise) and runs counter-clockwise on screen, as the zodiac is read.
 * Angles here are the screen angles of ChartGeometry; returns 0…1.
 */
export function sweepFraction(angle: number): number {
  const fromLeft = (Math.PI - angle + TAU * 4) % TAU
  return fromLeft / TAU
}

/** Bodies ignite in the order of the chart: the Sun first, then by distance along the zodiac from it. */
export function igniteOrder(geometry: ChartGeometry): Map<string, number> {
  const sun = geometry.bodies.find((b) => b.id === 'sun')?.angle ?? 0
  const sorted = [...geometry.bodies].sort((a, b) => {
    if (a.id === 'sun') return -1
    if (b.id === 'sun') return 1
    const da = (((sun - a.angle) % TAU) + TAU) % TAU
    const db = (((sun - b.angle) % TAU) + TAU) % TAU
    return da - db
  })
  return new Map(sorted.map((b, i) => [b.id, i]))
}

/**
 * «Казань,» / «12 марта 1990.» — whose sky, named before it is built. The
 * place stays in the nominative: Russian place names do not inflect safely
 * by rule («Ярославль», «Нижний Новгород»), and a wrong case would break the moment.
 */
const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

export function skyTitle(profile: { birth_date: string; place: { name: string } }): { line: string; accent: string } {
  const parsed = new Date(`${profile.birth_date}T00:00:00Z`)
  const when = Number.isNaN(parsed.getTime()) ? profile.birth_date : dateFormat.format(parsed).replace(/\s*г\.$/, '')
  return { line: `${profile.place.name},`, accent: `${when}.` }
}

/**
 * The turn of the title at the reveal: from «where and when» to «yours». The
 * name is kept for SCR-07 («Анна, твой личный космос.»), so the two screens
 * never address the person twice in a row.
 */
export function revealTitle(time: { kind: string; value?: string }): { line: string; accent: string } {
  return { line: 'Твоё небо', accent: time.kind === 'known' && time.value ? `в ${time.value}.` : 'в этот день.' }
}
