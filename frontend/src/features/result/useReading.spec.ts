import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, ref, type Ref } from 'vue'

import { syntheticReading } from '@/mocks/readingFixture'

import type { ReadingResult } from './reading'
import { useReading } from './useReading'

function mount(read: (id: string, signal: AbortSignal) => Promise<ReadingResult>, ready: Ref<boolean> = ref(true)) {
  let state!: ReturnType<typeof useReading>
  const app = createApp({
    setup() {
      state = useReading(ref('o1'), ready, read)
      return () => null
    },
  })
  app.mount(document.createElement('div'))
  return { state, unmount: () => { app.unmount(); } }
}

const text: ReadingResult = { kind: 'reading', reading: syntheticReading() }

describe('useReading', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('does not ask for the text before the order says reading_ready, then reads it once', async () => {
    const ready = ref(false)
    const read = vi.fn(() => Promise.resolve(text))
    const { state, unmount } = mount(read, ready)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(read).not.toHaveBeenCalled()

    ready.value = true
    await vi.advanceTimersByTimeAsync(0)
    expect(state.reading.value?.sections).toHaveLength(8)

    await vi.advanceTimersByTimeAsync(120_000)
    expect(read).toHaveBeenCalledTimes(1)
    unmount()
  })

  it('looks again after 5 s when the two reads crossed (409 with reading_ready)', async () => {
    const answers: ReadingResult[] = [{ kind: 'not_ready' }, text]
    const read = vi.fn(() => Promise.resolve(answers.shift() ?? text))
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(0)
    expect(state.reading.value).toBeNull()
    await vi.advanceTimersByTimeAsync(5000)
    expect(state.reading.value).not.toBeNull()
    unmount()
  })

  it('backs off on failures, says so, and lets the visitor retry at once', async () => {
    const read = vi.fn(() => Promise.resolve<ReadingResult>({ kind: 'failed' }))
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(0)
    expect(state.state.value).toBe('failed')
    await vi.advanceTimersByTimeAsync(4999)
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(read).toHaveBeenCalledTimes(2)

    read.mockResolvedValueOnce(text)
    state.retry()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.reading.value).not.toBeNull()
    expect(state.state.value).toBe('idle')
    unmount()
  })

  it('waits for Retry-After on 429', async () => {
    const answers: ReadingResult[] = [{ kind: 'rate_limited', retryAfter: 30 }, text]
    const read = vi.fn(() => Promise.resolve(answers.shift() ?? text))
    const { state, unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(29_000)
    expect(state.reading.value).toBeNull()
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.reading.value).not.toBeNull()
    unmount()
  })

  it('stops on 401 and 404: the order poll shows them', async () => {
    const read = vi.fn(() => Promise.resolve<ReadingResult>({ kind: 'not_found' }))
    const { unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(300_000)
    expect(read).toHaveBeenCalledTimes(1)
    unmount()
  })

  it('stops reading when the page goes away', async () => {
    const read = vi.fn(() => Promise.resolve<ReadingResult>({ kind: 'failed' }))
    const { unmount } = mount(read)
    await vi.advanceTimersByTimeAsync(0)
    unmount()
    await vi.advanceTimersByTimeAsync(300_000)
    expect(read).toHaveBeenCalledTimes(1)
  })
})
