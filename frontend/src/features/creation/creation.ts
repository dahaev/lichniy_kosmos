import type { Order, ServerPhase } from './orderStatus'

// SCR-06 copy: real server stages only — no percentages, no «почти готово»,
// no countdowns (§0.1 п. 6).

export const creationTexts = {
  title: 'Строим',
  titleAccent: 'твою карту.',
  /** Once the chart stands: the sky is built; the reading has its own status line. */
  builtTitle: 'Твоя карта',
  builtTitleAccent: 'построена.',
  loading: 'Загружаем карту',
  retrying: 'Нет связи, пробуем снова',
  skip: 'Пропустить анимацию',
  read: 'Читать разбор',
  open: 'Перейти к разбору',
  support: 'Написать в поддержку',
  positions: 'Положения планет',
  notFoundTitle: 'Разбор не найден',
  notFound: 'Такого разбора нет или он открыт в другой сессии. Проверь ссылку или войди тем способом, которым создавал разбор.',
  signedOutTitle: 'Нужно войти снова',
  signedOut: 'Сессия закончилась. Разбор сохранён — войди снова, чтобы открыть его.',
  signIn: 'Войти',
  home: 'На главную',
  noChart: 'Карту не удалось показать. Разбор от этого не зависит — статус ниже обновляется.',
} as const

export function statusText(phase: ServerPhase | 'loading', order: Order | null): string {
  switch (phase) {
    case 'loading':
      return creationTexts.loading
    case 'queued':
      return 'Карта рассчитана. Разбор в очереди'
    case 'writing':
      return 'Карта рассчитана. Создаём текст разбора'
    case 'illustrating':
      return order?.generation.reading_ready ? 'Текст готов. Готовим иллюстрацию' : 'Готовим иллюстрацию'
    case 'ready':
      return 'Разбор готов'
    case 'failed_retryable':
      return 'Генерация остановилась. Карта и готовые материалы сохранены'
    case 'needs_review:paused':
      return 'Генерация временно приостановлена. Продолжится сама — страницу можно закрыть'
    case 'needs_review:review': {
      const reference = order?.generation.support_reference
      return reference ? `Нужна проверка специалистом. Номер обращения: ${reference}` : 'Нужна проверка специалистом'
    }
    case 'calculated':
      return 'Разбор сейчас недоступен. Карта сохранена'
  }
}

export type CreationAction = { kind: 'open' | 'read'; label: string } | { kind: 'support'; label: string } | null

/** What the visitor can do now: read the accepted text early (Р-D3), open the result, or reach support. */
export function primaryAction(phase: ServerPhase | 'loading', order: Order | null): CreationAction {
  if (phase === 'ready') return { kind: 'open', label: creationTexts.open }
  if (order?.generation.reading_ready) return { kind: 'read', label: creationTexts.read }
  if (phase === 'needs_review:review') return { kind: 'support', label: creationTexts.support }
  return null
}

const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

/** «Анна, 12 июня 1990, 14:30, Москва»: whose sky this is, from the order's minimal profile. */
export function profileLine(order: Order): string {
  const { name, birth_date: date, place, time } = order.profile
  const parsed = new Date(`${date}T00:00:00Z`)
  const when = Number.isNaN(parsed.getTime()) ? date : dateFormat.format(parsed).replace(/\s*г\.$/, '')
  const at = time.kind === 'known' ? time.value : 'время неизвестно'
  return `${name}, ${when}, ${at}, ${place.name}`
}
