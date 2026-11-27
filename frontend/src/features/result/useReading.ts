import { onBeforeUnmount, readonly, ref, shallowRef, watch, type Ref } from 'vue'

import { retryDelay } from '@/features/creation/orderStatus'

import { readReading, type Reading, type ReadingResult } from './reading'

type Reader = (id: string, signal: AbortSignal) => Promise<ReadingResult>

/** A `reading_ready` order whose text answers 409: the two reads crossed; look again soon. */
const NOT_READY_DELAY = 5000

/**
 * The accepted text of an order (SCR-07 §0.2): read once as soon as the order
 * says `reading_ready`, then kept in memory — it never changes. Network and
 * server errors retry on the SCR-06 backoff; 401/404 stop, the order poll
 * shows them.
 */
export function useReading(id: Ref<string>, ready: Ref<boolean>, read: Reader = readReading) {
  const reading = shallowRef<Reading | null>(null)
  const state = ref<'idle' | 'loading' | 'failed'>('idle')

  let failures = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let controller: AbortController | null = null
  let stopped = false

  function schedule(delay: number) {
    clearTimeout(timer)
    timer = setTimeout(() => void load(), delay)
  }

  async function load(): Promise<void> {
    if (stopped || reading.value || !ready.value || controller) return
    clearTimeout(timer)
    const current = new AbortController()
    controller = current
    state.value = state.value === 'failed' ? 'failed' : 'loading'
    const result = await read(id.value, current.signal)
    controller = null
    if (current.signal.aborted) return
    switch (result.kind) {
      case 'reading':
        reading.value = result.reading
        state.value = 'idle'
        failures = 0
        return
      case 'not_ready':
        schedule(NOT_READY_DELAY)
        return
      case 'rate_limited':
        schedule((result.retryAfter ?? 10) * 1000)
        return
      case 'unauthenticated':
      case 'not_found':
        state.value = 'idle'
        stopped = true
        return
      case 'failed':
        failures += 1
        state.value = 'failed'
        schedule(retryDelay(failures))
    }
  }

  /** The visitor's own retry: a free read, never a generation. */
  function retry() {
    failures = 0
    void load()
  }

  watch(
    id,
    () => {
      controller?.abort()
      controller = null
      clearTimeout(timer)
      reading.value = null
      state.value = 'idle'
      failures = 0
      stopped = false
      void load()
    },
    { immediate: true },
  )

  watch(ready, (now) => {
    if (now) void load()
  })

  onBeforeUnmount(() => {
    stopped = true
    clearTimeout(timer)
    controller?.abort()
  })

  return { reading, state: readonly(state), retry }
}
