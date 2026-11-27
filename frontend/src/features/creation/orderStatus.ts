import { createApiClient, type ApiClient } from '@/api/client'
import { isProblemBody } from '@/api/problem'
import type { components } from '@/api/schema'
import { parseRetryAfter } from '@/features/access/access'

// Reading an order (SCR-06 §0.4): one request, its outcome, and the polling
// schedule as pure functions. The composable in useOrderStatus.ts adds the
// timers. Nothing here starts, resumes or repeats a paid operation.

export type Order = components['schemas']['Order']
export type OrderStatus = components['schemas']['OrderStatus']

/** Server state as the screen reads it: the status, with `needs_review` split by its reason (Р-D16). */
export type ServerPhase = Exclude<OrderStatus, 'needs_review'> | 'needs_review:paused' | 'needs_review:review'

export function serverPhaseOf(order: Order): ServerPhase {
  if (order.status !== 'needs_review') return order.status
  return order.generation.stop_reason === 'review' ? 'needs_review:review' : 'needs_review:paused'
}

export type ReadResult =
  | { kind: 'order'; order: Order; etag: string | null }
  | { kind: 'unchanged' }
  | { kind: 'unauthenticated' }
  | { kind: 'not_found' }
  | { kind: 'rate_limited'; retryAfter: number | null }
  | { kind: 'failed' }

/** GET /api/v1/orders/{id} with the last ETag; `304` keeps the order the screen already has. */
export async function readOrder(id: string, etag: string | null, signal: AbortSignal, client: ApiClient = createApiClient()): Promise<ReadResult> {
  let result
  try {
    result = await client.GET('/api/v1/orders/{id}', {
      params: { path: { id }, header: etag ? { 'If-None-Match': etag } : {} },
      signal,
      cache: 'no-store',
    })
  } catch {
    return { kind: 'failed' }
  }
  const { data, error, response } = result
  if (response.status === 304) return { kind: 'unchanged' }
  if (data) return { kind: 'order', order: data, etag: response.headers.get('etag') }
  const code = isProblemBody(error) ? error.code : null
  if (response.status === 401 || code === 'unauthenticated') return { kind: 'unauthenticated' }
  if (response.status === 404 || code === 'not_found') return { kind: 'not_found' }
  if (response.status === 429) return { kind: 'rate_limited', retryAfter: parseRetryAfter(response.headers.get('retry-after')) }
  return { kind: 'failed' }
}

/** Active generation: 2 → 5 → 10 s, growing with every unchanged answer (§0.4). */
const ACTIVE_STEPS = [2000, 5000, 10000] as const
/** Network and server errors: 5 → 10 → 30 s. */
const RETRY_STEPS = [5000, 10000, 30000] as const

/** Milliseconds until the next read, or `null` to stop polling. */
export function nextDelay(phase: ServerPhase, unchanged: number): number | null {
  switch (phase) {
    case 'queued':
    case 'writing':
    case 'illustrating':
      return ACTIVE_STEPS[Math.min(unchanged, ACTIVE_STEPS.length - 1)] as number
    case 'needs_review:paused':
      return 30000
    case 'needs_review:review':
      return 120000
    case 'ready':
    case 'failed_retryable':
    case 'calculated':
      return null
  }
}

export function retryDelay(failures: number): number {
  return RETRY_STEPS[Math.min(Math.max(failures - 1, 0), RETRY_STEPS.length - 1)] as number
}

/** `lk.creation.seen.<id>`: the only thing SCR-06 stores (§0.3); the id is already in the URL. */
const SEEN_PREFIX = 'lk.creation.seen.'

export function wasSeen(id: string): boolean {
  try {
    return sessionStorage.getItem(SEEN_PREFIX + id) === '1'
  } catch {
    return false
  }
}

export function markSeen(id: string): void {
  try {
    sessionStorage.setItem(SEEN_PREFIX + id, '1')
  } catch {
    // Private mode without storage: the next visit plays the choreography again.
  }
}
