<script setup lang="ts">
import { ref, watch } from 'vue'

import type { components } from '@/api/schema'

import { fileUrl } from './reading'
import { resultTexts } from './result'

// The illustration as a plate in the book (SCR-07 Р-E5): its 2:3 place is
// held from the start, so the text never jumps when it arrives. While it is
// drawn or while generation is stopped, the plate says so in words.

const props = defineProps<{ id: string; availability: components['schemas']['FileAvailability'] }>()

const broken = ref(false)
const loaded = ref(false)

watch(
  () => props.availability,
  () => {
    broken.value = false
    loaded.value = false
  },
)
</script>

<template>
  <figure class="plate" :class="`plate--${availability}`">
    <div class="plate__frame">
      <img
        v-if="availability === 'available' && !broken"
        class="plate__image"
        :class="{ 'is-loaded': loaded }"
        :src="fileUrl(id, 'png')"
        :alt="resultTexts.illustrationAlt"
        width="1024"
        height="1536"
        decoding="async"
        @load="loaded = true"
        @error="broken = true"
      />
      <p v-else class="plate__state" role="status">
        {{ broken ? resultTexts.illustrationBroken : availability === 'pending' ? resultTexts.illustrationPending : resultTexts.illustrationUnavailable }}
      </p>
    </div>
    <figcaption class="plate__caption">{{ resultTexts.illustration }}</figcaption>
  </figure>
</template>

<style scoped>
.plate {
  width: min(100%, 26rem);
  margin: 0 auto;
}

.plate__frame {
  position: relative;
  display: grid;
  place-items: center;
  aspect-ratio: 2 / 3;
  overflow: hidden;
  border: 1px solid rgba(227, 201, 148, .22);
  background:
    radial-gradient(ellipse at 50% 38%, rgba(200, 170, 119, .08), transparent 60%),
    var(--cosmos-bg-raised);
}

.plate__image {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0;
  transition: opacity 600ms var(--cosmos-ease-out);
}

.plate__image.is-loaded {
  opacity: 1;
}

.plate__state {
  max-width: 22ch;
  margin: 0;
  padding: 24px;
  color: var(--cosmos-muted);
  font-family: var(--cosmos-font-serif);
  font-size: 20px;
  font-style: italic;
  line-height: 1.4;
  text-align: center;
  text-wrap: balance;
}

.plate__caption {
  margin-top: 12px;
  color: var(--cosmos-faint);
  font-size: 13px;
  letter-spacing: 0.02em;
  text-align: center;
}

@media (prefers-reduced-motion: reduce) {
  .plate__image {
    transition: opacity 200ms linear;
  }
}
</style>
