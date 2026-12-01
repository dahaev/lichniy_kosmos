import { expect, test, type Page, type Response } from '@playwright/test'

import { backend, fillIntake, MOCK_HEADER } from './helpers'

// SCR-02/03 against the real backend: GeoNames search, server rules and the
// clock transition check. Needs `cosmos serve` with the sample directory
// (make places-sample) or a full GeoNames import; names below are in both.


test.beforeAll(async ({ request }) => {
  const ready = await request.get(`${backend}/readyz`).catch(() => null)
  test.skip(!ready?.ok(), `backend is not ready at ${backend}: make dev-up migrate places-sample run`)
})

const status = (page: Page) => page.getByRole('status')
const proceed = (page: Page) => page.getByRole('button', { name: 'Продолжить' })

function lastProfileCheck(page: Page): Promise<Response> {
  return page.waitForResponse((r) => r.url().endsWith('/api/v1/profile-checks'))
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
