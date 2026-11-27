import { describe, expect, it } from 'vitest'

import type { ApiClient } from '@/api/client'
import { chartFixture } from '@/mocks/chartFixtures'

import { creationTexts, primaryAction, profileLine, statusText } from './creation'
import { nextDelay, readOrder, retryDelay, serverPhaseOf, type Order } from './orderStatus'

function order(status: Order['status'], generation: Partial<Order['generation']> = {}): Order {
  return {
    id: '00000000-0000-4000-8000-0000000d0001',
    status,
    created_at: '2026-11-27T08:00:00Z',
    profile: {
      name: 'Анна',
      birth_date: '1990-06-12',
      place: { name: 'Москва', country: 'RU' },
      time: { kind: 'known', value: '14:30' },
    },
    chart: chartFixture('known'),
    generation: { reading_ready: false, illustration_ready: false, can_resume: false, ...generation },
    files: {},
  } as Order
}

/** A client whose GET answers with the given status, body and headers. */
function client(status: number, body: unknown, headers: Record<string, string> = {}): ApiClient {
  return {
    GET: () => {
      const response = new Response(status === 304 ? null : JSON.stringify(body), { status, headers })
      const ok = status >= 200 && status < 300
      return Promise.resolve(ok ? { data: body, response } : { error: status === 304 ? '' : body, response })
    },
  } as unknown as ApiClient
}

const signal = new AbortController().signal
const problem = (status: number, code: string) => ({ type: 'about:blank', title: code, status, code })

describe('readOrder', () => {
  it('returns the order with its ETag', async () => {
    const o = order('writing')
    expect(await readOrder(o.id, null, signal, client(200, o, { etag: '"v1"' }))).toEqual({ kind: 'order', order: o, etag: '"v1"' })
  })

  it('treats 304 as unchanged before looking at the body', async () => {
    expect(await readOrder('x', '"v1"', signal, client(304, null))).toEqual({ kind: 'unchanged' })
  })

  it('maps 401, 404 and 429 with Retry-After', async () => {
    expect(await readOrder('x', null, signal, client(401, problem(401, 'unauthenticated')))).toEqual({ kind: 'unauthenticated' })
    expect(await readOrder('x', null, signal, client(404, problem(404, 'not_found')))).toEqual({ kind: 'not_found' })
    expect(await readOrder('x', null, signal, client(429, problem(429, 'rate_limited'), { 'retry-after': '7' }))).toEqual({ kind: 'rate_limited', retryAfter: 7 })
  })

  it('reports anything else as a failed read, never as a stop', async () => {
    expect(await readOrder('x', null, signal, client(503, 'oops'))).toEqual({ kind: 'failed' })
    const broken = { GET: () => Promise.reject(new TypeError('offline')) } as unknown as ApiClient
    expect(await readOrder('x', null, signal, broken)).toEqual({ kind: 'failed' })
  })
})

describe('polling schedule (SCR-06 §0.4)', () => {
  it('slows active generation 2 → 5 → 10 s as answers stay the same', () => {
    expect([0, 1, 2, 3, 9].map((n) => nextDelay('writing', n))).toEqual([2000, 5000, 10000, 10000, 10000])
  })

  it('reads a paused generation every 30 s and a review every 2 min', () => {
    expect(nextDelay('needs_review:paused', 0)).toBe(30000)
    expect(nextDelay('needs_review:review', 5)).toBe(120000)
  })

  it('stops on final states', () => {
    expect(nextDelay('ready', 0)).toBeNull()
    expect(nextDelay('failed_retryable', 0)).toBeNull()
    expect(nextDelay('calculated', 0)).toBeNull()
  })

  it('backs off errors 5 → 10 → 30 s', () => {
    expect([1, 2, 3, 8].map(retryDelay)).toEqual([5000, 10000, 30000, 30000])
  })

  it('splits needs_review by its reason', () => {
    expect(serverPhaseOf(order('needs_review', { stop_reason: 'review' }))).toBe('needs_review:review')
    expect(serverPhaseOf(order('needs_review', { stop_reason: 'paused' }))).toBe('needs_review:paused')
  })
})

describe('creation copy', () => {
  it('names real stages only, without percentages or promises', () => {
    const phases = ['loading', 'queued', 'writing', 'illustrating', 'ready', 'failed_retryable', 'needs_review:paused', 'needs_review:review', 'calculated'] as const
    for (const phase of phases) {
      const text = statusText(phase, order('writing'))
      expect(text).not.toMatch(/%|почти|секунд|минут/i)
    }
  })

  it('offers the text as soon as it is accepted, and the result when ready', () => {
    expect(primaryAction('writing', order('writing'))).toBeNull()
    expect(primaryAction('illustrating', order('illustrating', { reading_ready: true }))).toEqual({ kind: 'read', label: creationTexts.read })
    expect(primaryAction('ready', order('ready', { reading_ready: true }))).toEqual({ kind: 'open', label: creationTexts.open })
    expect(primaryAction('needs_review:review', order('needs_review', { stop_reason: 'review' }))?.kind).toBe('support')
  })

  it('shows the support reference when there is one', () => {
    expect(statusText('needs_review:review', order('needs_review', { stop_reason: 'review', support_reference: 'REV-TEST-1' }))).toContain('REV-TEST-1')
  })

  it('writes whose sky this is from the minimal profile', () => {
    expect(profileLine(order('writing'))).toBe('Анна, 12 июня 1990, 14:30, Москва')
    const unknown = order('writing')
    unknown.profile.time = { kind: 'unknown' }
    expect(profileLine(unknown)).toBe('Анна, 12 июня 1990, время неизвестно, Москва')
  })
})
