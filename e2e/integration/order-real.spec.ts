import { expect, test, type Page, type Response } from '@playwright/test'

import { backend, fillIntake, issueCodes, MOCK_HEADER } from './helpers'

// Slices 5 and 6 on the real backend: code login, consent, the real order in
// PostgreSQL with a calculated natal chart, and SCR-06 reading it. The worker
// (slice 8) may already be writing when SCR-06 reads the order; the text and
// SCR-07 are checked in reading-real.spec.ts.

let codes: string[] = []

/** The i-th issued code; the suite skips before any test when codes are missing. */
function code(i: number): string {
  const c = codes[i]
  if (!c) throw new Error(`code ${String(i)} was not issued`)
  return c
}

test.beforeAll(async ({ request }) => {
  const ready = await request.get(`${backend}/readyz`).catch(() => null)
  test.skip(!ready?.ok(), `backend is not ready at ${backend}: make dev-up migrate places-sample run`)
  codes = issueCodes(3)
})

const codeField = (page: Page) => page.getByRole('textbox', { name: 'Код доступа' })

function apiResponse(page: Page, method: string, path: RegExp): Promise<Response> {
  return page.waitForResponse((r) => r.request().method() === method && path.test(new URL(r.url()).pathname))
}

async function reachAccess(page: Page) {
  await fillIntake(page, { query: 'Казань', option: /Казань/ }, '12031990', '14:30')
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  await expect(page.getByRole('status')).toHaveText('Данные проверены.')
  await page.getByRole('button', { name: 'Продолжить' }).click()
  await expect(page).toHaveURL(/\/create\/access/)
}

async function enterCode(page: Page, code: string): Promise<Response> {
  await codeField(page).fill(code)
  const login = apiResponse(page, 'POST', /^\/api\/v1\/auth\/code$/)
  await page.getByRole('button', { name: 'Проверить код' }).click()
  const answer = await login
  expect(answer.headers()[MOCK_HEADER]).toBeUndefined()
  return answer
}

test('5–6: intake → code → consent → a real order → SCR-06 builds the real chart', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))

  await reachAccess(page)

  // An unknown but well-formed code and a malformed one are refused without a session.
  const first = code(0)
  const wrong = first.slice(0, -1) + (first.endsWith('0') ? '1' : '0')
  let login = await enterCode(page, wrong)
  expect(login.status()).toBe(422)
  expect(await login.json()).toMatchObject({ code: 'code_malformed' })
  login = await enterCode(page, first)
  expect(login.status()).toBe(200)
  const session = (await login.json()) as { entitlement: { id: string; state: string; code_mask: string } }
  expect(session.entitlement).toMatchObject({ state: 'available', code_mask: first.replace(/-/g, '').slice(-4) })
  await expect(page.locator('.access__value')).toContainText('принят')
  await page.getByRole('button', { name: 'Продолжить' }).click()

  await expect(page).toHaveURL(/\/create\/consent/)
  await expect(page.locator('[data-test-mode]')).toContainText('на локальном сервере')
  const create = page.getByRole('button', { name: 'Создать мой разбор' })
  await expect(create).toHaveAttribute('aria-disabled', 'true')
  await page.getByRole('checkbox').check()
  await expect(create).not.toHaveAttribute('aria-disabled')

  const created = apiResponse(page, 'POST', /^\/api\/v1\/orders$/)
  const firstRead = apiResponse(page, 'GET', /^\/api\/v1\/orders\/[0-9a-f-]{36}$/)
  await create.click()
  const answer = await created
  expect(answer.status()).toBe(201)
  expect(answer.headers()[MOCK_HEADER]).toBeUndefined()
  const order = (await answer.json()) as { id: string; status: string }
  expect(order.status).toBe('queued')
  expect(answer.request().postDataJSON()).toMatchObject({ entitlement_id: session.entitlement.id, consent_version: 'local-test-1', profile: { place_id: '551487' } })

  await expect(page).toHaveURL(new RegExp(`/orders/${order.id}/creating$`))
  const read = await firstRead
  expect(read.status()).toBe(200)
  const body = (await read.json()) as {
    status: string
    profile: { name: string; place: { name: string } }
    chart: { version: string; mode: string; bodies: { id: string; sign: string }[]; houses?: unknown[] }
  }
  expect(['queued', 'writing']).toContain(body.status)
  expect(body.profile).toMatchObject({ name: 'Анна', place: { name: 'Казань' } })
  expect(body.chart).toMatchObject({ version: 'natal/2', mode: 'known' })
  expect(body.chart.bodies).toHaveLength(10)
  expect(body.chart.bodies[0]).toMatchObject({ id: 'sun', sign: 'pisces' })
  expect(body.chart.houses).toHaveLength(12)

  await expect(page.getByRole('status').filter({ hasText: /Карта рассчитана\. (Разбор в очереди|Создаём текст разбора)/ })).toBeVisible()
  await expect(page.locator('.creation__lead')).toContainText('Анна')
  expect(errors).toEqual([])

  // The spent code in a fresh browser: the same order, nothing new is created.
  const again = await page.request.post('/api/v1/auth/code', {
    data: { code: first, replace_session: true },
    headers: { Origin: new URL(page.url()).origin },
  })
  expect(again.status()).toBe(200)
  expect(await again.json()).toMatchObject({ entitlement: { state: 'consumed', order_id: order.id } })
})

test('6: a second order on a spent entitlement is refused; the same request returns the same order', async ({ request, baseURL }) => {
  const origin = { Origin: baseURL ?? '' }
  const login = await request.post('/api/v1/auth/code', { data: { code: code(1) }, headers: origin })
  expect(login.status()).toBe(200)
  const { entitlement } = (await login.json()) as { entitlement: { id: string } }
  const profile = { name: 'Борис', birth_date: '1985-07-01', place_id: '524901', time: { kind: 'unknown' } }
  const body = { entitlement_id: entitlement.id, profile, consent_version: 'local-test-1' }

  // Concurrent double submit with different keys: one order, both answers name it.
  const answers = await Promise.all(
    ['race-key-a-000000000', 'race-key-b-000000000'].map((key) =>
      request.post('/api/v1/orders', { data: body, headers: { ...origin, 'Idempotency-Key': key } }),
    ),
  )
  expect(answers.map((r) => r.status()).sort()).toEqual([200, 201])
  const ids = await Promise.all(answers.map(async (r) => ((await r.json()) as { id: string }).id))
  const orderId = ids[0] ?? ''
  expect(ids).toEqual([orderId, orderId])

  const other = await request.post('/api/v1/orders', {
    data: { ...body, profile: { ...profile, name: 'Вера' } },
    headers: { ...origin, 'Idempotency-Key': 'race-key-c-000000000' },
  })
  expect(other.status()).toBe(409)
  expect(await other.json()).toMatchObject({ code: 'entitlement_used' })

  const reused = await request.post('/api/v1/orders', {
    data: { ...body, profile: { ...profile, name: 'Вера' } },
    headers: { ...origin, 'Idempotency-Key': 'race-key-a-000000000' },
  })
  expect(reused.status()).toBe(409)
  expect(await reused.json()).toMatchObject({ code: 'idempotency_key_reused' })

  const view = await request.get(`/api/v1/orders/${orderId}`)
  expect(view.status()).toBe(200)
  expect(await view.json()).toMatchObject({ chart: { mode: 'unknown' } })
  const etag = view.headers()['etag']
  // The worker may move the order between two reads; then the ETag changes.
  const unchanged = await request.get(`/api/v1/orders/${orderId}`, { headers: { 'If-None-Match': etag ?? '' } })
  expect([200, 304]).toContain(unchanged.status())
  const still = await request.get(`/api/v1/orders/${orderId}`, { headers: { 'If-None-Match': unchanged.headers()['etag'] ?? etag ?? '' } })
  expect([200, 304]).toContain(still.status())
})

test('5: a spent code on SCR-04 offers the previous result', async ({ page, request, baseURL }) => {
  // Spend codes[2] through the API, then enter it in the browser.
  const origin = { Origin: baseURL ?? '' }
  const login = await request.post('/api/v1/auth/code', { data: { code: code(2) }, headers: origin })
  const { entitlement } = (await login.json()) as { entitlement: { id: string } }
  const spent = await request.post('/api/v1/orders', {
    data: {
      entitlement_id: entitlement.id,
      consent_version: 'local-test-1',
      profile: { name: 'Вера', birth_date: '2000-01-01', place_id: '524901', time: { kind: 'known', value: '06:00', source: 'family', accuracy_minutes: 30 } },
    },
    headers: { ...origin, 'Idempotency-Key': 'spent-key-0000000000' },
  })
  expect(spent.status()).toBe(201)
  const { id } = (await spent.json()) as { id: string }

  await reachAccess(page)
  const answer = await enterCode(page, code(2))
  expect(await answer.json()).toMatchObject({ entitlement: { state: 'consumed', order_id: id } })
  await page.getByRole('button', { name: 'Открыть разбор' }).click()
  await expect(page).toHaveURL(new RegExp(`/orders/${id}`))
})
