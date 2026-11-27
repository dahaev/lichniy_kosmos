<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'

import { paragraphs, type Reading } from './reading'
import { resultTexts } from './result'

// The long read (SCR-07 §0.3): eight chapters in one column, the first
// paragraph of each set larger as its opening, a slot for the illustration
// after the second chapter, the questions at the end. Plain text only: the
// contract forbids markup, so nothing here is rendered as HTML.

const props = defineProps<{ reading: Reading }>()
const emit = defineEmits<{ current: [key: string] }>()

const chapters = computed(() => props.reading.sections.map((s) => ({ key: s.key, title: s.title, paragraphs: paragraphs(s.text) })))

const root = useTemplateRef<HTMLElement>('root')
let observer: IntersectionObserver | null = null
/**
 * The current chapter is the last one whose top has passed the line at 40% of
 * the viewport. The observer only says when a chapter crosses it; the answer
 * is read from the layout, so a short gap between chapters cannot keep the
 * previous one current.
 */
function observe() {
  observer?.disconnect()
  const el = root.value
  if (!el || typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver(
    () => {
      const line = window.innerHeight * 0.4
      let current: string | null = null
      for (const section of el.querySelectorAll<HTMLElement>('[data-chapter]')) {
        if (current !== null && section.getBoundingClientRect().top > line) break
        current = section.dataset.chapter ?? current
      }
      if (current) emit('current', current)
    },
    { rootMargin: '0px 0px -60% 0px' },
  )
  for (const section of el.querySelectorAll('[data-chapter]')) observer.observe(section)
}

onMounted(observe)
watch(chapters, () => { queueMicrotask(observe); })
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div ref="root" class="chapters">
    <template v-for="(chapter, i) in chapters" :key="chapter.key">
      <section :id="`chapter-${chapter.key}`" class="chapter" :data-chapter="chapter.key" :aria-labelledby="`chapter-title-${chapter.key}`">
        <h3 :id="`chapter-title-${chapter.key}`" class="chapter__title" tabindex="-1">{{ chapter.title }}</h3>
        <p v-for="(p, k) in chapter.paragraphs" :key="k" class="chapter__p" :class="{ 'chapter__p--open': k === 0 }">{{ p }}</p>
      </section>
      <slot v-if="i === 1" name="plate" />
    </template>

    <section class="questions" aria-labelledby="reading-questions">
      <h3 id="reading-questions" class="questions__title">{{ resultTexts.questions }}</h3>
      <ol class="questions__list">
        <li v-for="(q, k) in reading.questions" :key="k" class="questions__item">{{ q }}</li>
      </ol>
    </section>
  </div>
</template>

<style scoped>
.chapters {
  max-width: 40rem;
}

.chapter + .chapter,
.chapter + :slotted(*),
:slotted(*) + .chapter {
  margin-top: clamp(64px, 9vw, 112px);
}

.chapter {
  scroll-margin-top: 96px;
}

.chapter__title {
  margin: 0 0 28px;
  color: var(--cosmos-text);
  font-family: var(--cosmos-font-serif);
  font-size: clamp(36px, 4.4vw, 52px);
  font-weight: 400;
  letter-spacing: -0.01em;
  line-height: 1.05;
  text-wrap: balance;
}

.chapter__title:focus {
  outline: none;
}

.chapter__p {
  max-width: 64ch;
  margin: 0;
  color: #d9d5cc;
  font-size: 18px;
  line-height: 1.75;
  hyphens: auto;
  text-wrap: pretty;
}

.chapter__p + .chapter__p {
  margin-top: 1.1em;
}

.chapter__p--open {
  color: var(--cosmos-text);
  font-family: var(--cosmos-font-serif);
  font-size: 24px;
  line-height: 1.5;
}

.questions {
  margin-top: clamp(72px, 10vw, 128px);
  padding-top: 36px;
  border-top: 1px solid var(--cosmos-line);
}

.questions__title {
  margin: 0;
  color: var(--cosmos-gold-pale);
  font-family: var(--cosmos-font-serif);
  font-size: 30px;
  font-style: italic;
  font-weight: 400;
}

.questions__list {
  display: grid;
  gap: 18px;
  margin: 28px 0 0;
  padding: 0 0 0 1.4em;
  color: var(--cosmos-text);
  font-family: var(--cosmos-font-serif);
  font-size: 23px;
  line-height: 1.4;
}

.questions__item::marker {
  color: var(--cosmos-gold);
  font-family: var(--cosmos-font-sans);
  font-size: 14px;
}

@media (max-width: 599px) {
  .chapter__p {
    font-size: 17px;
    line-height: 1.7;
  }

  .chapter__p--open {
    font-size: 21px;
  }

  .questions__list {
    font-size: 20px;
  }
}
</style>
