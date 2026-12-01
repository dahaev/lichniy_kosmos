import { expect, test, type Page, type Response } from '@playwright/test'

// SCR-02/03 against the real backend: GeoNames search, server rules and the
// clock transition check. Needs `cosmos serve` with the sample directory
// (make places-sample) or a full GeoNames import; names below are in both.

const MOCK_HEADER = 'x-cosmos-mock'
const backend = process.env.COSMOS_BACKEND_URL ?? 'http://127.0.0.1:8080'

test.beforeAll(async ({ request }) => {
  const ready = await request.get(`${backend}/readyz`).catch(() => null)
  test.skip(!ready?.ok(), `backend is not ready at ${backend}: make dev-up migrate places-sample run`)
})

const status = (page: Page) => page.getByRole('status')
const proceed = (page: Page) => page.getByRole('button', { name: 'Продолжить' })

function lastProfileCheck(page: Page): Promise<Response> {
  return page.waitForResponse((r) => r.url().endsWith('/api/v1/profile-checks'))
}

async function fillIntake(page: Page, city: { query: string; option: RegExp }, date: string, time: string) {
  await page.goto('/create?step=name&scene=freeze')
  await page.getByLabel('Имя').fill('Анна')
  await page.keyboard.press('Enter')

  await expect(page).toHaveURL(/step=date/)
  await page.getByLabel('День').focus()
  await page.keyboard.type(date)
  await page.keyboard.press('Enter')

  const combobox = page.getByRole('combobox', { name: 'Город рождения' })
  await expect(combobox).toBeFocused()
  const search = page.waitForResponse((r) => r.url().includes('/api/v1/places?'))
  await page.keyboard.type(city.query)
  const searched = await search
  expect(searched.headers()[MOCK_HEADER]).toBeUndefined()
  await page.getByRole('option', { name: city.option }).first().click()
  await page.keyboard.press('Enter')

  await page.getByRole('radio', { name: 'Знаю время' }).check()
  await page.getByLabel('Время по часам').fill(time)
  await page.getByRole('radio', { name: 'По документу' }).check()
}

test('B1: a historic name finds the city, the server rejects a repeated hour, the corrected time passes', async ({ page }) => {
  await fillIntake(page, { query: 'Ленинград', option: /Санкт-Петербург/ }, '30091990', '02:30')

  let check = lastProfileCheck(page)
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  await expect(page).toHaveURL(/\/create\/review/)
  let answer = await check
  expect(answer.status()).toBe(422)
  expect(answer.headers()[MOCK_HEADER]).toBeUndefined()
  expect(await answer.json()).toMatchObject({ code: 'birth_time_ambiguous' })
  await expect(status(page)).toContainText('Нужно поправить: время рождения.')
  await expect(proceed(page)).toHaveAttribute('aria-disabled', 'true')

  await page.locator('.review__fix', { hasText: 'время рождения' }).click()
  await page.getByLabel('Время по часам').fill('14:30')
  check = lastProfileCheck(page)
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  answer = await check
  expect(answer.status()).toBe(200)
  expect(await answer.json()).toMatchObject({
    profile: { name: 'Анна', birth_date: '1990-09-30', place_id: '498817', time: { kind: 'known', value: '14:30' } },
    place: { id: '498817', name: 'Санкт-Петербург', timezone: 'Europe/Moscow' },
  })
  await expect(status(page)).toHaveText('Данные проверены.')
  await expect(page.locator('.review__item[data-step="place"]')).toContainText('Санкт-Петербург')
  await expect(proceed(page)).not.toHaveAttribute('aria-disabled')
})

test('B1: a nonexistent spring-forward time is caught by the server', async ({ page }) => {
  await fillIntake(page, { query: 'Екатер', option: /Екатеринбург/ }, '01041984', '00:30')
  const check = lastProfileCheck(page)
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  const answer = await check
  expect(answer.status()).toBe(422)
  expect(await answer.json()).toMatchObject({ code: 'birth_time_nonexistent', fields: { 'time.value': expect.any(String) as unknown } })
  await expect(status(page)).toContainText('Нужно поправить: время рождения.')
})

test('B1: a checked profile with a real place id goes on to the mocked order creation', async ({ page }) => {
  await fillIntake(page, { query: 'Казань', option: /Казань/ }, '12031990', '14:30')
  await page.getByRole('button', { name: 'Проверить данные' }).click()
  await expect(status(page)).toHaveText('Данные проверены.')

  // The rest of the path is still on MSW (slices 5–8); the reload proves the
  // mock remembers the real place across it.
  await page.goto('/create/consent?scene=freeze&session=code-available&creation=test')
  await expect(page).toHaveURL(/\/create\/consent/)
  await page.getByRole('checkbox').check()
  const created = page.waitForResponse((r) => r.url().endsWith('/api/v1/orders') && r.request().method() === 'POST')
  await page.getByRole('button', { name: 'Создать мой разбор' }).click()
  const answer = await created
  expect(answer.status()).toBe(201)
  expect(answer.request().postDataJSON()).toMatchObject({ profile: { place_id: '551487' } })
  await expect(page).toHaveURL(/\/orders\/[^/]+\/creating/)
})
