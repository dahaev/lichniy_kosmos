import type { AspectLine, BodyPlacement, ChartGeometry } from '@/chart/chartGeometry'
import { aspectNames, bodyLine, bodyNames, warningText } from '@/chart/chartTexts'
import type { BodyId } from '@/chart/types'

/** What the visitor chose on the chart of SCR-07: one body or one aspect, or nothing. */
export type ChartSelection = { kind: 'body'; id: BodyId } | { kind: 'aspect'; key: string } | null

export function aspectKey(aspect: Pick<AspectLine, 'a' | 'b'>): string {
  return `${aspect.a}-${aspect.b}`
}

/** «Солнце — трин — Луна»: the pair in the server's order (a before b). */
export function aspectLine(aspect: AspectLine): string {
  return `${bodyNames[aspect.a]} — ${aspectNames[aspect.kind]} — ${bodyNames[aspect.b]}`
}

export interface BodyDetails {
  id: BodyId
  name: string
  position: string
  retrograde: string | null
  /** Only when the server sent an interval (Р-D15): the position is a reference one. */
  range: string | null
  warnings: string[]
  aspects: { key: string; text: string }[]
}

const instrumental: Record<BodyId, string> = {
  sun: 'Солнцем',
  moon: 'Луной',
  mercury: 'Меркурием',
  venus: 'Венерой',
  mars: 'Марсом',
  jupiter: 'Юпитером',
  saturn: 'Сатурном',
  uranus: 'Ураном',
  neptune: 'Нептуном',
  pluto: 'Плутоном',
}

/**
 * Everything the panel says about a body comes from the server's chart: the
 * sign or possible signs, the degree only in `known`, retrograde as sent
 * (`null` reads «не определена», never «нет»), the interval, the warnings and
 * the aspects the server chose. Nothing is derived beyond formatting.
 */
export function bodyDetails(geometry: ChartGeometry, body: BodyPlacement): BodyDetails {
  const line = bodyLine(body)
  return {
    id: body.id,
    name: line.name,
    position: line.position,
    retrograde: line.retrograde,
    range: body.range ? 'Положение опорное: время рождения известно с погрешностью, на карте показан интервал.' : null,
    warnings: geometry.warnings.filter((w) => w.body === body.id).map((w) => warningText(w)),
    aspects: geometry.aspects
      .filter((a) => a.a === body.id || a.b === body.id)
      .map((a) => ({ key: aspectKey(a), text: `${capitalize(aspectNames[a.kind])} с ${instrumental[a.a === body.id ? a.b : a.a]}` })),
  }
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
