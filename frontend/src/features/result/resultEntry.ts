/**
 * How the visitor arrived at the result (SCR-07 §0.5). It decides only the
 * length of the opening; the page itself is the same in every case.
 *
 * - `fromCreation`: straight from the scene of this order (M08);
 * - `direct`: a link, a bookmark, or SCR-06 replaced itself (Р-D4);
 * - `return`: this order's result was already shown in this session (M09);
 * - `reduced`: reduced motion or paused motion.
 */
export type ResultEntry = 'fromCreation' | 'direct' | 'return' | 'reduced'

export interface EntryInput {
  id: string
  /** `history.state.back` of Vue Router: the path of the previous entry, or null. */
  back: unknown
  seen: boolean
  reduced: boolean
}

export function entryKind({ id, back, seen, reduced }: EntryInput): ResultEntry {
  if (reduced) return 'reduced'
  if (seen) return 'return'
  if (typeof back === 'string' && back.split(/[?#]/)[0] === `/orders/${id}/creating`) return 'fromCreation'
  return 'direct'
}

/** Only ids and chapter keys are stored: the id is already in the URL, nothing personal goes to storage. */
const SEEN_PREFIX = 'lk.result.seen.'
const CHAPTER_PREFIX = 'lk.result.chapter.'

function get(key: string): string | null {
  try {
    return sessionStorage.getItem(key)
  } catch {
    return null
  }
}

function set(key: string, value: string): void {
  try {
    sessionStorage.setItem(key, value)
  } catch {
    // Private mode without storage: the next visit opens like a direct one.
  }
}

export const wasShown = (id: string): boolean => get(SEEN_PREFIX + id) === '1'
export const markShown = (id: string): void => { set(SEEN_PREFIX + id, '1'); }
export const lastChapter = (id: string): string | null => get(CHAPTER_PREFIX + id)
export const rememberChapter = (id: string, key: string): void => { set(CHAPTER_PREFIX + id, key); }
