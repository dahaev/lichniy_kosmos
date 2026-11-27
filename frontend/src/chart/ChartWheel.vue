<script setup lang="ts">
import { computed } from 'vue'

import type { CreationPlan, Timed } from '@/features/creation/creationTimeline'
import { unwrappedFrom } from '@/features/creation/creationTimeline'

import { polar, RINGS, sweep, type Angle, type ChartGeometry } from './chartGeometry'
import { formatDegree, signNames, wheelLabel } from './chartTexts'
import { bodyGlyphs, signGlyphs } from './glyphs'

// The SVG wheel of the shared geometry (SCR-06 §0.7, Р-D10): the information
// layer of the creation scene in every quality tier and, later, the chart of
// SCR-07. With a plan it plays the choreography as CSS animations whose
// delays come from the plan, offset by `elapsed`; without one it is the final
// frame. Only transform and opacity animate (§0.1 п. 9), so no frame loop of
// its own (§0.1 п. 10). Text (degrees, axis names, house numbers) is HTML
// laid over the SVG, never drawn as paths.
//
// Depth without 3D (V2): the orbit plane is a 2D affine group — rotate(--tilt)
// scale(1, --f) — animated from a tilted ellipse to the flat chart. Each body
// exists twice, behind and in front of the planet disc; `sin(--a)` decides
// which copy is visible, so the far half of every orbit passes behind the
// planet. The base CSS state is the final frame: no animation, no depth.

export interface WheelPlanet {
  /** The plate image and its pixel size; `circle` is the planet in plate pixels. */
  src: string
  width: number
  height: number
  circle: { x: number; y: number; r: number }
}

const props = withDefaults(
  defineProps<{
    geometry: ChartGeometry
    /** CSS diameter of the wheel; sizes glyphs and strokes in pixels. */
    size: number
    plan?: CreationPlan | null
    /** Milliseconds of the plan already played when the wheel mounts. */
    elapsed?: number
    /** Freezes the animations where they are (visual snapshots). */
    paused?: boolean
    /** The three instrument rings. */
    rings?: boolean
    showDegrees?: boolean
    /** Ambient breathing of the zodiac once the choreography ends. */
    breathe?: boolean
    /** The planet the orbits pass behind; without it the centre stays open. */
    planet?: WheelPlanet | null
  }>(),
  { plan: null, elapsed: 0, paused: false, rings: true, showDegrees: true, breathe: false, planet: null },
)

const DEG = 180 / Math.PI
const unit = computed(() => props.size / 2)
const small = computed(() => unit.value < 220)
/** CSS pixels → wheel units. */
const px = (value: number) => value / unit.value
const f5 = (n: number) => n.toFixed(5)
const animated = computed(() => props.plan !== null && props.plan.mode !== 'reduced')
const lite = computed(() => props.plan?.mode === 'lite')
const full = computed(() => props.plan?.mode === 'full')

function cue(t: Timed | null | undefined): Record<string, string> {
  return t ? { '--at': `${String(Math.round(t.at))}ms`, '--dur': `${String(Math.round(t.duration))}ms` } : {}
}

function point(radius: number, angle: Angle) {
  return polar(radius, angle)
}

function arc(radius: number, from: Angle, to: Angle): string {
  const span = sweep(from, to)
  const a = point(radius, from)
  const b = point(radius, to)
  const large = span > Math.PI ? '1' : '0'
  // Counter-clockwise on screen is SVG sweep 0.
  return `M${f5(a.x)} ${f5(a.y)}A${String(radius)} ${String(radius)} 0 ${large} 0 ${f5(b.x)} ${f5(b.y)}`
}

/** A full circle as a path starting at 9 o'clock, so it can be engraved counter-clockwise like the longitudes. */
function circlePath(r: number): string {
  return `M${String(-r)} 0A${String(r)} ${String(r)} 0 1 0 ${String(r)} 0A${String(r)} ${String(r)} 0 1 0 ${String(-r)} 0`
}

/** The lower half of a circle in plane coordinates, the half nearer the viewer once the plane tilts; drawn like `circlePath`. */
function nearHalf(r: number): string {
  return `M${String(-r)} 0A${String(r)} ${String(r)} 0 0 0 ${String(r)} 0`
}

function sector(inner: number, outer: number, from: Angle, to: Angle): string {
  const a = point(outer, from)
  const b = point(outer, to)
  const c = point(inner, to)
  const d = point(inner, from)
  return `M${f5(a.x)} ${f5(a.y)}A${String(outer)} ${String(outer)} 0 0 0 ${f5(b.x)} ${f5(b.y)}L${f5(c.x)} ${f5(c.y)}A${String(inner)} ${String(inner)} 0 0 1 ${f5(d.x)} ${f5(d.y)}Z`
}

function radial(inner: number, outer: number, angle: Angle): string {
  const a = point(inner, angle)
  const b = point(outer, angle)
  return `M${f5(a.x)} ${f5(a.y)}L${f5(b.x)} ${f5(b.y)}`
}

function glyphTransform(radius: number, angle: Angle, sizePx: number): string {
  const p = point(radius, angle)
  const k = px(sizePx) / 24
  return `translate(${f5(p.x)} ${f5(p.y)}) scale(${k.toFixed(6)}) translate(-12 -12)`
}

/** HTML label anchored at a point, pushed outward along the radius so it never covers the point. */
function labelStyle(radius: number, angle: Angle, outward = false): Record<string, string> {
  const p = point(radius, angle)
  const style: Record<string, string> = { left: `${((p.x + 1) * 50).toFixed(3)}%`, top: `${((p.y + 1) * 50).toFixed(3)}%` }
  if (outward) {
    const tx = -50 + 50 * Math.cos(angle)
    const ty = -50 - 50 * Math.sin(angle)
    style.transform = `translate(${tx.toFixed(1)}%, ${ty.toFixed(1)}%)`
  }
  return style
}

/**
 * How each body looks while it travels: radius and halo in CSS pixels, a core
 * lit from the upper right like the planet, and the scale it settles to as a
 * marker of the flat chart. Champagne-desaturated, never a textbook palette.
 */
interface BodyLook {
  core: number
  halo: number
  light: string
  deep: string
  glow: string
  settle: number
  ring?: boolean
}
const looks: Record<string, BodyLook> = {
  sun: { core: 8.8, halo: 36, light: '#fff6dc', deep: '#e2b464', glow: '#f6d9a0', settle: 0.45 },
  moon: { core: 7, halo: 24, light: '#f5f7fa', deep: '#8e9aa8', glow: '#dfe6ee', settle: 0.48 },
  mercury: { core: 4.1, halo: 14, light: '#e2e6ec', deep: '#7d8794', glow: '#cfd8e3', settle: 0.64 },
  venus: { core: 5.5, halo: 20, light: '#fff7ea', deep: '#d1b98f', glow: '#f3e3c4', settle: 0.54 },
  mars: { core: 5, halo: 16, light: '#f2c0a6', deep: '#9a4f3a', glow: '#e7a88b', settle: 0.58 },
  jupiter: { core: 7.5, halo: 25, light: '#f5e1bf', deep: '#ad8150', glow: '#ecca97', settle: 0.45 },
  saturn: { core: 6, halo: 20, light: '#f3e6c6', deep: '#a8915f', glow: '#e9d6a6', settle: 0.5, ring: true },
  uranus: { core: 5, halo: 16, light: '#e3f4f3', deep: '#6fa3aa', glow: '#bfe1e2', settle: 0.56 },
  neptune: { core: 5, halo: 17, light: '#d3e0f7', deep: '#4f68a2', glow: '#a9bde6', settle: 0.56 },
  pluto: { core: 3.3, halo: 11, light: '#ddd3db', deep: '#7e7383', glow: '#cbbfcb', settle: 0.74 },
}
const fallbackLook: BodyLook = { core: 4.4, halo: 14, light: '#f5ecdc', deep: '#a99c86', glow: '#f3e3c4', settle: 0.6 }

const bodies = computed(() =>
  props.geometry.bodies.map((body, i) => {
    const look = looks[body.id] ?? fallbackLook
    const c = props.plan?.bodies[i]
    const to = -body.angle * DEG
    const from = c ? -unwrappedFrom(c) * DEG : to
    return {
      body,
      look,
      groupStyle: { ...cue(c?.travel), '--from': `${from.toFixed(3)}deg`, '--to': `${to.toFixed(3)}deg`, '--a': `${to.toFixed(3)}deg` },
      trailStyle: cue(c?.travel),
      markerStyle: { '--r': `${String(RINGS.bodies)}px` },
      settleStyle: { ...cue(props.plan?.flatten), '--settle': String(look.settle) },
      appearStyle: cue(c?.appear),
      arriveStyle: c ? cue({ at: c.arrive - 80, duration: 520 }) : {},
      labelStyle: c ? cue({ at: c.label, duration: 260 }) : {},
      glyph: glyphTransform(RINGS.glyphs, body.labelAngle, small.value ? 13 : 16),
      leader: body.displaced
        ? { a: point(RINGS.bodies + px(7), body.angle), b: point(RINGS.glyphs - px(small.value ? 8 : 10), body.labelAngle) }
        : null,
      degree: props.showDegrees && body.degree ? { text: formatDegree(body.degree), style: labelStyle(RINGS.degrees, body.labelAngle) } : null,
    }
  }),
)

/** The trail of a travelling body in its own rotating frame: an arc behind it on the body ring. */
const TRAIL = 34 / DEG
const trailPath = computed(() => arc(RINGS.bodies, -TRAIL, 0))
const trailStart = computed(() => point(RINGS.bodies, -TRAIL))
const trailEnd = computed(() => point(RINGS.bodies, 0))

/*
 * Non-scaling strokes measure dashes in screen pixels and ignore pathLength,
 * so an engraved ring carries its own length in pixels: the full circle, which
 * a squashed ellipse never exceeds.
 */
function engrave(r: number, t: Timed | null | undefined): Record<string, string> {
  return { ...cue(t), '--len': (2 * Math.PI * r * unit.value + 4).toFixed(1) }
}

const orbitRings = computed(() =>
  [RINGS.aspects, RINGS.bodies, RINGS.zodiacOuter].map((r, k) => ({
    r,
    d: circlePath(r),
    near: nearHalf(r),
    engrave: engrave(r, props.plan?.rings[k]),
  })),
)

const aspects = computed(() =>
  props.geometry.aspects.map((aspect, k) => {
    const a = point(RINGS.aspects, aspect.from)
    const b = point(RINGS.aspects, aspect.to)
    const length = Math.hypot(b.x - a.x, b.y - a.y)
    const direction = Math.atan2(b.y - a.y, b.x - a.x) * DEG
    const harmonious = aspect.kind === 'trine' || aspect.kind === 'sextile'
    const ccw = sweep(aspect.from, aspect.to) <= Math.PI
    const t = props.plan?.aspects[k]
    return {
      key: `${aspect.a}-${aspect.b}`,
      kind: aspect.kind,
      tone: aspect.kind === 'conjunction' ? 'conjunction' : harmonious ? 'soft' : 'hard',
      transform: `translate(${f5(a.x)} ${f5(a.y)}) rotate(${direction.toFixed(3)})`,
      length,
      // A conjunction has no chord to speak of: a short arc on the aspect circle joins the two.
      arc: arc(RINGS.aspects - px(5), ccw ? aspect.from : aspect.to, ccw ? aspect.to : aspect.from),
      style: cue(t),
      sparkStyle: { ...cue(t), '--len': length.toFixed(5) },
    }
  }),
)

const signs = computed(() =>
  props.geometry.signs.map((sign, i) => ({
    sign,
    name: signNames[sign.id],
    boundary: radial(RINGS.zodiacInner, RINGS.zodiacOuter, sign.start),
    glyph: glyphTransform((RINGS.zodiacInner + RINGS.zodiacOuter) / 2, sign.mid, small.value ? 11 : 14),
    wash: sign.possible ? sector(RINGS.zodiacInner, RINGS.zodiacOuter, sign.start, sign.end) : null,
    style: cue(props.plan?.zodiac.signs[i]),
  })),
)

/** Engraved scale: 1° hairlines on large wheels, 5° and 10° marks, the 30° boundaries drawn by the signs. */
const ticks = computed(() => {
  const reference = props.geometry.signs[0]?.start ?? Math.PI
  const fine: string[] = []
  const marks: string[] = []
  const step = unit.value >= 260 ? 1 : 5
  for (let d = 0; d < 360; d += step) {
    if (d % 30 === 0) continue
    const angle = reference + (d * Math.PI) / 180
    if (d % 5 !== 0) fine.push(radial(RINGS.zodiacInner, RINGS.zodiacInner + px(2.2), angle))
    else marks.push(radial(RINGS.zodiacInner, RINGS.zodiacInner + px(d % 10 === 0 ? 7 : 4), angle))
  }
  return { fine: fine.join(''), marks: marks.join('') }
})

function axisLine(angle: Angle) {
  return { transform: `rotate(${(-angle * DEG).toFixed(3)})` }
}

const horizon = computed(() => props.geometry.axes?.find((a) => a.id === 'asc') ?? null)
const meridian = computed(() => props.geometry.axes?.find((a) => a.id === 'mc') ?? null)

const axisLabels = computed(() => {
  const out: { id: string; text: string; style: Record<string, string>; cue: Record<string, string> }[] = []
  if (horizon.value) out.push({ id: 'asc', text: 'ASC', style: labelStyle(1 + px(10), horizon.value.angle, true), cue: cue(props.plan?.horizon) })
  if (meridian.value) out.push({ id: 'mc', text: 'MC', style: labelStyle(1 + px(10), meridian.value.angle, true), cue: cue(props.plan?.meridian) })
  if (props.geometry.reference.kind === 'aries0') {
    // Above its tick rather than beside it: the longest label must not widen the wheel.
    const p = point(1 + px(4), Math.PI)
    out.push({
      id: 'aries0',
      text: '0° Овна',
      style: { left: `${((p.x + 1) * 50).toFixed(3)}%`, top: `${((p.y + 1) * 50).toFixed(3)}%`, transform: 'translate(-50%, calc(-100% - 8px))' },
      cue: cue(props.plan?.referenceMark),
    })
  }
  return out
})

/** Cusps that coincide with the axes (1, 4, 7, 10) are drawn by the axes. */
const cusps = computed(() =>
  (props.geometry.houses ?? []).map((house, k) => {
    const onAxis = props.geometry.axes !== null && house.number % 3 === 1
    return {
      number: house.number,
      line: onAxis ? null : radial(RINGS.aspects, RINGS.zodiacInner, house.angle),
      label: labelStyle(RINGS.houseNumbers, house.mid),
      style: cue(props.plan?.houses[k]),
    }
  }),
)

/**
 * Longitude intervals (Р-D8, Р-D15): the real arc, bracketed by end ticks, and
 * a dashed ring around the body. A Moon range of a few degrees is only a few
 * pixels long on a phone; the ring makes the uncertainty readable without
 * stretching the data.
 */
const ranges = computed(() =>
  props.geometry.bodies
    .filter((b) => b.range)
    .map((b) => {
      const from = b.range?.from ?? 0
      const to = b.range?.to ?? 0
      const p = point(RINGS.bodies, b.angle)
      return {
        id: b.id,
        d: arc(RINGS.bodies, from, to),
        ends: radial(RINGS.bodies - px(5), RINGS.bodies + px(5), from) + radial(RINGS.bodies - px(5), RINGS.bodies + px(5), to),
        halo: { x: p.x, y: p.y, r: px(small.value ? 7.5 : 9) },
      }
    }),
)

const planetDisc = computed(() => {
  const planet = props.planet
  if (!planet) return null
  const d = props.size * RINGS.planet
  const k = d / 2 / planet.circle.r
  return {
    disc: {
      width: `${d.toFixed(1)}px`,
      height: `${d.toFixed(1)}px`,
      backgroundImage: `url("${planet.src}")`,
      backgroundSize: `${(planet.width * k).toFixed(1)}px ${(planet.height * k).toFixed(1)}px`,
      backgroundPosition: `${(-(planet.circle.x - planet.circle.r) * k).toFixed(1)}px ${(-(planet.circle.y - planet.circle.r) * k).toFixed(1)}px`,
    },
    atmosphere: { width: `${(d * 1.6).toFixed(1)}px`, height: `${(d * 1.6).toFixed(1)}px` },
  }
})

/** Foreground motes of the immersion, in % of the wheel box and CSS pixels; full mode only. */
const motes = [
  { x: -9, y: 16, s: 26, o: 0.5 },
  { x: 106, y: 28, s: 14, o: 0.6 },
  { x: 10, y: 95, s: 34, o: 0.32 },
  { x: 92, y: 88, s: 11, o: 0.55 },
  { x: 54, y: -7, s: 13, o: 0.5 },
  { x: -4, y: 66, s: 9, o: 0.6 },
  { x: 80, y: 2, s: 20, o: 0.36 },
].map((m) => ({ left: `${String(m.x)}%`, top: `${String(m.y)}%`, width: `${String(m.s)}px`, height: `${String(m.s)}px`, '--o': String(m.o) }))

const rootStyle = computed(() => {
  const plan = props.plan
  return {
    width: `${String(props.size)}px`,
    height: `${String(props.size)}px`,
    '--elapsed': `${String(Math.round(props.elapsed))}ms`,
    ...(plan
      ? {
          '--flat-at': `${String(plan.flatten.at)}ms`,
          '--flat-dur': `${String(plan.flatten.duration)}ms`,
          '--cam-at': `${String(plan.camera.at)}ms`,
          '--cam-dur': `${String(plan.camera.duration)}ms`,
          '--fin-at': `${String(Math.round(plan.finale.at))}ms`,
          '--fin-dur': `${String(Math.round(plan.finale.duration))}ms`,
        }
      : {}),
  }
})

const label = computed(() => wheelLabel(props.geometry))
</script>

<template>
  <div
    class="wheel"
    :class="{ 'is-animated': animated, 'is-lite': lite, 'is-full': full, 'is-paused': paused, 'is-breathing': breathe, 'has-planet': planetDisc }"
    :style="rootStyle"
    role="img"
    :aria-label="label"
    :data-wheel-mode="geometry.mode"
  >
    <!-- Behind the planet: the orbit plane with its far halves, trails, back copies of the bodies, and the aspects. -->
    <svg class="wheel__svg wheel__layer wheel__layer--back" viewBox="-1 -1 2 2" aria-hidden="true" focusable="false">
      <defs>
        <template v-for="item in bodies" :key="`grad-${item.body.id}`">
          <radialGradient :id="`wheel-core-${item.body.id}`" cx="0.5" cy="0.5" r="0.5" fx="0.68" fy="0.34">
            <stop offset="0" :stop-color="item.look.light" />
            <stop offset="0.55" :stop-color="item.look.light" stop-opacity="0.92" />
            <stop offset="1" :stop-color="item.look.deep" />
          </radialGradient>
          <radialGradient :id="`wheel-halo-${item.body.id}`">
            <stop offset="0" :stop-color="item.look.glow" stop-opacity="0.62" />
            <stop offset="0.3" :stop-color="item.look.glow" stop-opacity="0.2" />
            <stop offset="1" :stop-color="item.look.glow" stop-opacity="0" />
          </radialGradient>
        </template>
        <radialGradient id="wheel-spark">
          <stop offset="0" stop-color="#fff6e2" stop-opacity="1" />
          <stop offset="0.4" stop-color="#f3dcae" stop-opacity="0.5" />
          <stop offset="1" stop-color="#f3dcae" stop-opacity="0" />
        </radialGradient>
        <linearGradient id="wheel-trail" gradientUnits="userSpaceOnUse" :x1="trailStart.x" :y1="trailStart.y" :x2="trailEnd.x" :y2="trailEnd.y">
          <stop offset="0" stop-color="#f3e3c4" stop-opacity="0" />
          <stop offset="1" stop-color="#f6e7c8" stop-opacity="0.95" />
        </linearGradient>
      </defs>

      <!-- Aspects: chords between the real angles, drawn from a to b in the server's order, under the planet. -->
      <g class="wheel__aspects">
        <template v-for="aspect in aspects" :key="aspect.key">
          <path v-if="aspect.tone === 'conjunction'" class="wheel__aspect wheel__aspect--conjunction wheel__fade" :style="aspect.style" :d="aspect.arc" :data-aspect="aspect.key" />
          <g v-else :transform="aspect.transform" :data-aspect="aspect.key">
            <line class="wheel__aspect wheel__draw" :class="`wheel__aspect--${aspect.tone}`" :style="aspect.style" x1="0" y1="0" :x2="aspect.length" y2="0" />
            <circle v-if="full" class="wheel__spark" :style="aspect.sparkStyle" :r="px(6)" fill="url(#wheel-spark)" />
          </g>
        </template>
      </g>

      <g class="wheel__plane">
        <g v-if="rings" class="wheel__rings" fill="none">
          <path v-for="ring in orbitRings" :key="ring.r" class="wheel__orbit wheel__engrave" :class="{ 'wheel__orbit--outer': ring.r === 1 }" :style="ring.engrave" :d="ring.d" />
        </g>
        <g v-for="item in bodies" :key="item.body.id" class="wheel__body wheel__body--back" :style="item.groupStyle" :data-body="item.body.id">
          <path v-if="plan?.trails" class="wheel__trail" :style="item.trailStyle" :d="trailPath" />
          <g class="wheel__marker" :style="item.markerStyle">
            <g class="wheel__settle" :style="item.settleStyle">
              <g class="wheel__appear" :style="item.appearStyle">
                <circle class="wheel__halo" :style="item.arriveStyle" :r="px(item.look.halo)" :fill="`url(#wheel-halo-${item.body.id})`" />
                <circle class="wheel__core" :r="px(item.look.core)" :fill="`url(#wheel-core-${item.body.id})`" />
                <ellipse v-if="item.look.ring" class="wheel__saturn" :rx="px(item.look.core * 2)" :ry="px(item.look.core * 0.62)" transform="rotate(-18)" />
              </g>
            </g>
          </g>
        </g>
      </g>
    </svg>

    <div v-if="planetDisc" class="wheel__planet" aria-hidden="true">
      <div class="wheel__atmosphere" :style="planetDisc.atmosphere" />
      <div class="wheel__atmosphere wheel__atmosphere--glint" :style="planetDisc.atmosphere" />
      <div class="wheel__disc" :style="planetDisc.disc" />
    </div>

    <!-- In front of the planet: the near halves of the tilted orbits and the bodies on them, then the flat chart. -->
    <svg class="wheel__svg wheel__layer wheel__layer--front" viewBox="-1 -1 2 2" aria-hidden="true" focusable="false">
      <g class="wheel__plane">
        <g v-if="rings && animated" class="wheel__rings wheel__near" fill="none">
          <path v-for="ring in orbitRings" :key="ring.r" class="wheel__orbit wheel__orbit--near wheel__engrave" :style="ring.engrave" :d="ring.near" />
        </g>
        <g v-for="item in bodies" :key="item.body.id" class="wheel__body wheel__body--front" :style="item.groupStyle">
          <g class="wheel__marker" :style="item.markerStyle">
            <g class="wheel__settle" :style="item.settleStyle">
              <g class="wheel__appear" :style="item.appearStyle">
                <circle class="wheel__halo" :style="item.arriveStyle" :r="px(item.look.halo)" :fill="`url(#wheel-halo-${item.body.id})`" />
                <circle class="wheel__core" :r="px(item.look.core)" :fill="`url(#wheel-core-${item.body.id})`" />
                <ellipse v-if="item.look.ring" class="wheel__saturn" :rx="px(item.look.core * 2)" :ry="px(item.look.core * 0.62)" transform="rotate(-18)" />
              </g>
            </g>
          </g>
        </g>
      </g>

      <!-- Zodiac band: the inner edge, the outer hairline, the engraved scale, the boundaries and the glyphs. -->
      <g class="wheel__zodiac">
        <g class="wheel__ring" fill="none">
          <path class="wheel__hair wheel__engrave" :style="engrave(RINGS.zodiacInner, plan?.zodiac.ring)" :d="circlePath(RINGS.zodiacInner)" />
          <path class="wheel__hair wheel__hair--outer wheel__engrave" :style="engrave(RINGS.zodiacOuter - px(3), plan?.zodiac.ring)" :d="circlePath(RINGS.zodiacOuter - px(3))" />
        </g>
        <g class="wheel__ticks wheel__turn" :style="cue(plan?.zodiac.ticks)">
          <path v-if="ticks.fine" class="wheel__ticks-fine" :d="ticks.fine" />
          <path :d="ticks.marks" />
        </g>
        <g v-for="item in signs" :key="item.sign.id" class="wheel__sign wheel__pop" :class="{ 'is-possible': item.sign.possible }" :style="item.style" :data-sign="item.sign.id">
          <path class="wheel__boundary" :d="item.boundary" />
          <g class="wheel__sign-glyph" :transform="item.glyph">
            <path v-for="(d, k) in signGlyphs[item.sign.id].strokes" :key="k" :d="d" />
          </g>
        </g>
        <g v-if="plan?.possible || !plan" class="wheel__fade" :style="cue(plan?.possible)">
          <template v-for="item in signs" :key="`wash-${item.sign.id}`">
            <path v-if="item.wash" class="wheel__wash" :d="item.wash" :data-possible="item.sign.id" />
          </template>
        </g>
      </g>

      <!-- The horizon of birth: ASC–DSC, then MC–IC; only in known with angles (Р-D34). -->
      <g v-if="horizon" class="wheel__axis-wrap" :transform="axisLine(horizon.angle).transform" data-axis="horizon">
        <g class="wheel__axis wheel__grow" :style="cue(plan?.horizon)">
          <line :x1="RINGS.planet + px(6)" y1="0" :x2="1 + px(6)" y2="0" />
          <line :x1="-RINGS.planet - px(6)" y1="0" :x2="-1 - px(6)" y2="0" />
        </g>
      </g>
      <g v-if="meridian" class="wheel__axis-wrap" :transform="axisLine(meridian.angle).transform" data-axis="meridian">
        <g class="wheel__axis wheel__axis--meridian wheel__grow" :style="cue(plan?.meridian)">
          <line :x1="RINGS.planet + px(6)" y1="0" :x2="1 + px(6)" y2="0" />
          <line :x1="-RINGS.planet - px(6)" y1="0" :x2="-RINGS.aspects" y2="0" />
        </g>
      </g>
      <g v-if="geometry.reference.kind === 'aries0'" class="wheel__fade" :style="cue(plan?.referenceMark)" data-reference="aries0">
        <line class="wheel__reference" :x1="-1" y1="0" :x2="-1 - px(7)" y2="0" />
      </g>

      <!-- House cusps between the aspect circle and the zodiac. -->
      <template v-for="cusp in cusps" :key="`cusp-${cusp.number}`">
        <path v-if="cusp.line" class="wheel__cusp wheel__fade" :style="cusp.style" :d="cusp.line" />
      </template>

      <!-- Longitude intervals, only where the server calculated one (Р-D8, Р-D15). -->
      <g v-if="ranges.length" class="wheel__fade" :style="cue(plan?.ranges)">
        <g v-for="r in ranges" :key="`range-${r.id}`" :data-range="r.id">
          <path class="wheel__range-glow" :d="r.d" />
          <path class="wheel__range" :d="r.d" />
          <path class="wheel__range-ends" :d="r.ends" />
          <circle class="wheel__range-halo" :cx="r.halo.x" :cy="r.halo.y" :r="r.halo.r" />
        </g>
      </g>

      <!-- Glyphs and leaders: shown only once the body stands on its real longitude (§0.1 п. 3). -->
      <g v-for="item in bodies" :key="`label-${item.body.id}`" class="wheel__label wheel__fade" :style="item.labelStyle" :data-body-label="item.body.id">
        <line v-if="item.leader" class="wheel__leader" :x1="item.leader.a.x" :y1="item.leader.a.y" :x2="item.leader.b.x" :y2="item.leader.b.y" />
        <g class="wheel__body-glyph" :transform="item.glyph">
          <path v-for="(d, k) in bodyGlyphs[item.body.id].strokes" :key="k" :d="d" />
          <path v-for="(d, k) in bodyGlyphs[item.body.id].fills ?? []" :key="`f${k}`" class="wheel__glyph-fill" :d="d" />
        </g>
      </g>

      <path v-if="rings && animated" class="wheel__glint" :d="circlePath(RINGS.zodiacOuter)" fill="none" />
    </svg>

    <div class="wheel__text wheel__layer wheel__layer--text" aria-hidden="true">
      <template v-for="item in bodies" :key="`deg-${item.body.id}`">
        <span v-if="item.degree" class="wheel__degree wheel__fade" :style="[item.degree.style, item.labelStyle]">{{ item.degree.text }}</span>
      </template>
      <span v-for="cusp in cusps" :key="`house-${cusp.number}`" class="wheel__house wheel__fade" :style="[cusp.label, cusp.style]">{{ cusp.number }}</span>
      <span v-for="axis in axisLabels" :key="axis.id" class="wheel__axis-label wheel__fade" :class="`wheel__axis-label--${axis.id}`" :style="[axis.style, axis.cue]">{{ axis.text }}</span>
      <span v-for="item in signs" :key="`name-${item.sign.id}`" class="visually-hidden">{{ item.name }}</span>
    </div>

    <div v-if="full" class="wheel__motes wheel__layer wheel__layer--motes" aria-hidden="true">
      <span v-for="(mote, k) in motes" :key="k" class="wheel__mote" :style="mote" />
    </div>
  </div>
</template>

<style scoped>
/*
 * The plane of the orbits and the angle of a body, as typed properties so
 * they interpolate; their initial values are the flat final frame.
 */
@property --f {
  syntax: '<number>';
  inherits: true;
  initial-value: 1;
}

@property --tilt {
  syntax: '<angle>';
  inherits: true;
  initial-value: 0deg;
}

@property --a {
  syntax: '<angle>';
  inherits: true;
  initial-value: 0deg;
}

.wheel {
  position: relative;
  flex: none;
  color: var(--cosmos-text);
}

.wheel__svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.wheel__layer {
  transform-origin: 50% 50%;
}

/* Parallax: the parent sets --px/--py in [-1, 1]; the planet stays put, layers drift by depth. */
.wheel__layer--back {
  translate: calc(var(--px, 0) * -4px) calc(var(--py, 0) * -4px);
}

.wheel__layer--front,
.wheel__layer--text {
  translate: calc(var(--px, 0) * 5px) calc(var(--py, 0) * 5px);
}

.wheel__layer--motes {
  translate: calc(var(--px, 0) * 16px) calc(var(--py, 0) * 16px);
}

/* Hairlines in CSS pixels whatever the wheel size or the plane's squash. */
.wheel__svg :is(circle, line, path, ellipse) {
  vector-effect: non-scaling-stroke;
}

.wheel__plane {
  transform: rotate(var(--tilt)) scale(1, var(--f));
}

/* --- Orbits and engraving ------------------------------------------------ */

.wheel__orbit {
  stroke: rgba(226, 208, 172, .3);
  stroke-width: 1;
}

.wheel__orbit--outer {
  stroke: rgba(232, 214, 178, .46);
  stroke-width: 1.15;
}

.wheel__orbit--near {
  stroke: rgba(240, 224, 190, .5);
  stroke-width: 1.2;
}

/* The near halves only exist while the plane is tilted: they brighten the side facing the viewer. */
.wheel__near {
  opacity: clamp(0, calc((1 - var(--f)) * 7), 1);
}

.wheel__hair {
  stroke: rgba(226, 208, 172, .32);
  stroke-width: 1;
}

.wheel__hair--outer {
  stroke: rgba(226, 208, 172, .2);
}

.wheel__ticks {
  fill: none;
  stroke: rgba(232, 220, 196, .34);
  stroke-width: 1;
}

.wheel__ticks-fine {
  stroke: rgba(232, 220, 196, .16);
}

.wheel__boundary {
  stroke: rgba(214, 190, 146, .42);
  stroke-width: 1;
}

.wheel__sign-glyph path {
  fill: none;
  stroke: var(--cosmos-gold-pale);
  stroke-opacity: .8;
  stroke-width: 1.1;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.wheel__sign.is-possible .wheel__sign-glyph path {
  stroke: var(--cosmos-gold-light);
  stroke-opacity: 1;
}

.wheel__wash {
  fill: var(--cosmos-gold);
  fill-opacity: .13;
}

.wheel__axis line {
  stroke: rgba(232, 204, 150, .7);
  stroke-width: 1;
}

.wheel__axis--meridian line {
  stroke: rgba(232, 204, 150, .4);
}

.wheel__reference {
  stroke: var(--cosmos-gold-light);
  stroke-width: 1.25;
}

.wheel__cusp {
  stroke: rgba(237, 232, 220, .17);
  stroke-width: 1;
}

.wheel__glint {
  stroke: #f6e3bb;
  stroke-width: 1.6;
  opacity: 0;
}

/* --- Aspects --------------------------------------------------------------- */

.wheel__aspect {
  fill: none;
  stroke-width: 1.1;
}

/* Harmonious in warm gold, tense in cool silver: two families readable at a glance. */
.wheel__aspect--soft {
  stroke: rgba(228, 199, 146, .72);
}

.wheel__aspect--hard {
  stroke: rgba(184, 198, 220, .6);
}

.wheel__aspect--conjunction {
  stroke: rgba(236, 208, 150, .9);
  stroke-width: 1.8;
  stroke-linecap: round;
}

.wheel__spark {
  opacity: 0;
}

/* --- Ranges -------------------------------------------------------------- */

.wheel__range,
.wheel__range-glow,
.wheel__range-ends,
.wheel__range-halo {
  fill: none;
  stroke: var(--cosmos-gold-light);
  stroke-linecap: round;
}

.wheel__range {
  stroke-opacity: .95;
  stroke-width: 2.6;
}

.wheel__range-glow {
  stroke-opacity: .2;
  stroke-width: 9;
}

.wheel__range-ends {
  stroke-opacity: .85;
  stroke-width: 1.2;
}

.wheel__range-halo {
  stroke-opacity: .75;
  stroke-width: 1;
  stroke-dasharray: 2 2.6;
}

/* --- Bodies ---------------------------------------------------------------- */

/*
 * The marker cancels the plane's squash and tilt so a body stays round, and
 * grows on the near side while the plane is tilted.
 */
.wheel__body {
  transform: rotate(var(--a));
  --front: clamp(0, calc(0.5 + 8 * sin(var(--a))), 1);
}

.wheel__marker {
  transform:
    translate(var(--r), 0) rotate(calc(-1 * var(--a))) scale(1, calc(1 / var(--f))) rotate(calc(-1 * var(--tilt)))
    scale(calc(1 + 0.4 * (1 - var(--f)) * sin(var(--a))));
}

.wheel__body--back .wheel__marker {
  opacity: calc(1 - var(--front));
}

.wheel__body--front .wheel__marker {
  opacity: var(--front);
}

/* Final frame: the bodies are quiet markers; while travelling they are full size. */
.wheel__settle {
  transform: scale(var(--settle));
}

.wheel__halo {
  opacity: .5;
}

.wheel__saturn {
  fill: none;
  stroke: rgba(236, 220, 180, .75);
  stroke-width: 1;
}

.wheel__leader {
  stroke: rgba(237, 232, 220, .3);
  stroke-width: 1;
}

.wheel__body-glyph path {
  fill: none;
  stroke: var(--cosmos-text);
  stroke-opacity: .94;
  stroke-width: 1.15;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.wheel__body-glyph .wheel__glyph-fill {
  fill: var(--cosmos-text);
  stroke: none;
}

.wheel__trail {
  fill: none;
  stroke: url(#wheel-trail);
  stroke-width: 2.6;
  stroke-linecap: round;
  opacity: 0;
}

/* --- Planet ------------------------------------------------------------------ */

.wheel__planet {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  pointer-events: none;
}

.wheel__planet > * {
  grid-area: 1 / 1;
  border-radius: 50%;
}

/* The same painted planet as the poster beneath, with the night side deepened for volume. */
.wheel__disc {
  background-repeat: no-repeat;
  box-shadow:
    inset -0.9px 0 0 rgba(255, 228, 184, .35),
    inset 0 0 18px rgba(3, 7, 14, .35);
  position: relative;
}

.wheel__disc::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 50%;
  background: radial-gradient(circle at 70% 36%, transparent 42%, rgba(4, 8, 16, .28) 70%, rgba(3, 6, 12, .55) 100%);
}

/* Atmosphere: a thin champagne limb, stronger on the lit right side. */
.wheel__atmosphere {
  background: radial-gradient(closest-side, transparent 60.5%, rgba(244, 212, 160, .3) 63.5%, rgba(244, 212, 160, .09) 72%, transparent 100%);
  mask-image: linear-gradient(100deg, rgba(0, 0, 0, .35) 20%, #000 75%);
}

.wheel__atmosphere--glint {
  background: radial-gradient(closest-side, transparent 60%, rgba(255, 230, 190, .55) 63%, rgba(255, 230, 190, .16) 74%, transparent 100%);
  opacity: 0;
}

/* --- Text ---------------------------------------------------------------- */

.wheel__text,
.wheel__motes {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.wheel__degree,
.wheel__house,
.wheel__axis-label {
  position: absolute;
  white-space: nowrap;
  transform: translate(-50%, -50%);
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.wheel__degree {
  color: var(--cosmos-muted);
  font-size: 10px;
  letter-spacing: 0.01em;
}

.wheel__house {
  color: var(--cosmos-faint);
  font-size: 10px;
}

.wheel__axis-label {
  color: var(--cosmos-gold-light);
  font-size: 10.5px;
  letter-spacing: 0.08em;
}

.wheel__axis-label--mc {
  color: rgba(227, 201, 148, .7);
}

.wheel__axis-label--aries0 {
  color: var(--cosmos-gold-pale);
  letter-spacing: 0.02em;
}

/* Foreground motes: out-of-focus dust between the viewer and the instrument. */
.wheel__mote {
  position: absolute;
  border-radius: 50%;
  background: radial-gradient(circle, rgba(250, 236, 206, .9), rgba(250, 236, 206, .25) 40%, transparent 70%);
  filter: blur(2px);
  opacity: 0;
}

/*
 * Choreography (§0.18, V2). Every animated element carries --at and --dur
 * from the plan; the root carries --elapsed, so a wheel mounted mid-way
 * starts where the plan is (negative delays). Fill modes hold the first
 * frame before an element's cue and the last after it.
 */
.wheel.is-animated {
  animation: wheel-flatten var(--flat-dur) cubic-bezier(.6, 0, .25, 1) calc(var(--flat-at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__layer {
  animation: wheel-camera var(--cam-dur) cubic-bezier(.3, 0, .2, 1) calc(var(--cam-at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__fade {
  animation: wheel-fade var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__pop {
  animation: wheel-pop var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__turn {
  animation: wheel-turn var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__engrave {
  stroke-dasharray: calc(var(--len) * 1px) calc(var(--len) * 1px);
  animation: wheel-engrave var(--dur) cubic-bezier(.45, 0, .2, 1) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__appear {
  animation: wheel-appear var(--dur) cubic-bezier(.2, .8, .2, 1) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__body {
  animation: wheel-travel var(--dur) cubic-bezier(.45, .05, .2, 1) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__settle {
  animation: wheel-settle var(--dur) cubic-bezier(.6, 0, .25, 1) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__trail {
  animation: wheel-trail var(--dur) linear calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__halo {
  animation: wheel-arrive var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__draw {
  animation: wheel-draw var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__spark {
  animation: wheel-spark var(--dur) var(--cosmos-ease-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__grow {
  animation: wheel-grow var(--dur) var(--cosmos-ease-in-out) calc(var(--at) - var(--elapsed)) both;
}

.wheel.is-animated :is(.wheel__glint, .wheel__atmosphere--glint) {
  animation: wheel-glint var(--fin-dur) ease-in-out calc(var(--fin-at) - var(--elapsed)) both;
}

.wheel.is-animated .wheel__mote {
  animation: wheel-mote calc(var(--cam-dur) + 700ms) ease-in-out calc(var(--cam-at) - var(--elapsed)) both;
}

/* Lite: no trails, motes or sparks; lines appear by opacity, the plane still lies down. */
.wheel.is-animated.is-lite :is(.wheel__draw, .wheel__grow, .wheel__engrave) {
  stroke-dasharray: none;
  animation-name: wheel-fade;
  animation-timing-function: var(--cosmos-ease-out);
}

.wheel.is-paused,
.wheel.is-paused * {
  animation-play-state: paused !important;
}

/*
 * Ambient: the engraving breathes very slowly once everything has arrived;
 * bodies never move. The class is added at the ambient moment, so the delay
 * counts from there, not from the gate.
 */
.wheel.is-breathing :is(.wheel__ring, .wheel__ticks, .wheel__rings) {
  animation: wheel-breathe 8s ease-in-out 1.2s infinite;
}

@keyframes wheel-flatten {
  from {
    --f: 0.28;
    --tilt: -16deg;
  }

  to {
    --f: 1;
    --tilt: 0deg;
  }
}

@keyframes wheel-camera {
  from {
    scale: 1.12;
  }

  to {
    scale: 1;
  }
}

@keyframes wheel-fade {
  from {
    opacity: 0;
  }
}

@keyframes wheel-pop {
  from {
    opacity: 0;
    transform: scale(0.94);
  }
}

@keyframes wheel-turn {
  from {
    opacity: 0;
    transform: rotate(-10deg);
  }
}

@keyframes wheel-engrave {
  from {
    stroke-dashoffset: calc(var(--len) * 1px);
    opacity: 0;
  }

  12% {
    opacity: 1;
  }

  to {
    stroke-dashoffset: 0;
  }
}

@keyframes wheel-appear {
  0% {
    opacity: 0;
    transform: scale(0.2);
  }

  55% {
    opacity: 1;
    transform: scale(1.18);
  }

  100% {
    transform: scale(1);
  }
}

@keyframes wheel-travel {
  from {
    --a: var(--from);
  }

  to {
    --a: var(--to);
  }
}

@keyframes wheel-settle {
  from {
    transform: scale(1);
  }

  to {
    transform: scale(var(--settle));
  }
}

@keyframes wheel-trail {
  0% {
    opacity: 0;
  }

  18% {
    opacity: 0.8;
  }

  100% {
    opacity: 0;
  }
}

@keyframes wheel-arrive {
  0% {
    opacity: 1;
    transform: scale(1);
  }

  40% {
    opacity: 1;
    transform: scale(1.5);
  }

  100% {
    opacity: .5;
    transform: scale(1);
  }
}

@keyframes wheel-draw {
  from {
    transform: scaleX(0);
  }
}

@keyframes wheel-spark {
  0% {
    opacity: 0;
    transform: translateX(0);
  }

  15% {
    opacity: 1;
  }

  85% {
    opacity: 1;
  }

  100% {
    opacity: 0;
    transform: translateX(calc(var(--len) * 1px));
  }
}

@keyframes wheel-grow {
  from {
    opacity: 0;
    transform: scaleX(0.3);
  }
}

@keyframes wheel-glint {
  0%,
  100% {
    opacity: 0;
  }

  40% {
    opacity: .85;
  }
}

@keyframes wheel-mote {
  0% {
    opacity: 0;
    transform: translate(0, 6px);
  }

  25% {
    opacity: var(--o);
  }

  70% {
    opacity: calc(var(--o) * .8);
  }

  100% {
    opacity: 0;
    transform: translate(0, -14px);
  }
}

@keyframes wheel-breathe {
  0%,
  100% {
    opacity: 1;
  }

  50% {
    opacity: 0.72;
  }
}

@media (prefers-reduced-motion: reduce) {
  .wheel,
  .wheel * {
    animation: none !important;
  }
}
</style>
