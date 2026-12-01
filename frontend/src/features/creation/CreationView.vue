<script setup lang="ts">
import { motion } from 'motion-v'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { onBeforeRouteLeave, RouterLink, useRoute, useRouter } from 'vue-router'

import { useRouteFocus } from '@/app/useRouteFocus'
import { RINGS, tryChartGeometry } from '@/chart/chartGeometry'
import ChartWheel from '@/chart/ChartWheel.vue'
import { bodyLine, bodyNames, modeNote, warningText } from '@/chart/chartTexts'
import MotionToggle from '@/features/home/MotionToggle.vue'
import { CREATION_RINGS, creationLayout } from '@/scene/compositions'
import { isDeterministicScene } from '@/scene/deterministic'
import { plates } from '@/scene/plates'
import { useSceneStore } from '@/scene/sceneStore'
import CosmosIcon from '@/ui/CosmosIcon.vue'
import PrimaryCTA from '@/ui/PrimaryCTA.vue'

import { creationTexts, primaryAction, profileLine, statusText } from './creation'
import { mergePhase, phaseAt, planCreation, timing, type CreationMode, type RenderPhase } from './creationTimeline'
import { markSeen, wasSeen } from './orderStatus'
import { handOrderOver, useOrderStatus } from './useOrderStatus'
import { cinemaVersion, replayRequested, revealTitle, skyTitle, withV3Timing } from './v3/cinemaV3'
import CreationCinemaV3 from './v3/CreationCinemaV3.vue'

// SCR-06 «Циферблат рождения» (Р-D33): the three orbits of the access frame
// become the rings of the instrument, the bodies light up behind their real
// longitude and travel onto it, then the chart engraves itself. Two clocks
// run side by side (§0.6): the client choreography (renderPhase) and the
// server status (serverPhase); neither waits for the other except at the
// gate, where the camera has landed and the chart is known.

const route = useRoute()
const router = useRouter()
const scene = useSceneStore()

const id = computed(() => String(route.params.id))
const { order, serverPhase, connection, error } = useOrderStatus(id)

const heading = useTemplateRef<HTMLElement>('heading')
const skipButton = useTemplateRef<HTMLButtonElement>('skipButton')
useRouteFocus(heading)

const REDUCED = '(prefers-reduced-motion: reduce)'
const reducedQuery = window.matchMedia(REDUCED)
const prefersReduced = ref(reducedQuery.matches)
const onReducedChange = () => (prefersReduced.value = reducedQuery.matches)

/** Dev snapshots: `?scene=freeze&creation=<ms>` holds the choreography at a moment (§0.15). */
const frozenAt = (() => {
  if (!isDeterministicScene(window.location.search)) return null
  const value = Number(new URLSearchParams(window.location.search).get('creation'))
  return Number.isFinite(value) && value >= 0 ? value : 0
})()

/** V3 is the approved default (CREATIVE-01); V2 is the fallback (VITE_CREATION_CINEMA=v2, or ?cinema=v2 in dev). Replay is dev only. */
const v3On = cinemaVersion() === 'v3'
const replay = replayRequested()

/** A repeated visit, a paused scene or reduced motion open on the final frame (§0.3, §0.10). */
const skipped = ref(frozenAt === null && ((wasSeen(id.value) && !replay) || scene.motionPaused || prefersReduced.value))
const gateOpen = ref(false)
const renderPhase = ref<RenderPhase>('initial')
const mountedAt = performance.now()

const frame = computed(() => scene.frameFor('creation'))
const portrait = computed(() => scene.orientation === 'portrait')

/** Text and wheel as one composition: side by side on wide screens, stacked otherwise. */
const layout = computed(() => (scene.viewport ? creationLayout(scene.viewport) : null))
const stacked = computed(() => layout.value?.stacked ?? portrait.value)

/** The wheel sits on the poster planet: the planet is its inner circle (CREATION_RINGS ≡ RINGS). */
const wheel = computed(() => {
  const f = frame.value
  if (!f) return null
  const radius = f.planet.r / CREATION_RINGS.planet
  return { x: f.planet.x, y: f.planet.y, radius, size: radius * 2 }
})

/** Degrees get their own track between the glyphs and the zodiac; below this radius it is too narrow. */
const showDegrees = computed(() => !stacked.value && (wheel.value?.radius ?? 0) >= 300)

const portraitPlate = plates['hero-portrait']
const planet = { src: portraitPlate.src, width: portraitPlate.width, height: portraitPlate.height, circle: portraitPlate.planet }

const geometry = computed(() => {
  const chart = order.value?.chart
  const w = wheel.value
  if (!chart || !w) return null
  // Glyphs on the glyph ring must not touch, nor degrees on theirs: label size over the ring's length.
  const glyph = w.radius < 220 ? 17 : 22
  const separation = Math.max(6 * (Math.PI / 180), glyph / (w.radius * RINGS.glyphs), showDegrees.value ? 36 / (w.radius * RINGS.degrees) : 0)
  return tryChartGeometry(chart, { minLabelSeparation: separation })
})

/** An order arrived but its chart cannot be drawn: the text says so, the status goes on. */
const chartBroken = computed(() => order.value !== null && wheel.value !== null && geometry.value === null)

const mode = computed<CreationMode>(() => {
  if (skipped.value || prefersReduced.value) return 'reduced'
  return scene.tier === 'high' || scene.tier === 'medium' ? 'full' : 'lite'
})

const plan = computed(() => {
  if (!geometry.value) return null
  const p = planCreation(geometry.value, mode.value, { trails: scene.tier === 'high' })
  return v3On && p.mode !== 'reduced' ? withV3Timing(p) : p
})
/** V3 stages the wheel itself; reduced motion, a skip and a repeated visit end on the same final frame as V2. */
const cinema = computed(() => v3On && mode.value !== 'reduced')
const phase = computed(() => mergePhase(renderPhase.value, serverPhase.value === 'ready'))
const revealed = computed(() => phase.value === 'chart_reveal' || phase.value === 'ambient' || phase.value === 'complete')
const calm = computed(() => phase.value === 'ambient' || phase.value === 'complete')
const built = computed(() => calm.value && geometry.value !== null && error.value === null)

/** The two-line title: V2 «Строим / твою карту.» → «Твоя карта / построена.»; V3 names the sky, then the person. */
const title = computed(() => {
  if (!v3On) return built.value ? { line: creationTexts.builtTitle, accent: creationTexts.builtTitleAccent } : { line: creationTexts.title, accent: creationTexts.titleAccent }
  const o = order.value
  if (o && (built.value || (revealed.value && geometry.value))) return revealTitle(o.profile.time)
  if (o && !error.value) return skyTitle(o.profile)
  return { line: creationTexts.title, accent: creationTexts.titleAccent }
})
/** V3, acts I–III: the interface steps back while the sky is built. */
const cinematic = computed(() => cinema.value && !revealed.value && error.value === null)

const layoutStyle = computed(() => {
  const w = wheel.value
  const l = layout.value
  if (!w) return {}
  return {
    '--wheel-x': `${w.x.toFixed(1)}px`,
    '--wheel-y': `${w.y.toFixed(1)}px`,
    '--wheel-r': `${w.radius.toFixed(1)}px`,
    ...(l ? { '--column-left': `${l.column.left.toFixed(1)}px`, '--column-width': `${l.column.width.toFixed(1)}px`, '--column-top': `${l.column.top.toFixed(1)}px` } : {}),
  }
})

const canSkip = computed(() => mode.value !== 'reduced' && !calm.value && error.value === null && !chartBroken.value)

const status = computed(() => statusText(serverPhase.value, order.value))
const action = computed(() => primaryAction(serverPhase.value, order.value))
const active = computed(() => serverPhase.value === 'queued' || serverPhase.value === 'writing' || serverPhase.value === 'illustrating')
const profile = computed(() => (order.value ? profileLine(order.value) : null))
const note = computed(() => (geometry.value && order.value ? modeNote(geometry.value.mode, order.value.chart.time_basis) : null))
const warnings = computed(() => (order.value?.chart.warnings ?? []).map((w) => warningText(w)))
const positions = computed(() => geometry.value?.bodies.map((b) => ({ id: b.id, label: bodyNames[b.id], ...bodyLine(b) })) ?? [])

let gateTimer: ReturnType<typeof setTimeout> | undefined
let phaseTimers: ReturnType<typeof setTimeout>[] = []

function clearPhaseTimers() {
  for (const t of phaseTimers) clearTimeout(t)
  phaseTimers = []
}

/** Phases change on timers at the plan's boundaries; the animations themselves are CSS (§0.1 п. 10). */
function schedulePhases() {
  clearPhaseTimers()
  const p = plan.value
  if (!p || !gateOpen.value) return
  const from = frozenAt ?? 0
  renderPhase.value = phaseAt(p, from)
  if (frozenAt !== null || p.mode === 'reduced') return
  for (const at of [...p.phases.map((x) => x.at), p.end]) {
    if (at > from) phaseTimers.push(setTimeout(() => (renderPhase.value = phaseAt(p, at)), at - from))
  }
}

/** A tab opened in the background keeps the gate shut: nobody would see the sky arrive. */
function onVisible() {
  if (document.hidden) return
  document.removeEventListener('visibilitychange', onVisible)
  openGate()
}

function openGate() {
  if (gateOpen.value) return
  if (document.hidden && frozenAt === null) {
    document.addEventListener('visibilitychange', onVisible)
    return
  }
  gateOpen.value = true
  markSeen(id.value)
  schedulePhases()
}

/** Gate = the camera has landed AND the chart is known (§0.6); the server never shortens the camera. */
function armGate() {
  if (gateOpen.value || gateTimer !== undefined || !geometry.value) return
  const initial = mode.value === 'reduced' || frozenAt !== null ? 0 : timing.initial * (portrait.value ? 0.8 : 1)
  gateTimer = setTimeout(() => {
    gateTimer = undefined
    openGate()
  }, Math.max(0, mountedAt + initial - performance.now()))
}

function skip() {
  skipped.value = true
}

watch(geometry, armGate, { immediate: true })
watch(plan, (next, previous) => {
  if (next?.mode !== previous?.mode) schedulePhases()
})
watch(chartBroken, (broken) => {
  if (broken) renderPhase.value = 'ambient'
})

/** The pause control during the choreography means «stop it»: the final frame, at once (WCAG 2.2.2). */
watch(
  () => scene.motionPaused,
  (paused) => {
    if (paused) skip()
  },
)

/** The skip control goes away with the choreography; focus must not be lost with it (§0.10). */
watch(canSkip, async (can) => {
  if (can || document.activeElement !== skipButton.value) return
  await nextTick()
  heading.value?.focus({ preventScroll: true })
})

/** Р-D4: a reading already done on the first answer opens the result instead of replaying the sky. */
const unwatchFirst = watch(order, (current) => {
  if (!current) return
  unwatchFirst()
  if (current.status === 'ready' && frozenAt === null && !replay) void router.replace({ name: 'order', params: { id: id.value } })
})

/*
 * M08: leaving for the result of this order, the chart stays where it is —
 * SCR-07 draws the same wheel in the same place (SCR-07 C-E2) — and only the
 * words around it change. Any other way out fades the whole screen. The
 * classes are set on the element at once: the route exit happens before the
 * next render of this view.
 */
onBeforeRouteLeave((to) => {
  const main = document.getElementById('main')
  const current = order.value
  const toResult = current !== null && to.name === 'order' && String(to.params.id) === id.value
  if (toResult) handOrderOver(current)
  // Mid-choreography the wheel is still tilted or half-drawn: settle it on the final frame (the 200 ms swap) within the exit.
  if (toResult && !calm.value) skip()
  main?.classList.add(toResult ? 'is-handoff' : 'is-leaving')
})

const RETURN_KEY = 'lk.login.return'

function rememberReturn() {
  try {
    sessionStorage.setItem(RETURN_KEY, route.fullPath)
  } catch {
    // Without storage the login opens the cabinet instead (В-11).
  }
}

/*
 * Parallax: the wheel's layers drift a few pixels after a mouse, eased in a
 * short rAF run that stops once settled. Never for touch, reduced motion, a
 * paused scene or a frozen snapshot.
 */
const wheelBox = useTemplateRef<HTMLElement>('wheelBox')
const pointer = { x: 0, y: 0 }
const drift = { x: 0, y: 0 }
let driftFrame = 0

function stepDrift() {
  drift.x += (pointer.x - drift.x) * 0.06
  drift.y += (pointer.y - drift.y) * 0.06
  wheelBox.value?.style.setProperty('--px', drift.x.toFixed(4))
  wheelBox.value?.style.setProperty('--py', drift.y.toFixed(4))
  const settled = Math.abs(pointer.x - drift.x) < 0.002 && Math.abs(pointer.y - drift.y) < 0.002
  driftFrame = settled ? 0 : requestAnimationFrame(stepDrift)
}

function onPointerMove(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || frozenAt !== null || prefersReduced.value || scene.motionPaused) return
  pointer.x = (event.clientX / window.innerWidth) * 2 - 1
  pointer.y = (event.clientY / window.innerHeight) * 2 - 1
  if (!driftFrame) driftFrame = requestAnimationFrame(stepDrift)
}

onMounted(() => {
  reducedQuery.addEventListener('change', onReducedChange)
  window.addEventListener('pointermove', onPointerMove, { passive: true })
})

onBeforeUnmount(() => {
  reducedQuery.removeEventListener('change', onReducedChange)
  window.removeEventListener('pointermove', onPointerMove)
  cancelAnimationFrame(driftFrame)
  document.removeEventListener('visibilitychange', onVisible)
  clearTimeout(gateTimer)
  clearPhaseTimers()
})
</script>

<template>
  <motion.main
    id="main"
    class="creation"
    :class="{ 'creation--stacked': stacked, 'creation--wide': !stacked, 'creation--cinema': cinematic, 'creation--v3': cinema }"
    :initial="{ opacity: 0 }"
    :animate="{ opacity: 1, transition: { duration: 0.6, delay: 0.2 } }"
    :exit="{ opacity: 0.99, transition: { duration: 0.26 } }"
    :style="layoutStyle"
  >
    <div v-if="wheel && geometry && gateOpen" ref="wheelBox" class="creation__wheel">
      <Transition name="creation-swap">
        <CreationCinemaV3
          v-if="cinema"
          :key="`v3-${mode}`"
          class="creation__chart"
          :geometry="geometry"
          :size="wheel.size"
          :planet="planet"
          :show-degrees="showDegrees"
          :elapsed="frozenAt ?? 0"
          :paused="frozenAt !== null"
          :lite="mode === 'lite'"
          :breathe="calm && !scene.motionPaused && !prefersReduced"
        />
        <ChartWheel
          v-else
          :key="mode"
          class="creation__chart"
          :geometry="geometry"
          :size="wheel.size"
          :plan="plan"
          :elapsed="frozenAt ?? 0"
          :paused="frozenAt !== null"
          :show-degrees="showDegrees"
          :planet="planet"
          :breathe="calm && !scene.motionPaused && !prefersReduced"
        />
      </Transition>
    </div>

    <header class="creation__top">
      <RouterLink class="creation__link" to="/">
        <CosmosIcon class="creation__link-icon" name="arrow-left" />
        <span>{{ creationTexts.home }}</span>
      </RouterLink>
    </header>

    <div class="creation__column">
      <template v-if="error === 'not_found'">
        <h1 ref="heading" class="creation__title" tabindex="-1">
          <span class="creation__title-accent">{{ creationTexts.notFoundTitle }}</span>
        </h1>
        <p class="creation__lead">{{ creationTexts.notFound }}</p>
        <div class="creation__actions">
          <PrimaryCTA class="creation__cta" to="/">{{ creationTexts.home }}</PrimaryCTA>
        </div>
      </template>

      <template v-else-if="error === 'unauthenticated'">
        <h1 ref="heading" class="creation__title" tabindex="-1">
          <span class="creation__title-accent">{{ creationTexts.signedOutTitle }}</span>
        </h1>
        <p class="creation__lead">{{ creationTexts.signedOut }}</p>
        <div class="creation__actions">
          <PrimaryCTA class="creation__cta" :to="{ name: 'login' }" @click="rememberReturn">{{ creationTexts.signIn }}</PrimaryCTA>
        </div>
      </template>

      <template v-else>
        <h1 ref="heading" class="creation__title" tabindex="-1">
          <Transition name="creation-title" mode="out-in">
            <span :key="title.line" class="creation__title-swap">
              <span class="creation__title-line">{{ title.line }}</span>
              <span class="creation__title-accent">{{ title.accent }}</span>
            </span>
          </Transition>
        </h1>
        <p class="creation__lead" :class="{ 'is-pending': !profile || cinematic }">{{ profile ?? '\u00a0' }}</p>

        <!--
          A status change must not move the column: the pulse keeps its slot (it rests as a still
          hairline once the server stops working) and the old and new texts cross-fade in one cell.
        -->
        <p class="creation__status" role="status">
          <span class="creation__pulse" :class="{ 'is-idle': !active }" aria-hidden="true" />
          <span class="creation__status-slot">
            <Transition name="creation-status" appear>
              <span :key="status" class="creation__status-text">{{ status }}</span>
            </Transition>
          </span>
          <span v-if="connection === 'retrying'" class="creation__retry">{{ creationTexts.retrying }}</span>
        </p>

        <div v-if="action || canSkip || !stacked" class="creation__actions">
          <PrimaryCTA v-if="action?.kind === 'open' || action?.kind === 'read'" class="creation__cta" :to="{ name: 'order', params: { id } }">
            {{ action.label }}
          </PrimaryCTA>
          <RouterLink v-else-if="action?.kind === 'support'" class="creation__text-link" :to="{ name: 'support' }">{{ action.label }}</RouterLink>
          <button v-if="canSkip" ref="skipButton" class="creation__skip" type="button" @click="skip">{{ creationTexts.skip }}</button>
        </div>

        <p v-if="chartBroken" class="creation__note">{{ creationTexts.noChart }}</p>

        <!-- Notes and positions hold their place from the start, so the centred column never jumps at the reveal. -->
        <div v-if="note || warnings.length" class="creation__notes" :class="{ 'is-concealed': !revealed }">
          <p v-if="note" class="creation__note">{{ note }}</p>
          <p v-for="(text, i) in warnings" :key="i" class="creation__note">{{ text }}</p>
        </div>

        <!-- Wide screens: the positions are part of the composition, always open; phones keep them folded. -->
        <section
          v-if="positions.length && !stacked"
          class="creation__positions creation__positions--open"
          :class="{ 'is-concealed': !revealed }"
          :aria-label="creationTexts.positions"
        >
          <h2 class="creation__positions-title">{{ creationTexts.positions }}</h2>
          <ul class="creation__list creation__list--grid">
            <li v-for="p in positions" :key="p.id" class="creation__cell">
              <span class="creation__body">{{ p.label }}</span>
              <span class="creation__where">{{ p.position }}<template v-if="p.retrograde">, {{ p.retrograde }}</template></span>
            </li>
          </ul>
        </section>
        <details v-else-if="revealed && positions.length" class="creation__positions">
          <summary class="creation__summary">
            <span>{{ creationTexts.positions }}</span>
            <CosmosIcon class="creation__summary-icon" name="arrow-right" />
          </summary>
          <ul class="creation__list">
            <li v-for="p in positions" :key="p.id" class="creation__row">
              <span class="creation__body">{{ p.label }}</span>
              <span class="creation__where">{{ p.position }}<template v-if="p.retrograde">, {{ p.retrograde }}</template></span>
            </li>
          </ul>
        </details>
      </template>
    </div>

    <footer class="creation__foot">
      <MotionToggle class="creation__toggle" />
    </footer>
  </motion.main>
</template>

<style scoped>
.creation {
  --u: var(--scene-u, 1px);
  position: relative;
  z-index: var(--cosmos-z-content);
  display: flex;
  flex-direction: column;
  min-height: 100svh;
  padding: 0 var(--cosmos-page-gutter);
  overflow-x: clip;
}

/* Route exit (see onBeforeRouteLeave): the presence holds the screen 260 ms while its parts fade. */
.creation.is-leaving > *,
.creation.is-handoff > :not(.creation__wheel) {
  opacity: 0;
  transition: opacity 240ms var(--cosmos-ease-out);
}

/* The wheel is pinned to the scene, not to the page: the WebGL rings and the SVG must stay one picture. */
.creation__wheel {
  position: fixed;
  top: calc(var(--wheel-y) - var(--wheel-r));
  left: calc(var(--wheel-x) - var(--wheel-r));
  width: calc(var(--wheel-r) * 2);
  height: calc(var(--wheel-r) * 2);
  pointer-events: none;
}

.creation__chart {
  position: absolute;
  inset: 0;
}

.creation-swap-enter-active,
.creation-swap-leave-active {
  transition: opacity 200ms var(--cosmos-ease-out);
}

.creation-swap-enter-from,
.creation-swap-leave-to {
  opacity: 0;
}

.creation__top {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 64px;
}

.creation__link {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-height: var(--cosmos-target-min);
  color: #b9bfc5;
  font-size: 13px;
  letter-spacing: 0.02em;
  text-decoration: none;
  transition: color var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.creation__link-icon {
  font-size: 18px;
  transition: transform var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.creation__column {
  position: relative;
  width: 100%;
}

.creation__title {
  margin: 0;
  color: #f6f4ef;
  font-size: clamp(32px, 8.6vw, 36px);
  font-weight: 300;
  letter-spacing: -0.025em;
  line-height: 1.02;
}

.creation__title:focus {
  outline: none;
}

.creation__title-swap,
.creation__title-line,
.creation__title-accent {
  display: block;
}

.creation-title-enter-active {
  transition: opacity 520ms var(--cosmos-ease-out), transform 520ms var(--cosmos-ease-out), filter 520ms var(--cosmos-ease-out);
}

.creation-title-leave-active {
  transition: opacity 220ms var(--cosmos-ease-out), filter 220ms var(--cosmos-ease-out);
}

.creation-title-enter-from {
  opacity: 0;
  transform: translateY(6px);
  filter: blur(4px);
}

.creation-title-leave-to {
  opacity: 0;
  filter: blur(3px);
}

.creation__title-accent {
  color: var(--cosmos-gold-pale);
  font-family: var(--cosmos-font-serif);
  font-size: 1.078em;
  font-style: italic;
  font-weight: 400;
  letter-spacing: -0.01em;
  line-height: 1.2;
  text-wrap: balance;
}

.creation__lead {
  max-width: 44ch;
  min-height: 1.5em;
  margin: 12px 0 0;
  color: var(--cosmos-muted);
  font-size: 16px;
  line-height: 1.5;
  text-wrap: pretty;
  transition: opacity var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.creation__lead.is-pending {
  opacity: 0;
}

/* The status keeps a fixed slot so the actions under it never jump (§0.11). */
.creation__status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  min-height: 3em;
  margin: 28px 0 0;
  color: var(--cosmos-text);
  font-size: 15px;
  line-height: 1.45;
}

.creation__status-slot {
  display: grid;
  flex: 1 1 0;
  min-width: 0;
  max-width: 40ch;
}

.creation__status-text {
  grid-area: 1 / 1;
  text-wrap: pretty;
}

.creation-status-enter-active {
  /* No delay: the new status lands in the same moment as the action it brings (review P2-4). */
  transition: opacity 360ms var(--cosmos-ease-out), transform 360ms var(--cosmos-ease-out);
}

.creation-status-leave-active {
  transition: opacity 200ms var(--cosmos-ease-out);
}

.creation-status-enter-from {
  opacity: 0;
  transform: translateY(3px);
}

.creation-status-leave-to {
  opacity: 0;
}

.creation__retry {
  flex-basis: 100%;
  color: var(--cosmos-faint);
  font-size: 13px;
}

/* Activity, not progress: the same thin running line as SCR-05. */
.creation__pulse {
  position: relative;
  flex: none;
  width: 28px;
  height: 1px;
  overflow: hidden;
  background: rgba(225, 218, 207, .2);
}

.creation__pulse::after {
  position: absolute;
  inset: 0;
  background: var(--cosmos-gold-pale);
  animation: creation-pulse 1.4s var(--cosmos-ease-in-out) infinite;
  transition: opacity 400ms var(--cosmos-ease-out);
  content: "";
}

.creation__pulse.is-idle::after {
  opacity: 0;
  animation-play-state: paused;
}

.creation__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 28px;
  /* As tall as the CTA from the start: «Читать разбор» replacing the skip link must not grow the centred column. */
  min-height: max(var(--cosmos-target-min), var(--cta-height, 58px));
  margin-top: 18px;
}

.creation__cta {
  --cta-width: min(100%, 260px);
  animation: creation-note-in var(--cosmos-dur-micro) var(--cosmos-ease-out) both;
}

.creation__skip,
.creation__text-link,
.creation__summary {
  min-height: var(--cosmos-target-min);
  margin: 0;
  padding: 0;
  border: 0;
  background: none;
  color: var(--cosmos-gold-light);
  font: inherit;
  font-size: 14px;
  letter-spacing: 0.01em;
  cursor: pointer;
  text-decoration: underline;
  text-decoration-color: rgba(227, 201, 148, .35);
  text-decoration-thickness: 1px;
  text-underline-offset: 0.3em;
  transition: text-decoration-color var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.creation__text-link {
  display: inline-flex;
  align-items: center;
}

.creation__notes {
  display: grid;
  gap: 8px;
  margin-top: 24px;
  animation: creation-note-in 400ms var(--cosmos-ease-out) both;
}

.creation__notes.is-concealed,
.creation__positions.is-concealed {
  visibility: hidden;
  animation: none;
}

.creation__note {
  max-width: 46ch;
  margin: 0;
  color: var(--cosmos-muted);
  font-size: 14px;
  line-height: 1.5;
  text-wrap: pretty;
}

.creation__positions {
  margin-top: 20px;
  animation: creation-note-in 400ms var(--cosmos-ease-out) both;
}

.creation__summary {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  list-style: none;
  text-decoration: none;
}

.creation__summary::-webkit-details-marker {
  display: none;
}

.creation__summary-icon {
  font-size: 16px;
  transition: transform var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.creation__positions[open] .creation__summary-icon {
  transform: rotate(90deg);
}

.creation__list {
  display: grid;
  gap: 0;
  margin: 4px 0 0;
  padding: 0;
  list-style: none;
}

.creation__row {
  display: grid;
  grid-template-columns: 7.5em minmax(0, 1fr);
  gap: 12px;
  padding: 7px 0;
  border-bottom: 1px solid rgba(225, 218, 207, .12);
  font-size: 14px;
  line-height: 1.4;
}

.creation__body {
  color: var(--cosmos-faint);
}

.creation__positions-title {
  margin: 0;
  color: var(--cosmos-gold-light);
  font-size: 12px;
  font-weight: 400;
  letter-spacing: 0.14em;
  text-transform: uppercase;
}

/* An engraved table of the same positions the wheel shows: two columns of five. */
.creation__list--grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 28px;
  margin-top: 10px;
  border-top: 1px solid rgba(225, 218, 207, .12);
}

.creation__cell {
  display: grid;
  gap: 2px;
  padding: 8px 0 7px;
  border-bottom: 1px solid rgba(225, 218, 207, .1);
  font-size: 14px;
  line-height: 1.35;
}

.creation__cell .creation__body {
  font-size: 12px;
  letter-spacing: 0.02em;
}

.creation__cell .creation__where {
  font-variant-numeric: tabular-nums;
}

.creation__where {
  color: var(--cosmos-text);
}

.creation__foot {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  margin-top: auto;
  padding: 32px 0 max(20px, env(safe-area-inset-bottom));
}

@media (hover: hover) and (pointer: fine) {
  .creation__link:hover {
    color: var(--cosmos-text);
  }

  .creation__link:hover .creation__link-icon {
    transform: translateX(-3px);
  }

  .creation__skip:hover,
  .creation__text-link:hover {
    text-decoration-color: currentColor;
  }
}

/*
 * Stacked (phones, tablets, short landscapes): the wheel holds the top; the
 * column starts right under its labels and covers it when scrolled. On a
 * tablet the column takes the wheel's width, so text and chart share an axis.
 */
.creation--stacked .creation__column {
  max-width: none;
  margin: 0 calc(var(--cosmos-page-gutter) * -1);
  padding: calc(var(--column-top, 0px) - 64px + 26px) var(--cosmos-page-gutter) 0;
}

@media (min-width: 600px) {
  .creation--stacked .creation__column {
    width: var(--column-width);
    margin: 0;
    margin-left: calc(var(--column-left) - var(--cosmos-page-gutter));
    padding-inline: 0;
  }
}

.creation--stacked .creation__column::before {
  position: absolute;
  inset: calc(var(--column-top, 0px) - 64px - 12px) calc(var(--cosmos-page-gutter) * -1) 0;
  z-index: -1;
  background: linear-gradient(to bottom, rgba(7, 17, 29, 0), var(--cosmos-bg) 40px);
  content: "";
}

.creation--stacked .creation__status {
  margin-top: 20px;
}

.creation--stacked .creation__foot {
  margin: auto calc(var(--cosmos-page-gutter) * -1) 0;
  padding: 20px var(--cosmos-page-gutter) max(16px, env(safe-area-inset-bottom));
  background: var(--cosmos-bg);
}

/* Wide: one centred group of text and wheel; the column sits in the middle of the height. */
.creation--wide {
  padding: 0 calc(48 * var(--u)) 0 var(--column-left, calc(74.5 * var(--u)));
}

.creation--wide .creation__top {
  min-height: calc(110 * var(--u));
}

.creation--wide .creation__column {
  max-width: var(--column-width, 480px);
  margin-block: auto;
  padding-block: 8px;
}

.creation--wide .creation__foot {
  margin-top: 0;
}

.creation--wide .creation__title {
  font-size: clamp(40px, calc(56 * var(--u)), 66px);
}

.creation--wide .creation__lead {
  margin-top: calc(16 * var(--u));
  font-size: max(16px, calc(17 * var(--u)));
}

.creation--wide .creation__status {
  margin-top: calc(32 * var(--u));
  font-size: max(15px, calc(16 * var(--u)));
}

.creation--wide .creation__actions {
  --cta-height: calc(58 * var(--u));
}

.creation--wide .creation__cta {
  --cta-width: calc(260 * var(--u));
  --cta-height: calc(58 * var(--u));
  --cta-padding-x: calc(24.5 * var(--u));
  --cta-padding-right: calc(21 * var(--u));
  --cta-font: max(14px, calc(15 * var(--u)));
}

.creation--wide .creation__positions {
  margin-top: calc(32 * var(--u));
}

.creation--wide .creation__foot {
  min-height: calc(110 * var(--u));
  padding: 32px 0 24px;
}

.creation--wide .creation__toggle {
  --toggle-ring: calc(37 * var(--u));
  --toggle-gap: calc(14 * var(--u));
  --toggle-font: max(11px, calc(11.5 * var(--u)));
}

/* V3: while the sky is built, the way home steps back; status, skip and the pause control (WCAG 2.2.2) stay. */
.creation__top {
  transition: opacity 900ms var(--cosmos-ease-out);
}

.creation--cinema .creation__top {
  opacity: 0.4;
}

/* V3: the table and notes follow the new title after a short silence. */
.creation--v3 .creation__notes,
.creation--v3 .creation__positions {
  animation-delay: 700ms;
}

@keyframes creation-note-in {
  from {
    opacity: 0;
    transform: translateY(-4px);
  }
}

@keyframes creation-pulse {
  from {
    transform: translateX(-100%);
  }

  to {
    transform: translateX(100%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .creation-status-enter-active,
  .creation-status-leave-active {
    transition: opacity 200ms linear;
  }

  .creation-status-enter-from {
    transform: none;
  }

  .creation__cta,
  .creation__notes,
  .creation__positions {
    animation: creation-fade 200ms linear both;
  }

  .creation__pulse {
    display: none;
  }

  .creation__summary-icon {
    transition: none;
  }
}

@keyframes creation-fade {
  from {
    opacity: 0;
  }
}
</style>
