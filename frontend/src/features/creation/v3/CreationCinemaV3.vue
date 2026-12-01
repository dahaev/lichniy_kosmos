<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'

import { RINGS, type ChartGeometry } from '@/chart/chartGeometry'
import ChartWheel from '@/chart/ChartWheel.vue'

import { igniteOrder, v3 } from './cinemaV3'

/** The same shape as ChartWheel's `planet` prop. */
interface WheelPlanet {
  src: string
  width: number
  height: number
  circle: { x: number; y: number; r: number }
}

// SCR-06 V3, the approved default (see cinemaV3.ts). The approved ChartWheel draws its
// final frame from the Chart, unchanged; this wrapper only stages it:
//  - the whole instrument is one plane, far and steeply tilted at first,
//    rising to face the viewer. The projection is orthographic — a rotate and
//    a vertical squash by cos(tilt), exactly what rotateX gives without
//    perspective: with any CSS perspective Chrome stops painting SVG elements
//    that carry CSS transforms (the bodies), so depth comes from the near
//    bodies growing (ChartWheel's marker) and from the planet occluding;
//  - the far half passes behind the planet: a screen-space clip removes what
//    lies over the planet disc on the far side while the plane is tilted;
//  - every element of the final frame gets a start time: the bodies by the
//    order of the chart (the Sun first), everything engraved by the sweep by
//    its angle on screen, so the light and the drawing travel together.
// Only transform, opacity and stroke-dashoffset animate; no frame loop.

const props = defineProps<{
  geometry: ChartGeometry
  size: number
  planet: WheelPlanet | null
  showDegrees: boolean
  /** Milliseconds already played (dev snapshots `?scene=freeze&creation=<ms>`). */
  elapsed: number
  paused: boolean
  lite: boolean
  breathe: boolean
}>()

const root = useTemplateRef<HTMLElement>('root')
const R = computed(() => props.size / 2)
const TAU = Math.PI * 2

/*
 * Occlusion by the planet: while the plane is tilted its far half (above the
 * rolled horizon of the plane) lies behind the planet; once flat, the planet
 * disc of the wheel covers the middle anyway, but it is still dark until the
 * reveal, so the whole disc stays clipped until the planet has lit up.
 */
type Occlusion = 'far' | 'disc' | 'none'
const occlusion = ref<Occlusion>(stageAt(props.elapsed))

function stageAt(t: number): Occlusion {
  // Review: the disc clip is lifted as the planet starts to light, so neither the planet nor the chords pop out of it.
  if (t < v3.rise.at + v3.rise.duration) return 'far'
  if (t < v3.planet.at) return 'disc'
  return 'none'
}

const clipPath = computed(() => {
  if (occlusion.value === 'none') return 'none'
  const c = R.value
  const r = props.size * (RINGS.planet / 2) + 1
  const outer = `M${String(-c * 2)} ${String(-c * 2)}H${String(c * 4)}V${String(c * 4)}H${String(-c * 2)}Z`
  if (occlusion.value === 'disc') {
    return `path(evenodd, '${outer} M${String(c - r)} ${String(c)}a${String(r)} ${String(r)} 0 1 0 ${String(2 * r)} 0a${String(r)} ${String(r)} 0 1 0 ${String(-2 * r)} 0Z')`
  }
  const roll = (v3.rollFrom * Math.PI) / 180
  const ax = c - r * Math.cos(roll)
  const ay = c - r * Math.sin(roll)
  const bx = c + r * Math.cos(roll)
  const by = c + r * Math.sin(roll)
  const f = (n: number) => n.toFixed(1)
  // The half-disc above the rolled diameter: from its left end over the top to its right end.
  return `path(evenodd, '${outer} M${f(ax)} ${f(ay)}A${f(r)} ${f(r)} 0 0 1 ${f(bx)} ${f(by)}Z')`
})

const timers: ReturnType<typeof setTimeout>[] = []

function scheduleOcclusion() {
  for (const t of timers) clearTimeout(t)
  timers.length = 0
  occlusion.value = stageAt(props.elapsed)
  if (props.paused) return
  for (const at of [v3.rise.at + v3.rise.duration, v3.planet.at]) {
    if (at > props.elapsed) timers.push(setTimeout(() => (occlusion.value = stageAt(at)), at - props.elapsed))
  }
}

/** The screen angle of an element around the wheel's centre, from its layout box (transforms ignored). */
function angleOf(el: Element, box: DOMRect): number | null {
  const svg = el instanceof SVGGraphicsElement ? el.ownerSVGElement : null
  if (el instanceof SVGGraphicsElement && svg) {
    const b = el.getBBox()
    const m = el.getCTM()
    const sm = svg.getCTM()
    if (!m || !sm) return null
    const p = new DOMPoint(b.x + b.width / 2, b.y + b.height / 2).matrixTransform(sm.inverse().multiply(m))
    // viewBox -1…1: the centre is the origin.
    if (Math.abs(p.x) + Math.abs(p.y) < 1e-6) return null
    return Math.atan2(p.y, p.x)
  }
  if (el instanceof HTMLElement) {
    const x = el.offsetLeft + el.offsetWidth / 2 - box.width / 2
    const y = el.offsetTop + el.offsetHeight / 2 - box.height / 2
    return Math.atan2(y, x)
  }
  return null
}

/** Counter-clockwise from the left of the wheel (ASC or 0° Aries), as the zodiac is read: 0…1. */
const sweepAt = (angle: number) => (((Math.PI - angle) % TAU) + TAU) % TAU / TAU

function stage(el: Element, at: number) {
  if (el instanceof HTMLElement || el instanceof SVGElement) el.style.setProperty('--v3-d', `${String(Math.round(at))}ms`)
}

/** Gives every element of the final frame its moment. */
function assignCues() {
  const host = root.value?.querySelector('.wheel')
  if (!host) return
  const box = new DOMRect(0, 0, props.size, props.size)
  const order = igniteOrder(props.geometry)

  host.querySelectorAll('.wheel__body').forEach((el) => {
    const id = (el.querySelector('[data-body]') ?? el).getAttribute('data-body') ?? ''
    const index = order.get(id) ?? [...(el.parentElement?.children ?? [])].indexOf(el)
    stage(el, v3.ignite.at + index * v3.ignite.stagger)
  })
  // Front copies carry no data-body: they follow the back copies of the same index.
  const back = [...host.querySelectorAll('.wheel__body--back')]
  host.querySelectorAll('.wheel__body--front').forEach((el, i) => {
    const twin = back[i]
    const d = twin instanceof SVGElement ? twin.style.getPropertyValue('--v3-d') : ''
    if (d && el instanceof SVGElement) el.style.setProperty('--v3-d', d)
  })

  const swept = '[data-sign], .wheel__cusp, .wheel__label, .wheel__degree, .wheel__house, .wheel__axis-label, [data-range]'
  host.querySelectorAll(swept).forEach((el) => {
    const a = angleOf(el, box)
    stage(el, v3.sweep.at + (a === null ? 0 : sweepAt(a)) * v3.sweep.duration * 0.85)
  })

  // Labels settle after the sweep has passed them.
  host.querySelectorAll('.wheel__label, .wheel__degree, .wheel__house, .wheel__axis-label').forEach((el) => {
    const a = angleOf(el, box)
    stage(el, v3.labels.at + (a === null ? 0 : sweepAt(a)) * v3.sweep.duration * 0.6)
  })

  // Aspects ignite from the Sun outwards: by the earlier of their two bodies.
  host.querySelectorAll('[data-aspect]').forEach((el, k) => {
    const [a = '', b = ''] = (el.getAttribute('data-aspect') ?? '').split(/[-:|]/)
    const rank = Math.min(order.get(a) ?? k, order.get(b) ?? k)
    stage(el, v3.aspects.at + rank * v3.aspects.stagger * 2 + (k % 3) * v3.aspects.stagger)
  })
}

const style = computed(() => ({
  width: `${String(props.size)}px`,
  height: `${String(props.size)}px`,
  '--el': `${String(Math.round(props.elapsed))}ms`,
  /* Body size while travelling: lights on a large wheel, closer to markers on a phone where the halos would merge. */
  '--travel': props.size < 480 ? '1.05' : '1.45',
  '--tilt-from': `${String(v3.tiltFrom)}deg`,
  '--roll-from': `${String(v3.rollFrom)}deg`,
  '--scale-from': String(v3.scaleFrom),
  '--spin-from': `${String(v3.spinFrom)}deg`,
  '--rise-at': `${String(v3.rise.at)}ms`,
  '--rise-dur': `${String(v3.rise.duration)}ms`,
  '--orbit-at': `${String(v3.orbit.at)}ms`,
  '--orbit-dur': `${String(v3.orbit.duration)}ms`,
  '--ring-at': `${String(v3.rings.at)}ms`,
  '--ring-dur': `${String(v3.rings.duration)}ms`,
  '--ring-stagger': `${String(v3.rings.stagger)}ms`,
  '--ignite-dur': `${String(v3.ignite.duration)}ms`,
  '--sweep-at': `${String(v3.sweep.at)}ms`,
  '--sweep-dur': `${String(v3.sweep.duration)}ms`,
  '--planet-at': `${String(v3.planet.at)}ms`,
  '--planet-dur': `${String(v3.planet.duration)}ms`,
  '--aspect-dur': `${String(v3.aspects.duration)}ms`,
  '--label-dur': `${String(v3.labels.duration)}ms`,
}))

watch(
  () => [props.geometry, props.size, props.showDegrees],
  async () => {
    await nextTick()
    assignCues()
  },
)

onMounted(async () => {
  await nextTick()
  assignCues()
  scheduleOcclusion()
})

onBeforeUnmount(() => {
  for (const t of timers) clearTimeout(t)
})
</script>

<template>
  <div ref="root" class="cinema" :class="{ 'is-lite': lite, 'is-paused': paused }" :style="style">
    <div class="cinema__occlude" :style="{ clipPath }">
      <div class="cinema__plane">
        <ChartWheel :geometry="geometry" :size="size" :planet="planet" :show-degrees="showDegrees" :breathe="breathe" />
      </div>
    </div>
    <!-- One pass of light along the zodiac band at the reveal: the engraving follows it. -->
    <div v-if="!lite" class="cinema__sweep" aria-hidden="true" />
  </div>
</template>

<style scoped>
@property --v3-tilt {
  syntax: '<angle>';
  inherits: true;
  initial-value: 0deg;
}

@property --v3-roll {
  syntax: '<angle>';
  inherits: true;
  initial-value: 0deg;
}

@property --v3-scale {
  syntax: '<number>';
  inherits: true;
  initial-value: 1;
}

@property --v3-spin {
  syntax: '<angle>';
  inherits: true;
  initial-value: 0deg;
}

@property --v3-push {
  syntax: '<number>';
  inherits: false;
  initial-value: 1;
}

/* 1 while a body travels at full size, 0 once it has settled into a chart marker. */
@property --v3-big {
  syntax: '<number>';
  inherits: true;
  initial-value: 0;
}

.cinema {
  position: relative;
  --cine: cubic-bezier(0.65, 0, 0.25, 1);
  --soft: cubic-bezier(0.22, 1, 0.36, 1);
}

.cinema__occlude {
  position: absolute;
  inset: 0;
}

.cinema__plane {
  position: absolute;
  inset: 0;
  transform-origin: 50% 50%;
  /* --v3-push: a slow 3 % push-in through the reveal, ending exactly on the final frame SCR-07 continues. */
  transform: rotate(var(--v3-roll)) scale(calc(var(--v3-scale) * var(--v3-push)), calc(var(--v3-scale) * var(--v3-push) * cos(var(--v3-tilt))));
  animation:
    v3-push 3400ms var(--soft) calc(var(--sweep-at) - var(--el)) both,
    v3-rise var(--rise-dur) var(--cine) calc(var(--rise-at) - var(--el)) both,
    v3-orbit var(--orbit-dur) cubic-bezier(0.3, 0.1, 0.2, 1) calc(var(--orbit-at) - var(--el)) both,
    v3-settle 1100ms var(--soft) calc(var(--sweep-at) - 250ms - var(--el)) both;
}

/* The approved wheel, staged from outside: its own plane squash is replaced by the stage's; the markers keep cancelling it. */
.cinema :deep(.wheel) {
  --f: max(0.2, cos(var(--v3-tilt)));
}

.cinema :deep(.wheel__plane) {
  transform: none;
}

.cinema :deep(.wheel__body) {
  --a: calc(var(--to) + var(--v3-spin)) !important;
}

.cinema :deep(.wheel__settle) {
  /* While travelling the bodies are lights, larger than the full-size V2 body; they settle into chart markers. */
  transform: scale(calc(var(--settle) + (var(--travel) - var(--settle)) * var(--v3-big)));
}

/* II — rings engrave, bodies ignite. */
.cinema :deep(.wheel__orbit) {
  stroke-dasharray: var(--len) var(--len);
  animation: v3-engrave var(--ring-dur) var(--soft) calc(var(--ring-at) - var(--el)) both;
}

.cinema :deep(.wheel__orbit:nth-child(2)) {
  animation-delay: calc(var(--ring-at) + var(--ring-stagger) - var(--el));
}

.cinema :deep(.wheel__orbit:nth-child(3)) {
  animation-delay: calc(var(--ring-at) + 2 * var(--ring-stagger) - var(--el));
}

.cinema :deep(.wheel__appear) {
  animation: v3-ignite var(--ignite-dur) var(--soft) calc(var(--v3-d, 0ms) - var(--el)) both;
}

.cinema :deep(.wheel__halo) {
  animation: v3-flare calc(var(--ignite-dur) * 1.6) ease-out calc(var(--v3-d, 0ms) - var(--el)) both;
}

/* IV — the sweep engraves the zodiac, houses and axes; the planet lights up; aspects ignite. */
.cinema :deep(:is([data-sign], .wheel__cusp, [data-range])) {
  animation: v3-engraved 520ms var(--soft) calc(var(--v3-d, var(--sweep-at)) - var(--el)) both;
}

.cinema :deep(:is(.wheel__ring, .wheel__ticks, [data-reference], .wheel__wash)) {
  animation: v3-fade var(--sweep-dur) var(--soft) calc(var(--sweep-at) - var(--el)) both;
}

.cinema :deep(.wheel__axis) {
  transform-box: view-box;
  animation: v3-axis 1100ms var(--cine) calc(var(--sweep-at) + 300ms - var(--el)) both;
}

.cinema :deep(.wheel__axis-wrap[data-axis='meridian'] .wheel__axis) {
  animation-delay: calc(var(--sweep-at) + 650ms - var(--el));
}

.cinema :deep(:is(.wheel__label, .wheel__degree, .wheel__house, .wheel__axis-label)) {
  animation: v3-fade var(--label-dur) var(--soft) calc(var(--v3-d, var(--sweep-at)) - var(--el)) both;
}

.cinema :deep(.wheel__planet) {
  animation: v3-fade var(--planet-dur) var(--soft) calc(var(--planet-at) - var(--el)) both;
}

.cinema :deep(.wheel__atmosphere--glint) {
  animation: v3-glint 2200ms ease-out calc(var(--planet-at) + 400ms - var(--el)) both;
}

.cinema :deep(.wheel__aspects line.wheel__aspect) {
  transform-box: fill-box;
  transform-origin: 0 50%;
  animation: v3-draw var(--aspect-dur) var(--cine) calc(var(--v3-d, var(--sweep-at)) - var(--el)) both;
}

.cinema :deep(.wheel__aspects [data-aspect]) {
  animation: v3-fade 300ms linear calc(var(--v3-d, var(--sweep-at)) - var(--el)) both;
}

.cinema__sweep {
  position: absolute;
  inset: 0;
  border-radius: 50%;
  /* A thin running light on the outer edge with a faint wash of the band behind it — a pass of light, not a spinner. */
  background: conic-gradient(from 270deg, rgba(255, 240, 212, 0.9) 0deg, rgba(246, 224, 182, 0.4) 10deg, rgba(246, 224, 182, 0.1) 50deg, rgba(246, 224, 182, 0) 110deg, transparent 360deg);
  mask-image: radial-gradient(closest-side, transparent 94%, rgba(0, 0, 0, 0.12) 97%, #000 99.2%, transparent 100.8%);
  mix-blend-mode: screen;
  pointer-events: none;
  opacity: 0;
  animation: v3-sweep var(--sweep-dur) cubic-bezier(0.45, 0, 0.2, 1) calc(var(--sweep-at) - var(--el)) both;
}

.cinema.is-paused,
.cinema.is-paused :deep(*),
.cinema.is-paused .cinema__plane {
  animation-play-state: paused !important;
}

/* Lite (low/static tier): the same story, without the flare and the light pass. */
.cinema.is-lite :deep(.wheel__halo) {
  animation: v3-fade var(--ignite-dur) linear calc(var(--v3-d, 0ms) - var(--el)) both;
}

@keyframes v3-rise {
  from {
    --v3-tilt: var(--tilt-from);
    --v3-roll: var(--roll-from);
    --v3-scale: var(--scale-from);
  }
}

@keyframes v3-push {
  from {
    --v3-push: 0.97;
  }
}

@keyframes v3-orbit {
  from {
    --v3-spin: var(--spin-from);
  }
}

@keyframes v3-settle {
  from {
    --v3-big: 1;
  }
}

@keyframes v3-engrave {
  from {
    stroke-dashoffset: var(--len);
    opacity: 0.2;
  }
}

@keyframes v3-ignite {
  0% {
    opacity: 0;
    transform: scale(0.2);
  }

  35% {
    opacity: 1;
    transform: scale(1.7);
  }
}

@keyframes v3-flare {
  0% {
    opacity: 0;
  }

  25% {
    opacity: 1;
  }
}

@keyframes v3-engraved {
  from {
    opacity: 0;
  }
}

@keyframes v3-fade {
  from {
    opacity: 0;
  }
}

@keyframes v3-axis {
  from {
    opacity: 0;
    transform: scaleX(0.3);
  }
}

@keyframes v3-draw {
  from {
    transform: scaleX(0);
  }
}

@keyframes v3-glint {
  0% {
    opacity: 0;
  }

  30% {
    opacity: 0.9;
  }

  100% {
    opacity: 0;
  }
}

@keyframes v3-sweep {
  0% {
    opacity: 0;
    transform: rotate(0deg);
  }

  12% {
    opacity: 1;
  }

  80% {
    opacity: 0.9;
  }

  100% {
    opacity: 0;
    transform: rotate(-360deg);
  }
}
</style>
