import { expect, test, type Page } from '@playwright/test'

// SCR-07 «Личный атлас» on MSW mocks. Dev switches are those of
// frontend/src/mocks/handlers.ts; every text and file is synthetic.

const ORDER = '00000000-0000-4000-8000-0000000d0001'
const OTHER = '00000000-0000-4000-8000-0000000d0999'
const SHOTS = '../.review-shots/scr07-owner'

type Chart = 'known' | 'range' | 'unknown'
type State = 'queued' | 'writing' | 'illustrating' | 'ready'

function url(options: { state?: State; chart?: Chart; id?: string; session?: boolean; extra?: string } = {}) {
  const { state = 'ready', chart = 'known', id = ORDER, session = true, extra = '' } = options
  const query = [session ? 'session=code-consumed' : '', `order-state=${state}`, `order-chart=${chart}`, extra].filter(Boolean).join('&')
  return `/orders/${id}?scene=freeze&${query}`
}

const main = (page: Page) => page.locator('main.result')
const chapters = (page: Page) => page.locator('[data-chapter]')
const fileStates = (page: Page) => page.locator('#materials').getByText(/^(Готов|Появится сам|Сейчас недоступен)$/)

async function openReady(page: Page, options: Parameters<typeof url>[0] = {}) {
  await page.goto(url(options))
  await expect(chapters(page)).toHaveCount(8)
}

function collectErrors(page: Page) {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  return errors
}

async function noHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)
}

test.describe('SCR-07: the ready result', () => {
  test('known: the hero, eight chapters, the plate, the questions and the files', async ({ page }) => {
    const errors = collectErrors(page)
    await openReady(page)
    await expect(page.getByRole('heading', { level: 1 })).toContainText('твой личный космос.')
    // A first page load keeps the browser's own focus (useRouteFocus), so no focus check here.
    await expect(main(page)).toHaveClass(/result--direct/)

    const plate = page.locator('#reading figure img')
    await expect(plate).toBeVisible()
    await expect.poll(() => plate.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)

    await expect(page.locator('#reading-questions')).toBeVisible()
    await expect(page.locator('#reading ol li')).toHaveCount(5 + 8) // five questions and the chapter list
    await expect(fileStates(page)).toHaveText(['Готов', 'Готов', 'Готов'])
    await expect(page.getByRole('button', { name: /Скачать/ })).toHaveCount(3)
    await noHorizontalOverflow(page)
    expect(errors).toEqual([])
  })

  for (const chart of ['range', 'unknown'] as const) {
    test(`${chart}: no degrees, houses or ascendant in the lists and panel`, async ({ page }) => {
      await openReady(page, { chart })
      await expect(page.locator('.result__note')).toBeVisible()
      // The list is the reliable way to every body: wheel targets may overlap in a tight group (C-E4).
      const rows = page.locator('.explorer__list--grid .explorer__row')
      for (let i = 0; i < 10; i += 1) {
        await rows.nth(i).click()
        const told = `${await page.locator('.explorer__panel').innerText()} ${await page.locator('.explorer__lists').innerText()}`
        expect(told).not.toMatch(/\d+°|дом|Асцендент|ASC/i)
      }
      await noHorizontalOverflow(page)
    })
  }

  test('partial: the text is still being written', async ({ page }) => {
    await page.goto(url({ state: 'writing' }))
    await expect(page.locator('.explorer__wheel')).toBeVisible()
    await expect(page.getByRole('status').filter({ hasText: 'Пишем текст разбора' })).toBeVisible()
    await expect(chapters(page)).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Читать разбор' })).toHaveCount(0)
    await expect(page.locator('.result__placeholder')).toContainText('Текст разбора пишется')
    await expect(fileStates(page)).toHaveText(['Появится сам', 'Появится сам', 'Появится сам'])
    await expect(page.getByRole('button', { name: /Скачать/ })).toHaveCount(0)
  })

  test('text ready, illustration pending: only the text file is open', async ({ page }) => {
    await page.goto(url({ state: 'illustrating' }))
    await expect(chapters(page)).toHaveCount(8)
    await expect(page.locator('#reading figure')).toContainText('Иллюстрация готовится')
    await expect(page.locator('#reading figure img')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Скачать/ })).toHaveCount(1)
    await expect(page.getByRole('button', { name: /Скачать/ })).toContainText('TXT')
  })

  test('the text, the illustration and the files appear without a reload', async ({ page }) => {
    test.setTimeout(150_000)
    const errors = collectErrors(page)
    await page.goto(url({ state: 'writing', extra: 'order-flow=auto' }))
    await expect(page.locator('.result__placeholder')).toBeVisible()
    await page.evaluate(() => {
      ;(window as unknown as { __kept: boolean }).__kept = true
    })
    await expect(chapters(page)).toHaveCount(8, { timeout: 90_000 })
    await expect(page.locator('.result__summary')).toBeVisible()
    await expect(page.locator('#reading figure img')).toBeVisible({ timeout: 90_000 })
    await expect(fileStates(page)).toHaveText(['Готов', 'Готов', 'Готов'], { timeout: 30_000 })
    expect(await page.evaluate(() => (window as unknown as { __kept?: boolean }).__kept)).toBe(true)
    expect(errors).toEqual([])
  })
})

test.describe('SCR-07: the chart', () => {
  test('a planet and an aspect can be chosen on the wheel and in the lists', async ({ page }) => {
    await openReady(page)
    const moon = page.locator('.interaction__target[data-target="moon"]')
    await moon.click()
    await expect(page.locator('.explorer__panel-title')).toHaveText('Луна')
    await expect(page.locator('.interaction')).toHaveClass(/is-selecting/)
    await expect(moon).toHaveAttribute('aria-pressed', 'true')

    const aspect = page.locator('.explorer__row--aspect').first()
    const text = (await aspect.innerText()).trim()
    await aspect.click()
    await expect(page.locator('.explorer__panel-title')).toHaveText(text)
    await expect(page.locator('.interaction__chord')).toHaveCount(1)
    await expect(aspect).toHaveAttribute('aria-pressed', 'true')

    await page.getByRole('button', { name: 'Снять выбор' }).click()
    await expect(page.locator('.interaction')).not.toHaveClass(/is-selecting/)
  })

  test('keyboard: Enter chooses, arrows move, Escape clears', async ({ page }) => {
    await openReady(page)
    const targets = page.locator('.interaction__target')
    await targets.first().focus()
    await page.keyboard.press('Enter')
    await expect(page.locator('.explorer__panel-title')).toHaveText('Солнце')
    await page.keyboard.press('ArrowRight')
    await expect(targets.nth(1)).toBeFocused()
    await page.keyboard.press('End')
    await expect(targets.last()).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(targets.first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.locator('.interaction')).not.toHaveClass(/is-selecting/)
  })
})

test.describe('SCR-07: the chapters', () => {
  test('the rail moves to a chapter, focuses its title and keeps the URL clean', async ({ page }) => {
    await openReady(page)
    await page.getByRole('link', { name: 'Чувства', exact: true }).click()
    await expect(page.locator('#chapter-title-emotions')).toBeFocused()
    await expect(page.getByRole('link', { name: 'Чувства', exact: true })).toHaveAttribute('aria-current', 'location')
    expect(new URL(page.url()).hash).toBe('')
    expect(await page.evaluate(() => sessionStorage.getItem(`lk.result.chapter.${'00000000-0000-4000-8000-0000000d0001'}`))).toBe('emotions')
  })

  test('keyboard: a chapter is reachable from the rail with Tab and Enter', async ({ page }) => {
    await openReady(page)
    await page.getByRole('link', { name: 'Общий рисунок', exact: true }).focus()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await expect(page.locator('#chapter-title-character')).toBeFocused()
  })

  test.describe('phone', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true })

    test('the sticky line opens an opaque list and moves to a chapter', async ({ page }) => {
      await openReady(page)
      await noHorizontalOverflow(page)
      await page.locator('#chapter-relationships').scrollIntoViewIfNeeded()
      await page.evaluate(() => document.getElementById('chapter-relationships')?.scrollIntoView())
      const bar = page.locator('.nav__bar')
      await expect(bar).toBeVisible()
      await bar.click()
      await expect(bar).toHaveAttribute('aria-expanded', 'true')
      const list = page.locator('#chapter-list')
      await expect(list).toBeVisible()
      await expect(list).toHaveCSS('background-color', 'rgb(7, 17, 29)')
      await expect(bar).toHaveCSS('background-color', 'rgb(7, 17, 29)')
      await page.screenshot({ path: `${SHOTS}/09d-mobile-nav-open-playwright-390.png` })

      await list.getByRole('link', { name: 'Дело', exact: true }).click()
      await expect(list).toBeHidden()
      await expect(page.locator('#chapter-title-work')).toBeFocused()
      await expect(bar).toContainText('Глава 6 из 8')
    })
  })
})

test.describe('SCR-07: entries', () => {
  test('the full way SCR-06 → SCR-07, then a repeat visit restores the chapter', async ({ page }) => {
    test.setTimeout(150_000)
    const errors = collectErrors(page)
    await page.goto(`/orders/${ORDER}/creating?session=code-consumed&order-state=illustrating&order-chart=known&order-flow=auto`)
    const next = page.getByRole('link', { name: 'Перейти к разбору' })
    await expect(next).toBeVisible({ timeout: 100_000 })
    await next.click()
    await expect(page).toHaveURL(new RegExp(`/orders/${ORDER}$`))
    await expect(main(page)).toHaveClass(/result--fromCreation/)
    await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
    await expect(chapters(page)).toHaveCount(8)

    await page.getByRole('link', { name: 'Дело', exact: true }).click()
    await expect(page.locator('#chapter-title-work')).toBeFocused()
    // Leave only once the smooth scroll has settled on the chapter.
    await expect(page.getByRole('link', { name: 'Дело', exact: true })).toHaveAttribute('aria-current', 'location')
    await page.goto(url({ state: 'ready' }))
    await expect(main(page)).toHaveClass(/result--return/)
    await expect(chapters(page)).toHaveCount(8)
    await expect.poll(() => page.evaluate(() => Math.round(document.getElementById('chapter-work')?.getBoundingClientRect().top ?? -1))).toBeLessThan(200)
    expect(errors).toEqual([])
  })

  test('opening a ready result directly is a quiet direct entry', async ({ page }) => {
    await openReady(page)
    await expect(main(page)).toHaveClass(/result--direct/)
    expect(await page.evaluate(() => Math.round(scrollY))).toBe(0)
  })

  test('reduced motion: a plain dissolve, no scroll animation', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await openReady(page)
    await expect(main(page)).toHaveClass(/result--reduced/)
    const names = await page.evaluate(() => [...document.querySelectorAll('.result__wheel, .result__column, .result__title-accent')].map((el) => getComputedStyle(el).animationName))
    expect(names.every((name) => name.startsWith('result-fade'))).toBe(true)
    await page.getByRole('link', { name: 'Чувства', exact: true }).click()
    await expect(page.locator('#chapter-title-emotions')).toBeFocused()
  })
})

test.describe('SCR-07: files', () => {
  const cases = [
    { name: /Скачать.*PDF|PDF/, kind: 'PDF', file: 'razbor.pdf', check: (b: Buffer) => b.subarray(0, 5).toString() === '%PDF-' },
    { name: /PNG/, kind: 'PNG', file: 'illyustraciya.png', check: (b: Buffer) => b.subarray(1, 4).toString() === 'PNG' },
    { name: /TXT/, kind: 'TXT', file: 'razbor.txt', check: (b: Buffer) => b.toString('utf8').includes('Вопросы для размышления') },
  ]
  for (const c of cases) {
    test(`${c.kind} downloads with its name and content`, async ({ page }) => {
      await openReady(page)
      const [download] = await Promise.all([page.waitForEvent('download'), page.locator('#materials').getByRole('button', { name: c.name }).click()])
      expect(download.suggestedFilename()).toBe(c.file)
      const stream = await download.createReadStream()
      const chunks: Buffer[] = []
      for await (const chunk of stream) chunks.push(chunk as Buffer)
      expect(c.check(Buffer.concat(chunks))).toBe(true)
    })
  }

  test('a failed download says so and can be repeated', async ({ page }) => {
    await page.goto(url({ extra: 'order-files=error' }))
    await expect(chapters(page)).toHaveCount(8)
    await page.locator('#materials').getByRole('button', { name: /TXT/ }).click()
    await expect(page.locator('#materials').getByRole('alert')).toBeVisible()
    await expect(page.locator('#materials').getByRole('button', { name: /TXT/ })).toBeEnabled()
  })
})

test.describe('SCR-07: errors', () => {
  test('401: no session asks to sign in again', async ({ page }) => {
    await page.goto(url({ session: false }))
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Нужно войти снова')
    await expect(page.getByRole('link', { name: 'Войти' })).toBeVisible()
    await expect(page.locator('.explorer__wheel')).toHaveCount(0)
  })

  test('404: a foreign or unknown order is not shown', async ({ page }) => {
    await page.goto(url({ id: OTHER }))
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Разбор не найден')
    await expect(page.getByRole('link', { name: 'На главную' }).first()).toBeVisible()
    await expect(chapters(page)).toHaveCount(0)
  })

  test('429 on the order read: no crash, no chart, the wait is shown', async ({ page }) => {
    const errors = collectErrors(page)
    await page.goto(url({ extra: 'order-read=rate-limited' }))
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Загружаем разбор')
    await expect(page.locator('.explorer__wheel')).toHaveCount(0)
    expect(errors).toEqual([])
  })

  test('5xx on the order read: «Нет связи, пробуем снова», no crash', async ({ page }) => {
    const errors = collectErrors(page)
    await page.goto(url({ extra: 'order-read=error' }))
    await expect(page.getByText('Нет связи, пробуем снова')).toBeVisible()
    await expect(page.locator('.explorer__wheel')).toHaveCount(0)
    expect(errors).toEqual([])
  })
})
