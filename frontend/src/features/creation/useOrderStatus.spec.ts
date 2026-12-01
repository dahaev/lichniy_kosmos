import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, ref } from 'vue'

import { chartFixture } from '@/mocks/chartFixtures'

import type { Order, ReadResult } from './orderStatus'
import { handOrderOver, useOrderStatus } from './useOrderStatus'

function order(status: Order['status']): Order {
  return {
    id: 'o1',
    status,
    created_at: '2026-11-27T08:00:00Z',
    profile: { name: 'Анна', birth_date: '1990-06-12', place: { name: 'Москва', country: 'RU' }, time: { kind: 'known', value: '14:30' } },
    chart: chartFixture('known'),
    generation: { reading_ready: status === 'ready', illustration_ready: status === 'ready', can_resume: false },
    files: {},
  } as Order
}

/** Mounts the composable in a throwaway app so its lifecycle hooks run. */
function mount(read: (id: string, etag: string | null, signal: AbortSignal) => Promise<ReadResult>) {
  let state!: ReturnType<typeof useOrderStatus>
  const app = createApp({
    setup() {
      state = useOrderStatus(ref('o1'), read)
      return () => null
    },
  })
  app.mount(document.createElement('div'))
  return {
    state,
    unmount: () => {
      app.unmount()
    },
  }
}

describe('useOrderStatus', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('reads at once, then on the active schedule with the last ETag', async () => {
    const calls: (string | null)[] = []
    const read = vi.fn((_id: string, etag: string | null) => {
      calls.push(etag)
      return Promise.resolve<ReadResult>(calls.length === 1 ? { kind: 'order', order: order('writing'), etag: '"v1"' } : { kind: 'unchanged' })
    })
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(0)
    expect(state.serverPhase.value).toBe('writing')
    await vi.advanceTimersByTimeAsync(2000)
    await vi.advanceTimersByTimeAsync(5000)
    expect(calls).toEqual([null, '"v1"', '"v1"'])
    unmount()
  })

  it('stops reading once the reading is ready', async () => {
    const read = vi.fn(() => Promise.resolve<ReadResult>({ kind: 'order', order: order('ready'), etag: null }))
    const { unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(600_000)
    expect(read).toHaveBeenCalledTimes(1)
    unmount()
  })

  it('stops for good on 404 and exposes the reason', async () => {
    const read = vi.fn(() => Promise.resolve<ReadResult>({ kind: 'not_found' }))
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(600_000)
    expect(read).toHaveBeenCalledTimes(1)
    expect(state.error.value).toBe('not_found')
    unmount()
  })

  it('waits Retry-After on 429 and backs off failures without a second request in flight', async () => {
    const results: ReadResult[] = [{ kind: 'rate_limited', retryAfter: 7 }, { kind: 'failed' }, { kind: 'order', order: order('writing'), etag: null }]
    const read = vi.fn(() => Promise.resolve<ReadResult>(results.shift() ?? { kind: 'unchanged' }))
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(6999)
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(read).toHaveBeenCalledTimes(2)
    expect(state.connection.value).toBe('retrying')
    await vi.advanceTimersByTimeAsync(5000)
    expect(read).toHaveBeenCalledTimes(3)
    expect(state.connection.value).toBe('ok')
    unmount()
  })

  it('does not read after unmount', async () => {
    const read = vi.fn(() => Promise.resolve<ReadResult>({ kind: 'order', order: order('writing'), etag: null }))
    const { unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(0)
    unmount()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(read).toHaveBeenCalledTimes(1)
  })

  it('starts from an order handed over by SCR-06 for the same id, once, and still reads the server', async () => {
    const read = vi.fn(() => Promise.resolve<ReadResult>({ kind: 'order', order: order('ready'), etag: '"b"' }))
    handOrderOver(order('illustrating'))
    const first = mount(read)
    expect(first.state.order.value?.status).toBe('illustrating')
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(0)
    expect(first.state.order.value?.status).toBe('ready')
    first.unmount()

    const second = mount(read)
    expect(second.state.order.value).toBeNull()
    second.unmount()

    handOrderOver({ ...order('writing'), id: 'other' })
    const third = mount(read)
    expect(third.state.order.value).toBeNull()
    third.unmount()
  })
})
