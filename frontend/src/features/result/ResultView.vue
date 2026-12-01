<script setup lang="ts">
import { motion } from 'motion-v'
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { previousPath } from '@/app/router'
import { useRouteFocus } from '@/app/useRouteFocus'
import { tryChartGeometry } from '@/chart/chartGeometry'
import ChartWheel from '@/chart/ChartWheel.vue'
import { modeNote } from '@/chart/chartTexts'
import { useOrderStatus } from '@/features/creation/useOrderStatus'
import MotionToggle from '@/features/home/MotionToggle.vue'
import { creationLayout } from '@/scene/compositions'
import { plates } from '@/scene/plates'
import { useSceneStore } from '@/scene/sceneStore'
import CosmosIcon from '@/ui/CosmosIcon.vue'
import PrimaryCTA from '@/ui/PrimaryCTA.vue'

import ChapterNav from './ChapterNav.vue'
import ChartExplorer from './ChartExplorer.vue'
import IllustrationPlate from './IllustrationPlate.vue'
import ReadingChapters from './ReadingChapters.vue'
import { birthLine, isActive, readingPlaceholder, resultTexts, statusLine } from './result'
import { entryKind, lastChapter, markShown, rememberChapter, wasShown } from './resultEntry'
import { heroShowsDegrees, heroWheel, labelSeparation } from './resultLayout'
import ResultDownloads from './ResultDownloads.vue'
import { useReading } from './useReading'

// SCR-07 «Личный атлас» (Р-E1). The hero stands exactly in the final frame
// of SCR-06 — the wheel on the scene planet, the text in the same column —
// so arriving from the scene changes the words around the chart, not the
// chart. Below it the book: the chart to explore, the eight chapters with the
// illustration as a plate, the questions, the materials. Two sources only:
// the order (polled by the shared useOrderStatus) and the accepted text.

const route = useRoute()
const scene = useSceneStore()

const id = computed(() => String(route.params.id))
const { order, serverPhase, connection, error, refresh } = useOrderStatus(id)
const readingReady = computed(() => order.value?.generation.reading_ready ?? false)
const { reading, state: readingState, retry: retryReading } = useReading(id, readingReady)

const heading = useTemplateRef<HTMLElement>('heading')
useRouteFocus(heading)

const prefersReduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
const entry = entryKind({
  id: id.value,
  back: previousPath(useRouter()),
  seen: wasShown(id.value),
  reduced: prefersReduced || scene.motionPaused,
})

const layout = computed(() => (scene.viewport ? creationLayout(scene.viewport) : null))
const stacked = computed(() => layout.value?.stacked ?? scene.orientation === 'portrait')
const wheel = computed(() => heroWheel(scene.frameFor('result')))
const showDegrees = computed(() => heroShowsDegrees(stacked.value, wheel.value?.radius ?? 0))

const portraitPlate = plates['hero-portrait']
const planet = { src: portraitPlate.src, width: portraitPlate.width, height: portraitPlate.height, circle: portraitPlate.planet }

const geometry = computed(() => {
  const chart = order.value?.chart
  const w = wheel.value
  if (!chart || !w) return null
  return tryChartGeometry(chart, { minLabelSeparation: labelSeparation(w.radius, showDegrees.value) })
})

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

const name = computed(() => order.value?.profile.name ?? '')
const birth = computed(() => (order.value ? birthLine(order.value) : null))
const note = computed(() => (order.value ? modeNote(order.value.chart.mode, order.value.chart.time_basis) : null))
const status = computed(() => statusLine(serverPhase.value, order.value))
const active = computed(() => isActive(serverPhase.value))
const placeholder = computed(() => readingPlaceholder(serverPhase.value))
const chapters = computed(() => reading.value?.sections.map((s) => ({ key: s.key, title: s.title })) ?? [])
const current = ref<string | null>(null)

const scrollBehavior = (): ScrollBehavior => (entry === 'reduced' || prefersReduced ? 'auto' : 'smooth')

/** In-page moves keep the URL clean and move focus with the view, like a route change. */
async function goTo(target: string, headingId: string) {
  await nextTick()
  const el = document.getElementById(target)
  if (!el) return
  el.scrollIntoView({ behavior: scrollBehavior(), block: 'start' })
  document.getElementById(headingId)?.focus({ preventScroll: true })
}

function goToChapter(key: string) {
  rememberChapter(id.value, key)
  void goTo(`chapter-${key}`, `chapter-title-${key}`)
}

function onCurrent(key: string) {
  current.value = key
  rememberChapter(id.value, key)
}

/** M09: a repeated visit lands where the reading stopped, without a smooth scroll. */
const restored = ref(entry !== 'return')
watch(reading, async (text) => {
  if (!text || restored.value) return
  restored.value = true
  const key = lastChapter(id.value)
  if (!key || !text.sections.some((s) => s.key === key)) return
  await nextTick()
  document.getElementById(`chapter-${key}`)?.scrollIntoView({ behavior: 'auto', block: 'start' })
})

const RETURN_KEY = 'lk.login.return'

function rememberReturn() {
  try {
    sessionStorage.setItem(RETURN_KEY, route.fullPath)
  } catch {
    // Without storage the login opens the cabinet instead (В-11).
  }
}

onMounted(() => { markShown(id.value); })
</script>

<template>
  <motion.main
    id="main"
    class="result"
    :class="[`result--${entry}`, stacked ? 'result--stacked' : 'result--wide']"
    :initial="{ opacity: 1 }"
    :animate="{ opacity: 1 }"
    :exit="{ opacity: 0, transition: { duration: 0.24 } }"
    :style="layoutStyle"
  >
    <div v-if="wheel && geometry && !error" class="result__wheel" aria-hidden="true">
      <ChartWheel class="result__chart" :geometry="geometry" :size="wheel.size" :show-degrees="showDegrees" :planet="planet" />
    </div>

    <div class="result__hero">
      <header class="result__top">
        <RouterLink class="result__link" to="/">
          <CosmosIcon class="result__link-icon" name="arrow-left" />
          <span>{{ resultTexts.home }}</span>
        </RouterLink>
        <button v-if="order && !error" class="result__top-action" type="button" @click="goTo('materials', 'materials-title')">{{ resultTexts.materials }}</button>
      </header>

      <div class="result__column">
        <template v-if="error === 'not_found'">
          <h1 ref="heading" class="result__title" tabindex="-1">
            <span class="result__title-accent">{{ resultTexts.notFoundTitle }}</span>
          </h1>
          <p class="result__birth">{{ resultTexts.notFound }}</p>
          <div class="result__actions">
            <PrimaryCTA class="result__cta" to="/">{{ resultTexts.home }}</PrimaryCTA>
          </div>
        </template>

        <template v-else-if="error === 'unauthenticated'">
          <h1 ref="heading" class="result__title" tabindex="-1">
            <span class="result__title-accent">{{ resultTexts.signedOutTitle }}</span>
          </h1>
          <p class="result__birth">{{ resultTexts.signedOut }}</p>
          <div class="result__actions">
            <PrimaryCTA class="result__cta" :to="{ name: 'login' }" @click="rememberReturn">{{ resultTexts.signIn }}</PrimaryCTA>
          </div>
        </template>

        <template v-else>
          <!-- The words appear with the order, so the opening plays when there is something to open. -->
          <h1 ref="heading" class="result__title" tabindex="-1" :aria-busy="!order">
            <template v-if="order">
              <span class="result__title-line">{{ name }},</span>
              <span class="result__title-accent">{{ resultTexts.titleAccent }}</span>
            </template>
            <span v-else class="result__title-wait">{{ statusLine('loading', null) }}</span>
          </h1>
          <p v-if="birth" class="result__birth">{{ birth }}</p>
          <p v-if="note" class="result__note">{{ note }}</p>

          <p v-if="reading" class="result__summary">{{ reading.summary }}</p>

          <p v-if="status && order" class="result__status" role="status">
            <span v-if="active" class="result__pulse" aria-hidden="true" />
            <span class="result__status-text">{{ status }}</span>
          </p>
          <p v-if="connection === 'retrying'" class="result__retry" role="status">{{ resultTexts.retrying }}</p>

          <div v-if="order" class="result__actions">
            <PrimaryCTA v-if="reading" class="result__cta" @click="goTo('reading', 'reading-title')">{{ resultTexts.read }}</PrimaryCTA>
            <button class="result__text-link" type="button" @click="goTo('chart', 'chart-title')">{{ resultTexts.explore }}</button>
            <RouterLink v-if="serverPhase === 'needs_review:review'" class="result__text-link" :to="{ name: 'support' }">{{ resultTexts.support }}</RouterLink>
          </div>
        </template>
      </div>
    </div>

    <div v-if="order && !error" class="result__body">
      <section id="chart" class="result__section" aria-labelledby="chart-title">
        <h2 id="chart-title" class="result__h2" tabindex="-1">{{ resultTexts.chart }}</h2>
        <ChartExplorer :chart="order.chart" :planet="planet" />
      </section>

      <section id="reading" class="result__section result__reading" aria-labelledby="reading-title">
        <h2 id="reading-title" class="result__h2" tabindex="-1">{{ resultTexts.reading }}</h2>
        <div class="result__reading-grid">
          <ChapterNav v-if="reading" class="result__nav" :chapters="chapters" :current="current" @go="goToChapter" />
          <div class="result__reading-main">
            <ReadingChapters v-if="reading" :reading="reading" @current="onCurrent">
              <template #plate>
                <IllustrationPlate :id="order.id" :availability="order.files.png" />
              </template>
            </ReadingChapters>
            <div v-else class="result__placeholder">
              <p v-if="readingState === 'failed'" class="result__placeholder-text">{{ resultTexts.readingFailed }}</p>
              <p v-else class="result__placeholder-text">{{ readingReady ? '\u00a0' : placeholder }}</p>
              <button v-if="readingState === 'failed'" class="result__text-link" type="button" @click="retryReading">{{ resultTexts.retry }}</button>
            </div>
          </div>
        </div>
      </section>

      <section id="materials" class="result__section" aria-labelledby="materials-title">
        <h2 id="materials-title" class="result__h2" tabindex="-1">{{ resultTexts.materials }}</h2>
        <ResultDownloads :order="order" @stale="refresh" />
      </section>

      <footer class="result__foot">
        <RouterLink class="result__link" to="/">
          <CosmosIcon class="result__link-icon" name="arrow-left" />
          <span>{{ resultTexts.home }}</span>
        </RouterLink>
        <MotionToggle />
      </footer>
    </div>
  </motion.main>
</template>

<style scoped>
.result {
  --u: var(--scene-u, 1px);
  position: relative;
  z-index: var(--cosmos-z-content);
  min-height: 100svh;
  overflow-x: clip;
}

/* The hero wheel is pinned to the scene like the wheel of SCR-06: the two are one picture. */
.result__wheel {
  position: fixed;
  top: calc(var(--wheel-y) - var(--wheel-r));
  left: calc(var(--wheel-x) - var(--wheel-r));
  width: calc(var(--wheel-r) * 2);
  height: calc(var(--wheel-r) * 2);
  pointer-events: none;
}

.result__chart {
  position: absolute;
  inset: 0;
}

.result__hero {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 100svh;
  padding: 0 var(--cosmos-page-gutter);
}

.result__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 64px;
}

.result__link,
.result__top-action {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-height: var(--cosmos-target-min);
  margin: 0;
  padding: 0;
  border: 0;
  background: none;
  color: #b9bfc5;
  font: inherit;
  font-size: 13px;
  letter-spacing: 0.02em;
  text-decoration: none;
  cursor: pointer;
  transition: color var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.result__link-icon {
  font-size: 18px;
  transition: transform var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.result__column {
  position: relative;
  width: 100%;
}

.result__title {
  margin: 0;
  color: #f6f4ef;
  font-size: clamp(32px, 8.6vw, 36px);
  font-weight: 300;
  letter-spacing: -0.025em;
  line-height: 1.02;
}

.result__title:focus {
  outline: none;
}

.result__title-line,
.result__title-accent {
  display: block;
  text-wrap: balance;
}

.result__title-accent {
  color: var(--cosmos-gold-pale);
  font-family: var(--cosmos-font-serif);
  font-size: 1.078em;
  font-style: italic;
  font-weight: 400;
  letter-spacing: -0.01em;
  line-height: 1.2;
}

.result__title-wait {
  display: block;
  min-height: 2.2em;
  color: var(--cosmos-faint);
  font-size: 15px;
  font-weight: 400;
  letter-spacing: 0;
  line-height: 1.5;
}

.result__birth {
  max-width: 44ch;
  min-height: 1.5em;
  margin: 12px 0 0;
  color: var(--cosmos-muted);
  font-size: 16px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  text-wrap: pretty;
}

.result__note {
  max-width: 46ch;
  margin: 10px 0 0;
  color: var(--cosmos-faint);
  font-size: 14px;
  line-height: 1.5;
  text-wrap: pretty;
}

.result__summary {
  max-width: 34ch;
  margin: 24px 0 0;
  color: var(--cosmos-text);
  font-family: var(--cosmos-font-serif);
  font-size: 22px;
  line-height: 1.4;
  text-wrap: pretty;
}

.result__status {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 24px 0 0;
  color: var(--cosmos-text);
  font-size: 15px;
  line-height: 1.45;
}

.result__status-text {
  max-width: 40ch;
  text-wrap: pretty;
}

.result__retry {
  margin: 6px 0 0;
  color: var(--cosmos-faint);
  font-size: 13px;
}

/* Activity, not progress: the thin running line of SCR-05/06. */
.result__pulse {
  position: relative;
  flex: none;
  width: 28px;
  height: 1px;
  overflow: hidden;
  background: rgba(225, 218, 207, .2);
}

.result__pulse::after {
  position: absolute;
  inset: 0;
  background: var(--cosmos-gold-pale);
  animation: result-pulse 1.4s var(--cosmos-ease-in-out) infinite;
  content: "";
}

.result__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 28px;
  margin-top: 24px;
}

.result__cta {
  --cta-width: min(100%, 260px);
}

.result__text-link {
  display: inline-flex;
  align-items: center;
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

/* The book scrolls over the sky and covers the pinned wheel. */
.result__body {
  position: relative;
  padding: 120px var(--cosmos-page-gutter) 0;
  background: linear-gradient(to bottom, rgba(7, 17, 29, 0), var(--cosmos-bg) 120px);
}

.result__section {
  max-width: 72rem;
  margin: 0 auto;
  scroll-margin-top: 24px;
}

.result__section + .result__section {
  margin-top: clamp(96px, 12vw, 160px);
}

.result__h2 {
  margin: 0 0 24px;
  color: var(--cosmos-gold-pale);
  font-family: var(--cosmos-font-serif);
  font-size: clamp(44px, 6vw, 76px);
  font-style: italic;
  font-weight: 400;
  letter-spacing: -0.01em;
  line-height: 1;
}

.result__h2:focus {
  outline: none;
}

.result__reading-grid {
  display: grid;
  gap: 32px;
}

.result__nav {
  margin: 0 calc(var(--cosmos-page-gutter) * -1);
  padding: 0 var(--cosmos-page-gutter);
}

.result__placeholder {
  max-width: 40rem;
  padding: 40px 0;
  border-top: 1px solid var(--cosmos-line);
}

.result__placeholder-text {
  min-height: 1.4em;
  margin: 0;
  color: var(--cosmos-muted);
  font-family: var(--cosmos-font-serif);
  font-size: 24px;
  font-style: italic;
  line-height: 1.4;
  text-wrap: pretty;
}

.result__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  max-width: 72rem;
  margin: clamp(96px, 12vw, 160px) auto 0;
  padding: 24px 0 max(24px, env(safe-area-inset-bottom));
  border-top: 1px solid var(--cosmos-line);
}

@media (hover: hover) and (pointer: fine) {
  .result__link:hover,
  .result__top-action:hover {
    color: var(--cosmos-text);
  }

  .result__link:hover .result__link-icon {
    transform: translateX(-3px);
  }

  .result__text-link:hover {
    text-decoration-color: currentColor;
  }
}

/* Stacked (phones, tablets): the wheel holds the top, the text starts under its labels — as in SCR-06. */
.result--stacked .result__column {
  padding-top: calc(var(--column-top, 0px) - 64px + 26px);
  padding-bottom: 48px;
}

@media (min-width: 600px) {
  .result--stacked .result__column {
    width: var(--column-width);
    margin-left: calc(var(--column-left) - var(--cosmos-page-gutter));
  }
}

.result--stacked .result__hero {
  min-height: auto;
}

.result--stacked .result__body {
  padding-top: 64px;
}

/* Wide: the column of SCR-06, centred in the height, beside the wheel. */
.result--wide .result__hero {
  padding: 0 calc(48 * var(--u)) 0 var(--column-left, calc(74.5 * var(--u)));
}

.result--wide .result__top {
  min-height: calc(110 * var(--u));
}

.result--wide .result__column {
  max-width: var(--column-width, 480px);
  margin-block: auto;
  padding-bottom: calc(110 * var(--u));
}

.result--wide .result__title {
  font-size: clamp(40px, calc(56 * var(--u)), 66px);
}

.result--wide .result__birth {
  margin-top: calc(16 * var(--u));
  font-size: max(16px, calc(17 * var(--u)));
}

.result--wide .result__summary {
  font-size: max(21px, calc(24 * var(--u)));
}

.result--wide .result__cta {
  --cta-width: calc(260 * var(--u));
  --cta-height: calc(58 * var(--u));
  --cta-padding-x: calc(24.5 * var(--u));
  --cta-padding-right: calc(21 * var(--u));
  --cta-font: max(14px, calc(15 * var(--u)));
}

@media (min-width: 1100px) {
  .result__reading-grid {
    grid-template-columns: 13rem minmax(0, 1fr);
    gap: 64px;
  }

  .result__nav {
    align-self: start;
    margin: 0;
    padding: 0;
  }
}

/*
 * Openings (SCR-07 §0.5). One orchestrated moment from the scene: the wheel
 * reappears where it stood, the two title lines are uncovered, the rest
 * follows. Only opacity, transform and clip-path animate.
 */
.result--fromCreation .result__wheel {
  /* M08: SCR-06 keeps its wheel on screen until this one replaces it in the same place (order handed over in memory). */
  animation: none;
}

.result--fromCreation .result__title-line,
.result--fromCreation .result__title-accent {
  animation: result-uncover 640ms var(--cosmos-ease-out) both;
}

.result--fromCreation .result__title-line {
  animation-delay: 120ms;
}

.result--fromCreation .result__title-accent {
  animation-delay: 200ms;
}

.result--fromCreation .result__birth,
.result--fromCreation .result__note,
.result--fromCreation .result__summary,
.result--fromCreation .result__status,
.result--fromCreation .result__actions {
  animation: result-rise 520ms var(--cosmos-ease-out) both;
}

.result--fromCreation .result__birth {
  animation-delay: 320ms;
}

.result--fromCreation .result__note {
  animation-delay: 360ms;
}

.result--fromCreation .result__summary,
.result--fromCreation .result__status {
  animation-delay: 400ms;
}

.result--fromCreation .result__actions {
  animation-delay: 480ms;
}

.result--direct .result__wheel,
.result--direct .result__column {
  animation: result-fade 400ms var(--cosmos-ease-out) both;
}

.result--return .result__wheel,
.result--return .result__column {
  animation: result-fade 150ms linear both;
}

.result--reduced .result__wheel,
.result--reduced .result__column {
  animation: result-fade 200ms linear both;
}

@keyframes result-fade {
  from {
    opacity: 0;
  }
}

@keyframes result-uncover {
  from {
    opacity: 0;
    clip-path: inset(0 0 100% 0);
    transform: translateY(0.18em);
  }

  to {
    opacity: 1;
    clip-path: inset(0 0 -20% 0);
    transform: none;
  }
}

@keyframes result-rise {
  from {
    opacity: 0;
    transform: translateY(6px);
  }
}

@keyframes result-pulse {
  from {
    transform: translateX(-100%);
  }

  to {
    transform: translateX(100%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .result__wheel,
  .result__column,
  .result__title-line,
  .result__title-accent,
  .result__birth,
  .result__note,
  .result__summary,
  .result__status,
  .result__actions {
    animation: result-fade 200ms linear both !important;
  }

  .result__pulse {
    display: none;
  }

  .result__link-icon {
    transition: none;
  }
}
</style>
