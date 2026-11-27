import { createApiClient, type ApiClient } from '@/api/client'
import { isProblemBody } from '@/api/problem'
import type { components } from '@/api/schema'
import { parseRetryAfter } from '@/features/access/access'

// Reading the accepted text and the result files of an order (SCR-07 §0.2).
// Every request here is a free read of stored material: nothing starts,
// resumes or repeats a paid operation.

export type Reading = components['schemas']['Reading']
export type ReadingSection = components['schemas']['ReadingSection']
export type FileKind = components['schemas']['OrderFileKind']

export type ReadingResult =
  | { kind: 'reading'; reading: Reading }
  | { kind: 'not_ready' }
  | { kind: 'unauthenticated' }
  | { kind: 'not_found' }
  | { kind: 'rate_limited'; retryAfter: number | null }
  | { kind: 'failed' }

/** GET /api/v1/orders/{id}/reading. The text never changes once accepted, so it is read once and kept in memory. */
export async function readReading(id: string, signal: AbortSignal, client: ApiClient = createApiClient()): Promise<ReadingResult> {
  let result
  try {
    result = await client.GET('/api/v1/orders/{id}/reading', { params: { path: { id }, header: {} }, signal, cache: 'no-store' })
  } catch {
    return { kind: 'failed' }
  }
  const { data, error, response } = result
  if (data) return { kind: 'reading', reading: data }
  const code = isProblemBody(error) ? error.code : null
  if (response.status === 401 || code === 'unauthenticated') return { kind: 'unauthenticated' }
  if (response.status === 404 || code === 'not_found') return { kind: 'not_found' }
  if (response.status === 409 || code === 'reading_not_ready') return { kind: 'not_ready' }
  if (response.status === 429) return { kind: 'rate_limited', retryAfter: parseRetryAfter(response.headers.get('retry-after')) }
  return { kind: 'failed' }
}

/** Paragraphs of a plain-text chapter: separated by an empty line, never parsed as markup (contract `Reading`). */
export function paragraphs(text: string): string[] {
  return text
    .split(/\n\s*\n/)
    .map((p) => p.replace(/\s*\n\s*/g, ' ').trim())
    .filter(Boolean)
}

export function fileUrl(id: string, kind: FileKind): string {
  return `/api/v1/orders/${encodeURIComponent(id)}/files/${kind}`
}

export type FileResult =
  | { kind: 'file'; blob: Blob; filename: string | null }
  | { kind: 'not_ready' }
  | { kind: 'unauthenticated' }
  | { kind: 'not_found' }
  | { kind: 'rate_limited'; retryAfter: number | null }
  | { kind: 'failed' }

/** The server names the file (contract): `filename*=UTF-8''…` first, plain `filename=` otherwise. */
export function filenameOf(header: string | null): string | null {
  if (!header) return null
  const extended = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(header)
  if (extended?.[1]) {
    try {
      return decodeURIComponent(extended[1].trim())
    } catch {
      return null
    }
  }
  const plain = /filename\s*=\s*"?([^";]+)"?/i.exec(header)
  return plain?.[1]?.trim() ?? null
}

/** GET /api/v1/orders/{id}/files/{kind} as a blob; the caller saves it. */
export async function readFile(id: string, kind: FileKind, client: ApiClient = createApiClient()): Promise<FileResult> {
  let result
  try {
    result = await client.GET('/api/v1/orders/{id}/files/{kind}', { params: { path: { id, kind } }, parseAs: 'blob', cache: 'no-store' })
  } catch {
    return { kind: 'failed' }
  }
  const { data, error, response } = result
  // Not `instanceof Blob`: the fetch of the test runtime makes blobs of another realm.
  if (response.ok && data) return { kind: 'file', blob: data, filename: filenameOf(response.headers.get('content-disposition')) }
  const code = isProblemBody(error) ? error.code : null
  if (response.status === 401 || code === 'unauthenticated') return { kind: 'unauthenticated' }
  if (response.status === 404 || code === 'not_found') return { kind: 'not_found' }
  if (response.status === 409 || code === 'files_not_ready') return { kind: 'not_ready' }
  if (response.status === 429) return { kind: 'rate_limited', retryAfter: parseRetryAfter(response.headers.get('retry-after')) }
  return { kind: 'failed' }
}

/** Hands a blob to the browser as a download under the server's name. */
export function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.rel = 'noopener'
  document.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => { URL.revokeObjectURL(url); }, 30_000)
}
