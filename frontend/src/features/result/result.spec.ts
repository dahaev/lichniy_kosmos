import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { syntheticCodes } from '@/mocks/access'
import { chartFixture } from '@/mocks/chartFixtures'
import { accessMock, orderReadsMock } from '@/mocks/handlers'
import { states, type OrderState } from '@/mocks/orderStates'
import type { Order, ServerPhase } from '@/features/creation/orderStatus'

import { filenameOf, paragraphs, readFile, readReading } from './reading'
import { birthLine, fileRows, isActive, readingPlaceholder, statusLine } from './result'
import { entryKind, lastChapter, markShown, rememberChapter, wasShown } from './resultEntry'

function order(overrides: Partial<Order> = {}): Order {
  return {
    id: 'o1',
    status: 'ready',
    created_at: '2026-11-27T08:00:00Z',
    profile: { name: 'Анна', birth_date: '1990-03-12', place: { name: 'Казань', country: 'Россия' }, time: { kind: 'known', value: '14:30', accuracy_minutes: 0 } },
    chart: chartFixture('known'),
    generation: { reading_ready: true, illustration_ready: true, can_resume: false },
    files: { txt: 'available', png: 'available', pdf: 'available' },
    ...overrides,
  }
}

const PHASES: (ServerPhase | 'loading')[] = ['loading', 'calculated', 'queued', 'writing', 'illustrating', 'ready', 'failed_retryable', 'needs_review:paused', 'needs_review:review']

describe('result copy', () => {
  it('writes the birth data as given: exact time, time with its accuracy, or no time', () => {
    expect(birthLine(order())).toBe('12 марта 1990, 14:30, Казань')
    expect(birthLine(order({ profile: { ...order().profile, time: { kind: 'known', value: '14:30', accuracy_minutes: 30 } } }))).toBe('12 марта 1990, около 14:30, ±30 мин, Казань')
    expect(birthLine(order({ profile: { ...order().profile, time: { kind: 'unknown' } } }))).toBe('12 марта 1990, время не указано, Казань')
  })

  it.each(PHASES)('has no percentages, countdowns or «почти готово» in %s', (phase) => {
    const line = `${statusLine(phase, order()) ?? ''} ${readingPlaceholder(phase)}`
    expect(line).not.toMatch(/%|почти|осталось|сек/i)
  })

  it('says nothing when everything is there, and names the support reference under review', () => {
    expect(statusLine('ready', order())).toBeNull()
    const review = order({ status: 'needs_review', generation: { reading_ready: true, illustration_ready: false, can_resume: false, stop_reason: 'review', support_reference: 'REV-TEST-0001' } })
    expect(statusLine('needs_review:review', review)).toContain('REV-TEST-0001')
  })

  it('tells a stop with the text from a stop without it', () => {
    const withText = statusLine('failed_retryable', order({ status: 'failed_retryable' }))
    const withoutText = statusLine('failed_retryable', order({ status: 'failed_retryable', generation: { reading_ready: false, illustration_ready: false, can_resume: false } }))
    expect(withText).toContain('текст сохранены')
    expect(withoutText).toContain('текста пока нет')
  })

  it('keeps polling phases apart from final ones', () => {
    expect(PHASES.filter(isActive)).toEqual(['queued', 'writing', 'illustrating', 'needs_review:paused'])
  })

  it('lists PDF, PNG and TXT with what each state means', () => {
    const rows = fileRows(order({ files: { txt: 'available', png: 'pending', pdf: 'unavailable' } }))
    expect(rows.map((r) => [r.kind, r.state])).toEqual([
      ['pdf', 'Сейчас недоступен'],
      ['png', 'Появится сам'],
      ['txt', 'Готов'],
    ])
  })
})

describe('reading helpers', () => {
  it('splits plain text into paragraphs on empty lines and never keeps markup meaning', () => {
    expect(paragraphs('Один.\nещё строка\n\n  Два.  \n\n\n<b>Три</b>')).toEqual(['Один. ещё строка', 'Два.', '<b>Три</b>'])
  })

  it('takes the server file name from Content-Disposition', () => {
    expect(filenameOf("attachment; filename*=UTF-8''razbor.pdf")).toBe('razbor.pdf')
    expect(filenameOf("attachment; filename*=UTF-8''%D1%80%D0%B0%D0%B7%D0%B1%D0%BE%D1%80.txt")).toBe('разбор.txt')
    expect(filenameOf('attachment; filename="a.png"')).toBe('a.png')
    expect(filenameOf(null)).toBeNull()
  })
})

describe('entry kind', () => {
  const id = 'o1'

  it('opens from the scene only when the previous entry is the scene of this very order', () => {
    expect(entryKind({ id, back: '/orders/o1/creating', seen: false, reduced: false })).toBe('fromCreation')
    expect(entryKind({ id, back: '/orders/o2/creating', seen: false, reduced: false })).toBe('direct')
    expect(entryKind({ id, back: null, seen: false, reduced: false })).toBe('direct')
  })

  it('prefers reduced motion, then a repeated visit', () => {
    expect(entryKind({ id, back: '/orders/o1/creating', seen: true, reduced: false })).toBe('return')
    expect(entryKind({ id, back: '/orders/o1/creating', seen: true, reduced: true })).toBe('reduced')
  })

  it('remembers only the id and the chapter key', () => {
    sessionStorage.clear()
    expect(wasShown(id)).toBe(false)
    markShown(id)
    rememberChapter(id, 'work')
    expect(wasShown(id)).toBe(true)
    expect(lastChapter(id)).toBe('work')
    expect(Object.values(sessionStorage).every((v) => v === '1' || v === 'work')).toBe(true)
    sessionStorage.clear()
  })
})

describe('reading over MSW', () => {
  const ID = '00000000-0000-4000-8000-0000000f7101'

  function own(state: OrderState = states.ready) {
    accessMock.login({ code: syntheticCodes.available })
    const entitlement = accessMock.sessionEntitlement()
    if (!entitlement) throw new Error('no session')
    accessMock.consume(entitlement.id, ID)
    orderReadsMock.register({ id: ID, entitlementId: entitlement.id, state })
  }

  beforeEach(() => {
    accessMock.reset()
    orderReadsMock.reset()
  })

  afterEach(() => {
    accessMock.reset()
    orderReadsMock.reset()
  })

  it('maps the outcomes of GET reading', async () => {
    const signal = new AbortController().signal
    expect((await readReading(ID, signal)).kind).toBe('unauthenticated')
    own(states.writing)
    expect((await readReading(ID, signal)).kind).toBe('not_ready')
    expect((await readReading('00000000-0000-4000-8000-0000000f7999', signal)).kind).toBe('not_found')
    orderReadsMock.advance(ID, states.illustrating)
    const result = await readReading(ID, signal)
    expect(result.kind === 'reading' && result.reading.sections.length).toBe(8)
  })

  it('maps the outcomes of GET files', async () => {
    own(states.illustrating)
    const txt = await readFile(ID, 'txt')
    expect(txt.kind).toBe('file')
    expect(txt.kind === 'file' && txt.filename).toBe('razbor.txt')
    expect((await readFile(ID, 'pdf')).kind).toBe('not_ready')
  })
})
