import type { components } from '@/api/schema'

type Schemas = components['schemas']

/**
 * The synthetic reading of the stand (SCR-07 Р-E2). It has the shape and the
 * length of a real one — eight chapters, a summary, questions, about two
 * thousand words — so the long read can be laid out and measured, but every
 * paragraph says it is a placeholder: it interprets nothing and describes no
 * chart.
 */

export const READING_KEYS = ['overview', 'character', 'emotions', 'communication', 'relationships', 'work', 'challenges', 'integration'] as const satisfies readonly Schemas['ReadingSectionKey'][]

const titles: Record<Schemas['ReadingSectionKey'], string> = {
  overview: 'Общий рисунок',
  character: 'Характер',
  emotions: 'Чувства',
  communication: 'Мысль и речь',
  relationships: 'Близость',
  work: 'Дело',
  challenges: 'Напряжения',
  integration: 'Целое',
}

const fillers = [
  'Абзац нужен только для того, чтобы проверить, как длинный текст ложится в колонку, где переносятся строки и как выглядит ритм между абзацами.',
  'Здесь нет толкования и нет выводов о человеке: настоящий разбор появится только после того, как сервер примет ответ модели и проверит его.',
  'Длина предложений намеренно разная — короткие и длинные строки показывают, держит ли вёрстка ровный серый тон страницы.',
  'Текст не опирается на положения тел, аспекты или дома и не должен восприниматься как описание карты.',
  'Слова подобраны нейтральные, чтобы вёрстку можно было оценивать без отвлечения на смысл.',
  'Если этот абзац виден в продукте, значит, страница открыта на тестовых данных.',
  'Проверяется и то, как читается текст при увеличении до двухсот процентов и на узком экране телефона.',
]

function paragraph(chapter: string, k: number, sentences: number): string {
  const lead = k === 0 ? `Это синтетический текст главы «${chapter}».` : 'Это синтетический абзац.'
  const body = Array.from({ length: sentences }, (_, i) => fillers[(k * 3 + i) % fillers.length])
  return [lead, ...body].join(' ')
}

function chapterText(title: string, index: number): string {
  const count = 4 + (index % 2)
  return Array.from({ length: count }, (_, k) => paragraph(title, k, 3 + ((index + k) % 3))).join('\n\n')
}

const words = (text: string): number => text.split(/[^\p{L}\p{N}]+/u).filter(Boolean).length

export function syntheticReading(): Schemas['Reading'] {
  const sections = READING_KEYS.map((key, index) => ({ key, title: titles[key], text: chapterText(titles[key], index) }))
  const summary = 'Это синтетическое резюме для проверки первого экрана. Оно не описывает карту и ничего не утверждает о человеке.'
  const questions = [
    'Синтетический вопрос: что в этом тексте читается легче всего?',
    'Синтетический вопрос: где взгляд задерживается дольше?',
    'Синтетический вопрос: какой абзац хочется перечитать?',
    'Синтетический вопрос: удобно ли возвращаться к оглавлению?',
    'Синтетический вопрос: хватает ли воздуха между главами?',
  ]
  const total = words(summary) + sections.reduce((sum, s) => sum + words(s.title) + words(s.text), 0) + questions.reduce((sum, q) => sum + words(q), 0)
  return { schema_version: 'synthetic-reading-v1', word_count: total, summary, sections, questions }
}
