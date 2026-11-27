import type { ChartGeometry } from './chartGeometry'
import type { AspectKind, BodyId, ChartTimeBasis, SignId } from './types'

/**
 * One dictionary of chart words for SCR-06, SCR-07 and later the PDF (C-D7):
 * names, the degree format and warning texts must read the same everywhere.
 */
export const bodyNames: Record<BodyId, string> = {
  sun: 'Солнце',
  moon: 'Луна',
  mercury: 'Меркурий',
  venus: 'Венера',
  mars: 'Марс',
  jupiter: 'Юпитер',
  saturn: 'Сатурн',
  uranus: 'Уран',
  neptune: 'Нептун',
  pluto: 'Плутон',
}

export const signNames: Record<SignId, string> = {
  aries: 'Овен',
  taurus: 'Телец',
  gemini: 'Близнецы',
  cancer: 'Рак',
  leo: 'Лев',
  virgo: 'Дева',
  libra: 'Весы',
  scorpio: 'Скорпион',
  sagittarius: 'Стрелец',
  capricorn: 'Козерог',
  aquarius: 'Водолей',
  pisces: 'Рыбы',
}

export const aspectNames: Record<AspectKind, string> = {
  conjunction: 'соединение',
  sextile: 'секстиль',
  square: 'квадрат',
  trine: 'трин',
  opposition: 'оппозиция',
}

/** «11°18′»: the degree within the sign; only for `known` (Р-D15). */
export function formatDegree(degree: { degrees: number; minutes: number }): string {
  return `${String(degree.degrees)}°${String(degree.minutes).padStart(2, '0')}′`
}

/** «Овен или Телец»: the possible signs, without inventing which one. */
export function signsPhrase(signs: readonly SignId[]): string {
  const names = signs.map((s) => signNames[s])
  if (names.length <= 1) return names[0] ?? ''
  return `${names.slice(0, -1).join(', ')} или ${names.at(-1) ?? ''}`
}

const warningTexts: Record<string, (body?: BodyId) => string> = {
  houses_unavailable: () => 'Для этого места дома не определяются: при такой широте система домов не строится.',
  sign_boundary: (body) => `${body ? bodyNames[body] : 'Одно из тел'} стоит у самой границы знака — знак может оказаться соседним.`,
}

/** Unknown codes read neutrally instead of failing (contract: ChartWarningCode is open). */
export function warningText(warning: { code: string; body?: BodyId }): string {
  return warningTexts[warning.code]?.(warning.body) ?? 'Для этой карты есть уточнение. Подробности — в разборе.'
}

/** What the reference positions mean for this mode; no false precision (Р-D13, MOT-08). */
export function modeNote(mode: ChartGeometry['mode'], basis: ChartTimeBasis): string | null {
  if (mode === 'range') {
    const minutes = basis.uncertainty_minutes
    const accuracy = minutes ? `с точностью ±${String(minutes)} мин` : 'приблизительно'
    return `Время рождения указано ${accuracy}. Положения показаны на середину интервала, без градусов; дома и асцендент не строятся.`
  }
  if (mode === 'unknown') return 'Время рождения неизвестно — дома и асцендент не строятся. Положения показаны на полдень, без градусов.'
  return null
}

/** One line per body for the list and for screen readers. */
export function bodyLine(body: ChartGeometry['bodies'][number]): { name: string; position: string; retrograde: string | null } {
  const position = body.degree ? `${signNames[body.sign]}, ${formatDegree(body.degree)}` : signsPhrase(body.possibleSigns)
  const retrograde = body.retrograde === true ? 'ретроградный' : body.retrograde === null ? 'ретроградность не определена' : null
  return { name: bodyNames[body.id], position, retrograde }
}

/** Short summary for the wheel's `aria-label`. */
export function wheelLabel(geometry: ChartGeometry): string {
  const sun = geometry.bodies.find((b) => b.id === 'sun')
  const moon = geometry.bodies.find((b) => b.id === 'moon')
  const parts = ['Натальная карта']
  if (sun) parts.push(`Солнце — ${signsPhrase(sun.possibleSigns)}`)
  if (moon) parts.push(`Луна — ${signsPhrase(moon.possibleSigns)}`)
  parts.push(`аспектов: ${String(geometry.aspects.length)}`)
  if (!geometry.houses) parts.push('без домов')
  return parts.join('. ')
}
