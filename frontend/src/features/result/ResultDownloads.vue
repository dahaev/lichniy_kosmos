<script setup lang="ts">
import { computed, ref } from 'vue'

import type { Order } from '@/features/creation/orderStatus'
import CosmosIcon from '@/ui/CosmosIcon.vue'

import { readFile, saveBlob, type FileKind } from './reading'
import { downloadProblems, fileRows, resultTexts, type DownloadProblem } from './result'

// Materials (SCR-07 §0.2): each file says whether it is ready, will come by
// itself, or is not expected now. A download is a free read of stored
// material; a 409 means the order moved on, so the status is read again.

const props = defineProps<{ order: Order }>()
const emit = defineEmits<{ stale: [] }>()

const rows = computed(() => fileRows(props.order))
const busy = ref<FileKind | null>(null)
const problem = ref<{ kind: FileKind; text: string } | null>(null)

async function download(kind: FileKind) {
  if (busy.value) return
  busy.value = kind
  problem.value = null
  const result = await readFile(props.order.id, kind)
  busy.value = null
  if (result.kind === 'file') {
    saveBlob(result.blob, result.filename ?? `razbor.${kind}`)
    return
  }
  problem.value = { kind, text: downloadProblems[result.kind satisfies DownloadProblem] }
  if (result.kind === 'not_ready') emit('stale')
}
</script>

<template>
  <div class="downloads">
    <p class="downloads__intro">{{ resultTexts.materialsIntro }}</p>
    <ul class="downloads__list">
      <li v-for="row in rows" :key="row.kind" class="downloads__row" :class="`is-${row.availability}`">
        <span class="downloads__kind">{{ row.title }}</span>
        <span class="downloads__note">
          {{ row.note }}
          <span class="downloads__state">{{ row.state }}</span>
        </span>
        <button
          v-if="row.availability === 'available'"
          class="downloads__action"
          type="button"
          :disabled="busy !== null"
          :aria-busy="busy === row.kind"
          @click="download(row.kind)"
        >
          <span>{{ busy === row.kind ? resultTexts.downloading : resultTexts.download }}</span>
          <span class="visually-hidden"> {{ row.title }}</span>
          <CosmosIcon class="downloads__icon" name="arrow-right" />
        </button>
        <p v-if="problem?.kind === row.kind" class="downloads__problem" role="alert">{{ problem.text }}</p>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.downloads__intro {
  max-width: 52ch;
  margin: 0;
  color: var(--cosmos-muted);
  font-size: 15px;
  line-height: 1.55;
}

.downloads__list {
  margin: 28px 0 0;
  padding: 0;
  border-top: 1px solid var(--cosmos-line);
  list-style: none;
}

.downloads__row {
  display: grid;
  grid-template-columns: 4.5rem minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px 20px;
  min-height: 76px;
  padding: 14px 0;
  border-bottom: 1px solid var(--cosmos-line);
}

.downloads__kind {
  color: var(--cosmos-gold-light);
  font-family: var(--cosmos-font-serif);
  font-size: 26px;
  line-height: 1;
}

.downloads__note {
  display: grid;
  gap: 2px;
  color: var(--cosmos-text);
  font-size: 15px;
  line-height: 1.4;
}

.downloads__state {
  color: var(--cosmos-faint);
  font-size: 13px;
}

.is-available .downloads__state {
  color: var(--cosmos-muted);
}

.is-unavailable .downloads__kind {
  color: var(--cosmos-faint);
}

.downloads__action {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-height: var(--cosmos-target-min);
  margin: 0;
  padding: 0 4px;
  border: 0;
  background: none;
  color: var(--cosmos-text);
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}

.downloads__action:disabled {
  cursor: progress;
  opacity: .6;
}

.downloads__icon {
  font-size: 18px;
  transform: rotate(90deg);
  transition: transform var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.downloads__problem {
  grid-column: 2 / -1;
  margin: 0;
  color: var(--cosmos-danger);
  font-size: 14px;
}

@media (hover: hover) and (pointer: fine) {
  .downloads__action:not(:disabled):hover .downloads__icon {
    transform: rotate(90deg) translateX(3px);
  }
}

@media (max-width: 479px) {
  .downloads__row {
    grid-template-columns: 3.5rem minmax(0, 1fr);
  }

  .downloads__action {
    grid-column: 2;
    justify-self: start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .downloads__icon {
    transition: none;
  }
}
</style>
