<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'

import { polar, RINGS, type ChartGeometry } from '@/chart/chartGeometry'
import { bodyLine } from '@/chart/chartTexts'
import { bodyGlyphs } from '@/chart/glyphs'
import type { BodyId } from '@/chart/types'

import { aspectKey, type ChartSelection } from './chartSelection'

// SCR-07 Р-E10: the interactive layer lies over the approved ChartWheel and
// never changes it. Same viewBox, same RINGS, same angles from the shared
// geometry, so every mark here falls exactly on the wheel's own. With a
// selection a veil quietens the instrument between the planet and the
// zodiac, and the chosen body, its glyph and its aspect chords are drawn
// again above it.

const props = defineProps<{
  geometry: ChartGeometry
  size: number
  selection: ChartSelection
}>()

const emit = defineEmits<{ select: [selection: ChartSelection] }>()

const unit = computed(() => props.size / 2)
const small = computed(() => unit.value < 220)
const px = (value: number) => value / unit.value
const f5 = (n: number) => n.toFixed(5)

const chosenBodies = computed<Set<BodyId>>(() => {
  const s = props.selection
  if (!s) return new Set()
  if (s.kind === 'body') return new Set([s.id])
  const aspect = props.geometry.aspects.find((a) => aspectKey(a) === s.key)
  return new Set(aspect ? [aspect.a, aspect.b] : [])
})

const chords = computed(() => {
  const s = props.selection
  if (!s) return []
  return props.geometry.aspects
    .filter((a) => (s.kind === 'body' ? a.a === s.id || a.b === s.id : aspectKey(a) === s.key))
    .map((a) => {
      const from = polar(RINGS.aspects, a.from)
      const to = polar(RINGS.aspects, a.to)
      return { key: aspectKey(a), kind: a.kind, d: `M${f5(from.x)} ${f5(from.y)}L${f5(to.x)} ${f5(to.y)}` }
    })
})

function circle(r: number): string {
  return `M${String(-r)} 0A${String(r)} ${String(r)} 0 1 0 ${String(r)} 0A${String(r)} ${String(r)} 0 1 0 ${String(-r)} 0`
}

/** Annulus from the planet to the zodiac band: the instrument dims, the planet and the signs stay. */
const veil = computed(() => `${circle(RINGS.zodiacInner)}${circle(RINGS.planet)}`)

const marks = computed(() =>
  props.geometry.bodies
    .filter((b) => chosenBodies.value.has(b.id))
    .map((b) => {
      const at = polar(RINGS.bodies, b.angle)
      const glyphAt = polar(RINGS.glyphs, b.labelAngle)
      const k = px(small.value ? 13 : 16) / 24
      return {
        id: b.id,
        at,
        glyphAt,
        glyph: `translate(${f5(glyphAt.x)} ${f5(glyphAt.y)}) scale(${k.toFixed(6)}) translate(-12 -12)`,
        glyphs: bodyGlyphs[b.id],
      }
    }),
)

/** One button per body on its glyph: focus, a name for screen readers, a target for the pointer. */
const targets = computed(() =>
  props.geometry.bodies.map((b) => {
    const p = polar(RINGS.glyphs, b.labelAngle)
    const line = bodyLine(b)
    return {
      id: b.id,
      label: [line.name, line.position, line.retrograde].filter(Boolean).join(', '),
      style: { left: `${((p.x + 1) * 50).toFixed(3)}%`, top: `${((p.y + 1) * 50).toFixed(3)}%` },
    }
  }),
)

const targetsEl = useTemplateRef<HTMLElement>('targetsEl')
const focusIndex = ref(0)

function isChosen(id: BodyId): boolean {
  return props.selection?.kind === 'body' && props.selection.id === id
}

function toggle(id: BodyId, index: number) {
  focusIndex.value = index
  emit('select', isChosen(id) ? null : { kind: 'body', id })
}

/** Roving focus in the canonical order Sun → Pluto; Escape clears the selection. */
async function onKey(event: KeyboardEvent, index: number) {
  const n = targets.value.length
  const moves: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }
  if (event.key === 'Escape') {
    if (props.selection) {
      event.preventDefault()
      emit('select', null)
    }
    return
  }
  let next: number | null = null
  if (event.key in moves) next = (index + (moves[event.key] as number) + n) % n
  if (event.key === 'Home') next = 0
  if (event.key === 'End') next = n - 1
  if (next === null) return
  event.preventDefault()
  focusIndex.value = next
  await nextTick()
  targetsEl.value?.querySelectorAll<HTMLButtonElement>('button')[next]?.focus()
}
</script>

<template>
  <div class="interaction" :class="{ 'is-selecting': selection !== null }">
    <svg class="interaction__svg" viewBox="-1 -1 2 2" aria-hidden="true" focusable="false">
      <defs>
        <mask id="interaction-planet" maskUnits="userSpaceOnUse" x="-1" y="-1" width="2" height="2">
          <rect x="-1" y="-1" width="2" height="2" fill="#fff" />
          <circle :r="RINGS.planet" fill="#000" />
        </mask>
      </defs>
      <g class="interaction__focus">
        <path class="interaction__veil" :d="veil" fill-rule="evenodd" />
        <g mask="url(#interaction-planet)">
          <path v-for="c in chords" :key="c.key" class="interaction__chord" :class="`interaction__chord--${c.kind}`" :d="c.d" />
        </g>
        <g v-for="m in marks" :key="m.id">
          <circle class="interaction__ring" :cx="m.at.x" :cy="m.at.y" :r="px(9)" />
          <circle class="interaction__glyph-halo" :cx="m.glyphAt.x" :cy="m.glyphAt.y" :r="px(small ? 13 : 15)" />
          <g class="interaction__glyph" :transform="m.glyph">
            <path v-for="(d, k) in m.glyphs.strokes" :key="k" :d="d" />
            <path v-for="(d, k) in m.glyphs.fills ?? []" :key="`f${k}`" class="interaction__glyph-fill" :d="d" />
          </g>
        </g>
      </g>
    </svg>

    <div ref="targetsEl" class="interaction__targets" role="group" aria-label="Планеты на карте">
      <button
        v-for="(t, i) in targets"
        :key="t.id"
        class="interaction__target"
        :class="{ 'is-chosen': isChosen(t.id) }"
        :style="t.style"
        type="button"
        :tabindex="i === focusIndex ? 0 : -1"
        :aria-pressed="isChosen(t.id)"
        :aria-label="t.label"
        :data-target="t.id"
        @click="toggle(t.id, i)"
        @keydown="onKey($event, i)"
        @focus="focusIndex = i"
      />
    </div>
  </div>
</template>

<style scoped>
.interaction {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.interaction__svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.interaction__focus {
  opacity: 0;
  transition: opacity 240ms var(--cosmos-ease-out);
}

.is-selecting .interaction__focus {
  opacity: 1;
}

.interaction__veil {
  fill: rgba(7, 17, 29, .66);
}

.interaction__chord {
  fill: none;
  stroke-width: 1.6;
  stroke-linecap: round;
  vector-effect: non-scaling-stroke;
}

.interaction__chord--trine,
.interaction__chord--sextile {
  stroke: rgba(236, 208, 150, .95);
}

.interaction__chord--square,
.interaction__chord--opposition {
  stroke: rgba(206, 218, 236, .9);
}

.interaction__chord--conjunction {
  stroke: rgba(246, 222, 170, 1);
  stroke-width: 2.4;
}

.interaction__ring {
  fill: none;
  stroke: var(--cosmos-gold-light);
  stroke-width: 1.2;
  vector-effect: non-scaling-stroke;
}

.interaction__glyph-halo {
  fill: rgba(7, 17, 29, .9);
  stroke: rgba(227, 201, 148, .55);
  stroke-width: 1;
  vector-effect: non-scaling-stroke;
}

.interaction__glyph path {
  fill: none;
  stroke: var(--cosmos-gold-light);
  stroke-width: 1.3;
  stroke-linecap: round;
  stroke-linejoin: round;
  vector-effect: non-scaling-stroke;
}

.interaction__glyph .interaction__glyph-fill {
  fill: var(--cosmos-gold-light);
  stroke: none;
}

.interaction__targets {
  position: absolute;
  inset: 0;
}

.interaction__target {
  position: absolute;
  width: var(--cosmos-target-min);
  height: var(--cosmos-target-min);
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  cursor: pointer;
  pointer-events: auto;
  transform: translate(-50%, -50%);
  -webkit-tap-highlight-color: transparent;
}

.interaction__target:focus-visible {
  outline: 1px solid var(--cosmos-focus);
  outline-offset: -8px;
}

@media (hover: hover) and (pointer: fine) {
  .interaction__target:hover {
    background: radial-gradient(circle, rgba(227, 201, 148, .14) 0 34%, transparent 36%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .interaction__focus {
    transition: none;
  }
}
</style>
