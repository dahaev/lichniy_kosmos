<script setup lang="ts">
import { computed, ref } from 'vue'

import CosmosIcon from '@/ui/CosmosIcon.vue'

import { resultTexts } from './result'

// Chapter navigation of the long read (SCR-07 §0.3): a quiet sticky rail of
// titles on wide screens, a single sticky line with the current chapter on
// narrow ones that opens the same list.

const props = defineProps<{ chapters: { key: string; title: string }[]; current: string | null }>()
const emit = defineEmits<{ go: [key: string] }>()

const open = ref(false)
const index = computed(() => Math.max(0, props.chapters.findIndex((c) => c.key === props.current)))
const currentTitle = computed(() => props.chapters[index.value]?.title ?? '')

function go(key: string) {
  open.value = false
  emit('go', key)
}
</script>

<template>
  <nav class="nav" :aria-label="resultTexts.contents">
    <button class="nav__bar" type="button" :aria-expanded="open" aria-controls="chapter-list" @click="open = !open">
      <span class="nav__count">{{ resultTexts.chapterOf(index + 1, chapters.length) }}</span>
      <span class="nav__current">{{ currentTitle }}</span>
      <CosmosIcon class="nav__icon" name="arrow-right" />
    </button>
    <ol id="chapter-list" class="nav__list" :class="{ 'is-open': open }">
      <li v-for="c in chapters" :key="c.key">
        <a class="nav__link" :class="{ 'is-current': c.key === current }" :href="`#chapter-${c.key}`" :aria-current="c.key === current ? 'location' : undefined" @click.prevent="go(c.key)">
          {{ c.title }}
        </a>
      </li>
    </ol>
  </nav>
</template>

<style scoped>
.nav {
  position: sticky;
  top: 0;
  z-index: 2;
}

.nav__bar {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 52px;
  margin: 0;
  padding: 0;
  border: 0;
  border-bottom: 1px solid var(--cosmos-line);
  background: var(--cosmos-bg);
  color: var(--cosmos-text);
  font: inherit;
  font-size: 14px;
  text-align: left;
  cursor: pointer;
  backdrop-filter: blur(6px);
}

.nav__count {
  flex: none;
  color: var(--cosmos-faint);
  font-variant-numeric: tabular-nums;
}

.nav__current {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  font-family: var(--cosmos-font-serif);
  font-size: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav__icon {
  flex: none;
  font-size: 16px;
  transform: rotate(90deg);
  transition: transform var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.nav__bar[aria-expanded="true"] .nav__icon {
  transform: rotate(-90deg);
}

.nav__list {
  display: none;
  margin: 0;
  padding: 8px 0 12px;
  border-bottom: 1px solid var(--cosmos-line);
  background: var(--cosmos-bg);
  list-style: none;
}

.nav__list.is-open {
  display: block;
}

.nav__link {
  display: flex;
  align-items: center;
  min-height: var(--cosmos-target-min);
  color: var(--cosmos-muted);
  font-size: 15px;
  text-decoration: none;
  transition: color var(--cosmos-dur-micro) var(--cosmos-ease-out);
}

.nav__link.is-current {
  color: var(--cosmos-gold-light);
}

@media (hover: hover) and (pointer: fine) {
  .nav__link:hover {
    color: var(--cosmos-text);
  }
}

/* Wide: the list is the rail; the line is not needed. */
@media (min-width: 1100px) {
  .nav {
    top: 96px;
  }

  .nav__bar {
    display: none;
  }

  .nav__list {
    display: block;
    padding: 0;
    border: 0;
    background: none;
  }

  .nav__link {
    position: relative;
    min-height: 36px;
    padding-left: 18px;
    font-size: 14px;
  }

  .nav__link::before {
    position: absolute;
    top: 50%;
    left: 0;
    width: 8px;
    height: 1px;
    background: currentColor;
    opacity: .4;
    content: "";
    transition: width var(--cosmos-dur-micro) var(--cosmos-ease-out), opacity var(--cosmos-dur-micro) var(--cosmos-ease-out);
  }

  .nav__link.is-current::before {
    width: 12px;
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .nav__icon,
  .nav__link::before {
    transition: none;
  }
}
</style>
