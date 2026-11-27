import type { components } from '@/api/schema'
import type { Order, ServerPhase } from '@/features/creation/orderStatus'

import type { FileKind } from './reading'

// SCR-07 copy (§0.2): real server stages only, no percentages, no «почти
// готово». What is missing says whether it will come by itself.

type Availability = components['schemas']['FileAvailability']

export const resultTexts = {
  titleAccent: 'твой личный космос.',
  home: 'На главную',
  materials: 'Материалы',
  read: 'Читать разбор',
  explore: 'Изучить карту',
  chart: 'Карта',
  chartIntro: 'Выбери планету на карте или в списке — покажем, где она стоит и с кем связана.',
  chartHint: 'Планета не выбрана',
  positions: 'Положения планет',
  aspects: 'Аспекты',
  noAspects: 'Сервер не отметил аспектов для этой карты.',
  clear: 'Снять выбор',
  reading: 'Разбор',
  contents: 'Главы',
  chapterOf: (n: number, total: number) => `Глава ${String(n)} из ${String(total)}`,
  questions: 'Вопросы для размышления',
  readingFailed: 'Текст не загрузился. Он сохранён — попробуем ещё раз.',
  retry: 'Загрузить снова',
  illustration: 'Иллюстрация',
  illustrationAlt: 'Персональная иллюстрация по мотивам натальной карты',
  illustrationPending: 'Иллюстрация готовится. Она появится здесь сама — страницу можно закрыть.',
  illustrationUnavailable: 'Иллюстрация пока не создана: генерация остановлена. Текст и карта сохранены.',
  illustrationBroken: 'Иллюстрацию не удалось показать. Файл можно скачать ниже.',
  materialsIntro: 'Файлы собираются из сохранённого разбора; скачивание ничего не создаёт заново.',
  download: 'Скачать',
  downloading: 'Готовим файл',
  retrying: 'Нет связи, пробуем снова',
  support: 'Написать в поддержку',
  notFoundTitle: 'Разбор не найден',
  notFound: 'Такого разбора нет или он открыт в другой сессии. Проверь ссылку или войди тем способом, которым создавал разбор.',
  signedOutTitle: 'Нужно войти снова',
  signedOut: 'Сессия закончилась. Разбор сохранён — войди снова, чтобы открыть его.',
  signIn: 'Войти',
  noChart: 'Карту не удалось показать. Положения планет — в списке ниже.',
} as const

const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

/** «12 марта 1990, 14:30, Казань»: the birth data as the visitor gave it, never the calculated interval. */
export function birthLine(order: Order): string {
  const { birth_date: date, place, time } = order.profile
  const parsed = new Date(`${date}T00:00:00Z`)
  const when = Number.isNaN(parsed.getTime()) ? date : dateFormat.format(parsed).replace(/\s*г\.$/, '')
  const at = time.kind === 'known' ? (time.accuracy_minutes > 0 ? `около ${time.value}, ±${String(time.accuracy_minutes)} мин` : time.value) : 'время не указано'
  return `${when}, ${at}, ${place.name}`
}

/** The status line of the page; null when everything is there and there is nothing to say. */
export function statusLine(phase: ServerPhase | 'loading', order: Order | null): string | null {
  const reading = order?.generation.reading_ready ?? false
  switch (phase) {
    case 'loading':
      return 'Загружаем разбор'
    case 'queued':
      return 'Карта рассчитана. Разбор в очереди — текст появится здесь сам'
    case 'writing':
      return 'Карта рассчитана. Пишем текст разбора — он появится здесь сам'
    case 'illustrating':
      return 'Текст готов. Иллюстрация готовится и появится сама'
    case 'ready':
      return null
    case 'failed_retryable':
      return reading ? 'Генерация остановилась. Карта и текст сохранены, иллюстрации пока нет' : 'Генерация остановилась. Карта сохранена, текста пока нет'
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

export function isActive(phase: ServerPhase | 'loading'): boolean {
  return phase === 'queued' || phase === 'writing' || phase === 'illustrating' || phase === 'needs_review:paused'
}

/** Where the reading would be while it is not there yet. */
export function readingPlaceholder(phase: ServerPhase | 'loading'): string {
  switch (phase) {
    case 'loading':
      return ''
    case 'queued':
    case 'writing':
      return 'Текст разбора пишется. Когда он будет готов, главы появятся здесь — обновлять страницу не нужно.'
    case 'needs_review:paused':
      return 'Генерация приостановлена и продолжится сама. Главы появятся здесь.'
    case 'calculated':
      return 'Разбор для этой карты сейчас не создаётся.'
    default:
      return 'Текста пока нет: генерация остановлена. Карта сохранена.'
  }
}

export interface FileRow {
  kind: FileKind
  title: string
  note: string
  availability: Availability
  state: string
}

const fileTitles: Record<FileKind, { title: string; note: string }> = {
  pdf: { title: 'PDF', note: 'Разбор целиком — с картой и иллюстрацией' },
  png: { title: 'PNG', note: 'Иллюстрация' },
  txt: { title: 'TXT', note: 'Текст разбора' },
}

const availabilityTexts: Record<Availability, string> = {
  available: 'Готов',
  pending: 'Появится сам',
  unavailable: 'Сейчас недоступен',
}

export function fileRows(order: Order): FileRow[] {
  return (['pdf', 'png', 'txt'] as const).map((kind) => ({
    kind,
    ...fileTitles[kind],
    availability: order.files[kind],
    state: availabilityTexts[order.files[kind]],
  }))
}

export type DownloadProblem = 'not_ready' | 'unauthenticated' | 'not_found' | 'rate_limited' | 'failed'

export const downloadProblems: Record<DownloadProblem, string> = {
  not_ready: 'Файл ещё не готов. Статус обновлён.',
  unauthenticated: 'Сессия закончилась. Войди снова, чтобы скачать файл.',
  not_found: 'Файл не найден.',
  rate_limited: 'Слишком много запросов. Попробуй через минуту.',
  failed: 'Файл не скачался. Попробуй ещё раз.',
}
