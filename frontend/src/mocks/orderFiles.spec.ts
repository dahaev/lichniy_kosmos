import { PNG } from 'pngjs'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { createApiClient } from '@/api/client'
import { check, declaredStatuses, requiredHeaders, schema } from '@/test/openapi'

import { syntheticCodes } from './access'
import { accessMock, orderReadsMock, ordersMock } from './handlers'
import { ILLUSTRATION_SIZE, readingText, syntheticIllustration, syntheticPdf } from './orderFiles'
import { states, type OrderState } from './orderStates'
import { READING_KEYS, syntheticReading } from './readingFixture'

const FILES_PATH = '/api/v1/orders/{id}/files/{kind}'
const ID = '00000000-0000-4000-8000-0000000f7001'

function ownOrder(state: OrderState): void {
  accessMock.login({ code: syntheticCodes.available })
  const entitlement = accessMock.sessionEntitlement()
  if (!entitlement) throw new Error('no session')
  accessMock.consume(entitlement.id, ID)
  orderReadsMock.register({ id: ID, entitlementId: entitlement.id, state })
}

const getFile = (kind: string, id = ID) => fetch(`${globalThis.location.origin}/api/v1/orders/${id}/files/${kind}`)

beforeEach(() => {
  accessMock.reset()
  ordersMock.reset()
  orderReadsMock.reset()
})

afterEach(() => {
  window.history.replaceState(null, '', '/')
  accessMock.reset()
  orderReadsMock.reset()
})

describe('synthetic reading', () => {
  const reading = syntheticReading()

  it('fits the contract: eight chapters in the fixed order, a summary, five to eight questions', () => {
    expect(check(schema('Reading'), reading)).toEqual([])
    expect(reading.sections.map((s) => s.key)).toEqual(READING_KEYS)
  })

  it('is long enough to lay out a real read and counts its own words', () => {
    expect(reading.word_count).toBeGreaterThan(1200)
    expect(reading.sections.every((s) => s.text.split('\n\n').length >= 4)).toBe(true)
  })

  it('says it is a placeholder in every chapter, the summary and every question', () => {
    expect(reading.sections.every((s) => s.text.includes('синтетический'))).toBe(true)
    expect(reading.summary).toMatch(/синтетическ/i)
    expect(reading.questions.every((q) => q.startsWith('Синтетический'))).toBe(true)
  })
})

describe('synthetic files', () => {
  it('draws a PNG that decodes, in the 2:3 proportion of the illustration', () => {
    const image = PNG.sync.read(Buffer.from(syntheticIllustration()))

    expect(image.width).toBe(ILLUSTRATION_SIZE.width)
    expect(image.height).toBe(ILLUSTRATION_SIZE.height)
    expect(image.height / image.width).toBe(1.5)
  })

  it('writes a PDF with a header, a trailer and a cross-reference table', () => {
    const text = new TextDecoder().decode(syntheticPdf())

    expect(text.startsWith('%PDF-1.4')).toBe(true)
    expect(text).toContain('xref')
    expect(text.trimEnd().endsWith('%%EOF')).toBe(true)
  })

  it('assembles TXT from the summary, the chapters and the questions', () => {
    const reading = syntheticReading()
    const text = readingText(reading)

    expect(text.startsWith(reading.summary)).toBe(true)
    for (const section of reading.sections) expect(text).toContain(section.title)
    expect(text).toContain(reading.questions[0])
  })
})

describe('GET /api/v1/orders/{id}/files/{kind} over MSW', () => {
  it('declares the statuses the stand answers with', () => {
    expect(declaredStatuses(FILES_PATH, 'get')).toEqual(expect.arrayContaining(['200', '401', '404', '409', '429']))
  })

  it.each([
    ['txt', 'text/plain'],
    ['png', 'image/png'],
    ['pdf', 'application/pdf'],
  ])('serves %s of a ready order as an attachment that is never cached', async (kind, type) => {
    ownOrder(states.ready)

    const response = await getFile(kind)

    expect(response.status).toBe(200)
    expect(response.headers.get('content-type')).toContain(type)
    expect(response.headers.get('cache-control')).toBe('private, no-store')
    expect(response.headers.get('content-disposition')).toMatch(/^attachment; filename\*=UTF-8''/)
    for (const name of requiredHeaders(FILES_PATH, 'get', '200')) expect(response.headers.has(name), name).toBe(true)
    expect((await response.arrayBuffer()).byteLength).toBeGreaterThan(0)
  })

  it('serves the text while the illustration is being drawn, and 409 files_not_ready for the rest', async () => {
    ownOrder(states.illustrating)

    expect((await getFile('txt')).status).toBe(200)
    for (const kind of ['png', 'pdf']) {
      const response = await getFile(kind)
      expect(response.status).toBe(409)
      expect(await response.json()).toMatchObject({ code: 'files_not_ready' })
    }
  })

  it('answers 401 without a session and one 404 for a stranger, a bad id and an unknown kind', async () => {
    expect((await getFile('txt')).status).toBe(401)
    ownOrder(states.ready)

    expect((await getFile('txt', '00000000-0000-4000-8000-0000000f7999')).status).toBe(404)
    expect((await getFile('txt', 'not-a-uuid')).status).toBe(404)
    expect((await getFile('docx')).status).toBe(404)
  })

  it('stays readable for a session through the typed client', async () => {
    ownOrder(states.ready)
    const { response } = await createApiClient().GET(FILES_PATH, { params: { path: { id: ID, kind: 'png' } }, parseAs: 'arrayBuffer' })

    expect(response.status).toBe(200)
  })
})
