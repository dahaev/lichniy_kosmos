<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'

import { tryChartGeometry } from '@/chart/chartGeometry'
import ChartWheel, { type WheelPlanet } from '@/chart/ChartWheel.vue'
import { bodyLine, bodyNames, modeNote, warningText, wheelLabel } from '@/chart/chartTexts'
import type { BodyId, Chart } from '@/chart/types'

import ChartInteraction from './ChartInteraction.vue'
import { aspectKey, aspectLine, bodyDetails, type ChartSelection } from './chartSelection'
import { labelSeparation } from './resultLayout'
import { resultTexts } from './result'

// The chapter «Карта» (SCR-07 §0.3): the same wheel as the hero, large and
// interactive, with a panel that tells what the chosen body or aspect is,
// and the text lists that are both its alternative and its other controls.

const props = defineProps<{ chart: Chart; planet: WheelPlanet }>()

const box = useTemplateRef<HTMLElement>('box')
const width = ref(0)
let observer: ResizeObserver | null = null

onMounted(() => {
  const el = box.value
  if (!el) return
  width.value = el.clientWidth
  observer = new ResizeObserver(([entry]) => {
    if (entry) width.value = entry.contentRect.width
  })
  observer.observe(el)
})

onBeforeUnmount(() => observer?.disconnect())

/** Axis labels and «0° Овна» stand outside the zodiac: they need their own margin (as SCR-06 Р-D40). */
const size = computed(() => {
  const room = width.value < 600 ? Math.max(58, width.value * 0.07) : 44
  return Math.max(0, Math.min(560, Math.floor(width.value - 2 * room)))
})

const geometry = computed(() => (size.value > 0 ? tryChartGeometry(props.chart, { minLabelSeparation: labelSeparation(size.value / 2, false) }) : null))

const selection = ref<ChartSelection>(null)

function select(next: ChartSelection) {
  selection.value = next
}

function toggleBody(id: BodyId) {
  select(selection.value?.kind === 'body' && selection.value.id === id ? null : { kind: 'body', id })
}

function toggleAspect(key: string) {
  select(selection.value?.kind === 'aspect' && selection.value.key === key ? null : { kind: 'aspect', key })
}

const positions = computed(() => geometry.value?.bodies.map((b) => ({ id: b.id, ...bodyLine(b) })) ?? [])
const aspects = computed(() => geometry.value?.aspects.map((a) => ({ key: aspectKey(a), text: aspectLine(a) })) ?? [])

const details = computed(() => {
  const g = geometry.value
  const s = selection.value
  if (!g || s?.kind !== 'body') return null
  const body = g.bodies.find((b) => b.id === s.id)
  return body ? bodyDetails(g, body) : null
})

const aspectDetails = computed(() => {
  const g = geometry.value
  const s = selection.value
  if (!g || s?.kind !== 'aspect') return null
  const aspect = g.aspects.find((a) => aspectKey(a) === s.key)
  if (!aspect) return null
  const ends = [aspect.a, aspect.b].map((id) => g.bodies.find((b) => b.id === id)).filter((b) => b !== undefined)
  return { title: aspectLine(aspect), ends: ends.map((b) => ({ id: b.id, ...bodyLine(b) })) }
})

const note = computed(() => modeNote(props.chart.mode, props.chart.time_basis))
const warnings = computed(() => props.chart.warnings.filter((w) => !w.body).map((w) => warningText(w)))
const label = computed(() => (geometry.value ? wheelLabel(geometry.value) : ''))

function onKey(event: KeyboardEvent) {
  if (event.key === 'Escape' && selection.value) select(null)
}
</script>

<template>
  <div class="explorer" @keydown="onKey">
    <p class="explorer__intro">{{ resultTexts.chartIntro }}</p>
    <p v-if="note" class="explorer__note">{{ note }}</p>
    <p v-for="(w, i) in warnings" :key="i" class="explorer__note">{{ w }}</p>

    <div class="explorer__stage">
      <div ref="box" class="explorer__wheel-box">
        <div v-if="geometry" class="explorer__wheel" :style="{ width: `${size}px`, height: `${size}px` }" role="group" :aria-label="label">
          <ChartWheel :geometry="geometry" :size="size" :show-degrees="false" :planet="planet" />
          <ChartInteraction :geometry="geometry" :size="size" :selection="selection" @select="select" />
        </div>
        <p v-else-if="width > 0" class="explorer__note">{{ resultTexts.noChart }}</p>
      </div>

      <aside class="explorer__panel" aria-live="polite">
        <template v-if="details">
          <h3 class="explorer__panel-title">{{ details.name }}</h3>
          <p class="explorer__panel-line">{{ details.position }}</p>
          <p v-if="details.retrograde" class="explorer__panel-meta">{{ details.retrograde }}</p>
          <p v-if="details.range" class="explorer__panel-meta">{{ details.range }}</p>
          <p v-for="(w, i) in details.warnings" :key="i" class="explorer__panel-meta">{{ w }}</p>
          <ul v-if="details.aspects.length" class="explorer__panel-aspects">
            <li v-for="a in details.aspects" :key="a.key">
              <button class="explorer__link" type="button" @click="toggleAspect(a.key)">{{ a.text }}</button>
            </li>
          </ul>
          <p v-else class="explorer__panel-meta">Аспектов у этой планеты сервер не отметил.</p>
          <button class="explorer__clear" type="button" @click="select(null)">{{ resultTexts.clear }}</button>
        </template>
        <template v-else-if="aspectDetails">
          <h3 class="explorer__panel-title explorer__panel-title--aspect">{{ aspectDetails.title }}</h3>
          <ul class="explorer__panel-ends">
            <li v-for="e in aspectDetails.ends" :key="e.id">
              <button class="explorer__link" type="button" @click="toggleBody(e.id)">{{ e.name }}</button>
              <span class="explorer__panel-meta">{{ e.position }}</span>
            </li>
          </ul>
          <button class="explorer__clear" type="button" @click="select(null)">{{ resultTexts.clear }}</button>
        </template>
        <template v-else>
          <h3 class="explorer__panel-title explorer__panel-title--empty">{{ resultTexts.chartHint }}</h3>
          <p class="explorer__panel-meta">{{ resultTexts.chartIntro }}</p>
        </template>
      </aside>
    </div>

    <div class="explorer__lists">
      <section class="explorer__list-block" aria-labelledby="explorer-positions">
        <h3 id="explorer-positions" class="explorer__list-title">{{ resultTexts.positions }}</h3>
        <ul class="explorer__list explorer__list--grid">
          <li v-for="p in positions" :key="p.id">
            <button
              class="explorer__row"
              :class="{ 'is-chosen': selection?.kind === 'body' && selection.id === p.id }"
              type="button"
              :aria-pressed="selection?.kind === 'body' && selection.id === p.id"
              @click="toggleBody(p.id)"
            >
              <span class="explorer__row-name">{{ bodyNames[p.id] }}</span>
              <span class="explorer__row-where">{{ p.position }}<template v-if="p.retrograde">, {{ p.retrograde }}</template></span>
            </button>
          </li>
        </ul>
      </section>
      <section class="explorer__list-block" aria-labelledby="explorer-aspects">
        <h3 id="explorer-aspects" class="explorer__list-title">{{ resultTexts.aspects }}</h3>
        <ul v-if="aspects.length" class="explorer__list">
          <li v-for="a in aspects" :key="a.key">
            <button
              class="explorer__row explorer__row--aspect"
              :class="{ 'is-chosen': selection?.kind === 'aspect' && selection.key === a.key }"
              type="button"
              :aria-pressed="selection?.kind === 'aspect' && selection.key === a.key"
              @click="toggleAspect(a.key)"
            >
              {{ a.text }}
            </button>
          </li>
        </ul>
        <p v-else class="explorer__note">{{ resultTexts.noAspects }}</p>
      </section>
    </div>
  </div>
</template>

<style scoped>
.explorer__intro,
.explorer__note {
  max-width: 60ch;
  margin: 0;
  color: var(--cosmos-muted);
  font-size: 15px;
  line-height: 1.55;
  text-wrap: pretty;
}

.explorer__intro {
  color: var(--cosmos-text);
  font-size: 17px;
}

.explorer__note {
  margin-top: 8px;
}

.explorer__stage {
  display: grid;
  gap: 32px;
  margin-top: 40px;
}

.explorer__wheel-box {
  display: flex;
  justify-content: center;
  min-width: 0;
  padding-block: 40px;
}

.explorer__wheel {
  position: relative;
  flex: none;
}

.explorer__panel {
  min-height: 15rem;
  padding-top: 20px;
  border-top: 1px solid var(--cosmos-line);
}

.explorer__panel-title {
  margin: 0;
  color: var(--cosmos-text);
  font-family: var(--cosmos-font-serif);
  font-size: 40px;
  font-weight: 400;
  line-height: 1.05;
}

.explorer__panel-title--aspect {
  font-size: 30px;
  line-height: 1.15;
}

.explorer__panel-title--empty {
  color: var(--cosmos-gold-pale);
  font-size: 30px;
  font-style: italic;
}

.explorer__panel-line {
  margin: 10px 0 0;
  color: var(--cosmos-gold-light);
  font-size: 18px;
  font-variant-numeric: tabular-nums;
}

.explorer__panel-meta {
  display: block;
  max-width: 40ch;
  margin: 8px 0 0;
  color: var(--cosmos-muted);
  font-size: 14px;
  line-height: 1.5;
}

.explorer__panel-aspects,
.explorer__panel-ends {
  display: grid;
  gap: 2px;
  margin: 18px 0 0;
  padding: 0;
  list-style: none;
}

.explorer__panel-ends li {
  display: grid;
  gap: 0;
  margin-bottom: 8px;
}

.explorer__panel-ends .explorer__panel-meta {
  margin-top: 0;
}

.explorer__link,
.explorer__clear {
  min-height: 36px;
  margin: 0;
  padding: 0;
  border: 0;
  background: none;
  color: var(--cosmos-text);
  font: inherit;
  font-size: 15px;
  text-align: left;
  cursor: pointer;
  text-decoration: underline;
  text-decoration-color: rgba(227, 201, 148, .35);
  text-underline-offset: 0.3em;
}

.explorer__clear {
  min-height: var(--cosmos-target-min);
  margin-top: 16px;
  color: var(--cosmos-gold-light);
  font-size: 14px;
}

.explorer__lists {
  display: grid;
  gap: 40px;
  margin-top: 48px;
}

.explorer__list-title {
  margin: 0 0 12px;
  color: var(--cosmos-gold-pale);
  font-family: var(--cosmos-font-serif);
  font-size: 24px;
  font-style: italic;
  font-weight: 400;
}

.explorer__list {
  display: grid;
  margin: 0;
  padding: 0;
  border-top: 1px solid var(--cosmos-line);
  list-style: none;
}

.explorer__row {
  display: grid;
  grid-template-columns: 7.5em minmax(0, 1fr);
  gap: 12px;
  width: 100%;
  min-height: var(--cosmos-target-min);
  margin: 0;
  padding: 10px 0;
  border: 0;
  border-bottom: 1px solid rgba(225, 218, 207, .1);
  background: none;
  color: var(--cosmos-text);
  font: inherit;
  font-size: 15px;
  line-height: 1.4;
  text-align: left;
  cursor: pointer;
  transition: color var(--cosmos-dur-micro) var(--cosmos-ease-out), background-color var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.explorer__row--aspect {
  display: block;
}

.explorer__row-name {
  color: var(--cosmos-faint);
}

.explorer__row-where {
  font-variant-numeric: tabular-nums;
}

.explorer__row.is-chosen {
  color: var(--cosmos-gold-light);
  background: linear-gradient(to right, rgba(200, 170, 119, .1), transparent 70%);
}

.explorer__row.is-chosen .explorer__row-name {
  color: var(--cosmos-gold-pale);
}

@media (hover: hover) and (pointer: fine) {
  .explorer__row:hover {
    color: var(--cosmos-gold-light);
  }

  .explorer__link:hover,
  .explorer__clear:hover {
    text-decoration-color: currentColor;
  }
}

@media (min-width: 960px) {
  .explorer__stage {
    grid-template-columns: minmax(0, 1fr) minmax(260px, 22rem);
    align-items: center;
    gap: 56px;
  }

  .explorer__panel {
    padding-top: 0;
    padding-left: 32px;
    border-top: 0;
    border-left: 1px solid var(--cosmos-line);
  }

  .explorer__lists {
    grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr);
    gap: 56px;
  }

  .explorer__list--grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 28px;
  }
}
</style>
