import { computed, onBeforeUnmount, readonly, ref, shallowRef, watch, type Ref } from 'vue'

import { nextDelay, readOrder, retryDelay, serverPhaseOf, type Order, type ReadResult, type ServerPhase } from './orderStatus'

export type OrderReadError = 'unauthenticated' | 'not_found'

/*
 * SCR-06 → SCR-07 of the same order (M08): the order SCR-06 has just read is
 * handed over in memory, so the result draws its chart in the first frame
 * instead of waiting for a network round trip with an empty sky. It is read
 * again from the server at once; nothing is stored, and a hand-over is taken
 * only once and only for the same id.
 */
let handed: Order | null = null

export function handOrderOver(order: Order): void {
  handed = order
}

function takeHandedOrder(id: string): Order | null {
  const order = handed?.id === id ? handed : null
  handed = null
  return order
}

type Reader = (id: string, etag: string | null, signal: AbortSignal) => Promise<ReadResult>

/**
 * Polls GET /api/v1/orders/{id} on the schedule of SCR-06 §0.4, shared with
 * SCR-07. The server is the only source of truth: the order lives in memory,
 * never in Pinia or storage (a hand-over from SCR-06 is memory too). One
 * request at a time; paused in hidden tabs and read at once on return; stopped on 401/404, `ready` and
 * `failed_retryable`.
 */
export function useOrderStatus(id: Ref<string>, read: Reader = readOrder) {
  const order = shallowRef<Order | null>(null)
  const connection = ref<'ok' | 'retrying'>('ok')
  const error = ref<OrderReadError | null>(null)
  const serverPhase = computed<ServerPhase | 'loading'>(() => (order.value ? serverPhaseOf(order.value) : 'loading'))

  let etag: string | null = null
  let unchanged = 0
  let failures = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let controller: AbortController | null = null
  let inFlight = false
  let stopped = false

  function schedule(delay: number | null) {
    clearTimeout(timer)
    timer = undefined
    if (delay === null || stopped || document.hidden) return
    timer = setTimeout(() => void refresh(), delay)
  }

  function delayAfterSuccess(): number | null {
    return order.value ? nextDelay(serverPhaseOf(order.value), unchanged) : null
  }

  async function refresh(): Promise<void> {
    if (inFlight || stopped) return
    clearTimeout(timer)
    inFlight = true
    const current = new AbortController()
    controller = current
    const result = await read(id.value, etag, current.signal)
    inFlight = false
    if (current.signal.aborted) return
    switch (result.kind) {
      case 'order': {
        const changed = !order.value || serverPhaseOf(order.value) !== serverPhaseOf(result.order) || order.value.generation.reading_ready !== result.order.generation.reading_ready
        order.value = result.order
        etag = result.etag
        unchanged = changed ? 0 : unchanged + 1
        failures = 0
        connection.value = 'ok'
        schedule(delayAfterSuccess())
        return
      }
      case 'unchanged':
        unchanged += 1
        failures = 0
        connection.value = 'ok'
        schedule(delayAfterSuccess())
        return
      case 'unauthenticated':
      case 'not_found':
        error.value = result.kind
        stopped = true
        return
      case 'rate_limited':
        // A short pause needs no message (§0.4).
        schedule((result.retryAfter ?? 10) * 1000)
        return
      case 'failed':
        failures += 1
        connection.value = 'retrying'
        schedule(retryDelay(failures))
    }
  }

  function onVisibility() {
    if (document.hidden) {
      clearTimeout(timer)
      timer = undefined
      return
    }
    // Back in the tab: read at once unless polling has ended for good.
    const phase = order.value ? serverPhaseOf(order.value) : null
    if (!phase || nextDelay(phase, 0) !== null || connection.value === 'retrying') void refresh()
  }

  document.addEventListener('visibilitychange', onVisibility)

  watch(
    id,
    () => {
      controller?.abort()
      inFlight = false
      order.value = takeHandedOrder(id.value)
      etag = null
      unchanged = 0
      failures = 0
      error.value = null
      stopped = false
      void refresh()
    },
    { immediate: true },
  )

  onBeforeUnmount(() => {
    stopped = true
    clearTimeout(timer)
    controller?.abort()
    document.removeEventListener('visibilitychange', onVisibility)
  })

  return { order: computed(() => order.value), serverPhase, connection: readonly(connection), error: readonly(error), refresh }
}
