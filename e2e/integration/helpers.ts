import { execFileSync } from 'node:child_process'

import { expect, type Page } from '@playwright/test'

export const MOCK_HEADER = 'x-cosmos-mock'
export const backend = process.env.COSMOS_BACKEND_URL ?? 'http://127.0.0.1:8080'

/** Fresh synthetic codes from the dev database (`make dev-codes`, local only). */
export function issueCodes(n: number): string[] {
  const out = execFileSync('make', ['-s', '-C', '..', 'dev-codes', `N=${String(n)}`], { encoding: 'utf8', timeout: 120_000 })
  const codes = out.split('\n').map((l) => l.trim()).filter((l) => /^LK-/.test(l))
  if (codes.length !== n) throw new Error(`make dev-codes printed ${String(codes.length)} codes, want ${String(n)}`)
  return codes
}

export async function fillIntake(page: Page, city: { query: string; option: RegExp }, date: string, time: string) {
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
