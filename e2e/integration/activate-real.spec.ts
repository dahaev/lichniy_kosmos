import { expect, test } from '@playwright/test'

import { backend, fillIntake, issueCodes } from './helpers'

// Slice 11, SCR-10 on the real backend: the buyer enters from «Есть код
// активации» on the hero. A free code leads into the intake and on to a real
// order; the same code later, in a fresh browser, opens that order again —
// the repeat access by code of decision 52.

let code = ''

test.beforeAll(async ({ request }) => {
  const ready = await request.get(`${backend}/readyz`).catch(() => null)
  test.skip(!ready?.ok(), `backend is not ready at ${backend}: make dev-up migrate places-sample run`)
  code = issueCodes(1)[0] ?? ''
})

test('10: home → «Есть код активации» → free code → intake → order; the code reopens it in a new browser', async ({ page, browser, baseURL }) => {
  test.setTimeout(120_000)
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))

  await page.goto('/')
  await page.getByRole('link', { name: 'Есть код активации' }).click()
  await expect(page).toHaveURL(/\/activate$/)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Код активации.')
  await page.getByRole('textbox', { name: 'Код доступа' }).fill(code)
  await page.getByRole('button', { name: 'Проверить код' }).click()
  await expect(page.locator('.access__value')).toContainText('принят')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await expect(page).toHaveURL(/\/create\?step=name$/)

  // The intake goes on as usual; SCR-04 already shows the accepted code.
  await fillIntake(page, { query: 'Казань', option: /Казань/ }, '12031990', '14:30')
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  await expect(page.getByRole('status')).toHaveText('Данные проверены.')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await expect(page.locator('.access__value')).toContainText('уже принят')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await page.getByRole('checkbox').check()
  const created = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/orders')
  await page.getByRole('button', { name: 'Создать мой разбор' }).click()
  const answer = await created
  expect(answer.status()).toBe(201)
  const { id } = (await answer.json()) as { id: string }
  await expect(page).toHaveURL(new RegExp(`/orders/${id}/creating$`))

  // A fresh browser: the same code on /activate opens the same order, no new one.
  const fresh = await browser.newContext({ baseURL, locale: 'ru-RU', timezoneId: 'Europe/Moscow' })
  const other = await fresh.newPage()
  const posts: string[] = []
  other.on('request', (r) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/orders') posts.push(r.url())
  })
  await other.goto('/activate')
  await other.getByRole('textbox', { name: 'Код доступа' }).fill(code)
  await other.getByRole('button', { name: 'Проверить код' }).click()
  await expect(other.locator('.access__value')).toContainText('уже создан разбор')
  await other.getByRole('button', { name: 'Открыть разбор' }).click()
  await expect(other).toHaveURL(new RegExp(`/orders/${id}(/creating)?$`))
  expect(posts).toEqual([])
  await fresh.close()

  expect(errors).toEqual([])
})
