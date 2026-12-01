import { readFileSync } from 'node:fs'

import { expect, test, type Page, type Response } from '@playwright/test'

import { backend, fillIntake, issueCodes, MOCK_HEADER } from './helpers'

// Slice 8 on the real backend: the worker writes the reading with
// MockProvider from the order's real chart, SCR-06 follows the real
// statuses, SCR-07 opens with the stored text and illustration, and a
// finished reading opens again without a new generation. The backend runs
// `cosmos serve --with-worker` with COSMOS_GENERATION_PROVIDER=mock (make run).

const READY_TIMEOUT = 120_000

let codes: string[] = []

test.beforeAll(async ({ request }) => {
  const ready = await request.get(`${backend}/readyz`).catch(() => null)
  test.skip(!ready?.ok(), `backend is not ready at ${backend}: make dev-up migrate places-sample run`)
  codes = issueCodes(1)
})

function apiResponse(page: Page, method: string, path: RegExp): Promise<Response> {
  return page.waitForResponse((r) => r.request().method() === method && path.test(new URL(r.url()).pathname))
}

const chapterTitles = ['Общий рисунок', 'Характер', 'Чувства', 'Мысль и речь', 'Близость', 'Дело', 'Напряжения', 'Целое']

async function expectAtlas(page: Page, orderId: string) {
  await expect(page).toHaveURL(new RegExp(`/orders/${orderId}$`))
  await expect(page.locator('main.result')).toBeVisible()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('твой личный космос.')
  await expect(page.locator('.result__summary')).toBeVisible()
  await expect(page.locator('[data-chapter]')).toHaveCount(8)
  for (const title of chapterTitles) {
    await expect(page.locator('[data-chapter]').filter({ hasText: title }).first()).toBeVisible()
  }
  await expect(page.locator('#reading-questions')).toBeVisible()
  const plate = page.locator('#reading figure img')
  await expect(plate).toBeVisible()
  await expect.poll(() => plate.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(1024)
}

test('8: home → intake → code → consent → SCR-06 on real statuses → SCR-07 with the generated reading', async ({ page, browser, baseURL }) => {
  test.setTimeout(READY_TIMEOUT + 60_000)
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))

  await page.goto('/')
  await page.getByRole('link', { name: 'Построить мою карту' }).click()
  await expect(page).toHaveURL(/\/create\?step=name/)

  await fillIntake(page, { query: 'Новосибирск', option: /Новосибирск/ }, '05111984', '07:45')
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  await expect(page.getByRole('status')).toHaveText('Данные проверены.')
  await page.getByRole('button', { name: 'Продолжить' }).click()

  const code = codes[0] ?? ''
  await page.getByRole('textbox', { name: 'Код доступа' }).fill(code)
  await page.getByRole('button', { name: 'Проверить код' }).click()
  await expect(page.locator('.access__value')).toContainText('принят')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await page.getByRole('checkbox').check()
  const created = apiResponse(page, 'POST', /^\/api\/v1\/orders$/)
  await page.getByRole('button', { name: 'Создать мой разбор' }).click()
  const answer = await created
  expect(answer.status()).toBe(201)
  const { id } = (await answer.json()) as { id: string }
  await expect(page).toHaveURL(new RegExp(`/orders/${id}/creating$`))

  // SCR-06 follows real statuses: «writing» and then the open action.
  const statuses = new Set<string>()
  page.on('response', (r) => {
    if (r.request().method() === 'GET' && new URL(r.url()).pathname === `/api/v1/orders/${id}` && r.status() === 200) {
      void r.json().then((b: { status: string }) => statuses.add(b.status)).catch(() => undefined)
    }
  })
  const open = page.getByRole('button', { name: 'Перейти к разбору' }).or(page.getByRole('link', { name: 'Перейти к разбору' }))
  await expect(open).toBeVisible({ timeout: READY_TIMEOUT })
  await expect(page.getByRole('status').filter({ hasText: 'Разбор готов' })).toBeVisible()

  const readingRead = apiResponse(page, 'GET', new RegExp(`^/api/v1/orders/${id}/reading$`))
  await open.click()
  const reading = await readingRead
  expect(reading.status()).toBe(200)
  expect(reading.headers()[MOCK_HEADER]).toBeUndefined()
  const text = (await reading.json()) as { schema_version: string; word_count: number; sections: { key: string; text: string }[]; questions: string[] }
  expect(text.schema_version).toBe('reading/1')
  expect(text.word_count).toBeGreaterThanOrEqual(1800)
  expect(text.word_count).toBeLessThanOrEqual(2700)
  expect(text.sections.map((s) => s.key)).toEqual(['overview', 'character', 'emotions', 'communication', 'relationships', 'work', 'challenges', 'integration'])
  expect(text.sections[0]?.text).toContain('Солнце в Скорпионе')
  expect(text.questions.length).toBeGreaterThanOrEqual(5)
  expect(JSON.stringify(text)).not.toMatch(/visual_concept|symbols|refs/)

  await expectAtlas(page, id)
  expect([...statuses].some((s) => s === 'writing' || s === 'illustrating' || s === 'ready')).toBe(true)

  // Slice 10: all three files are ready and download through the SCR-07 buttons.
  const files = page.locator('.downloads__row')
  await expect(files.filter({ hasText: 'PDF' })).toHaveClass(/is-available/)
  const expected: Record<string, { name: string; head: string }> = {
    PDF: { name: 'razbor.pdf', head: '%PDF-' },
    PNG: { name: 'illyustraciya.png', head: '\x89PNG' },
    TXT: { name: 'razbor.txt', head: '' },
  }
  for (const [title, want] of Object.entries(expected)) {
    const download = page.waitForEvent('download', { timeout: 90_000 })
    await page.getByRole('button', { name: `Скачать ${title}` }).click()
    const file = await download
    expect(file.suggestedFilename()).toBe(want.name)
    const target = test.info().outputPath(want.name)
    await file.saveAs(target)
    const body = readFileSync(target)
    expect(body.length).toBeGreaterThan(title === 'TXT' ? 5_000 : 100_000)
    if (want.head) expect(body.subarray(0, want.head.length).toString('latin1')).toBe(want.head)
    if (title === 'TXT') expect(body.toString('utf8')).toContain('Вопросы для размышления')
  }
  await expect(page.locator('.downloads__problem')).toHaveCount(0)

  // Reopen: a reload reads the stored reading again, no scene replay.
  await page.reload()
  await expectAtlas(page, id)

  // A fresh browser with the same code: SCR-04 offers the result, SCR-07 opens.
  const fresh = await browser.newContext({ baseURL, locale: 'ru-RU', timezoneId: 'Europe/Moscow' })
  const other = await fresh.newPage()
  await fillIntake(other, { query: 'Казань', option: /Казань/ }, '12031990', '14:30')
  await other.getByRole('button', { name: 'Проверить данные' }).click()
  await other.getByRole('button', { name: 'Продолжить' }).click()
  await other.getByRole('textbox', { name: 'Код доступа' }).fill(code)
  await other.getByRole('button', { name: 'Проверить код' }).click()
  await other.getByRole('button', { name: 'Открыть разбор' }).click()
  await expectAtlas(other, id)
  await fresh.close()

  expect(errors).toEqual([])
})
