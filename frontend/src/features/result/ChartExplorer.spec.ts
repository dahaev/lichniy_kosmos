import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { bodyNames } from '@/chart/chartTexts'
import type { Chart } from '@/chart/types'
import { chartFixture } from '@/mocks/chartFixtures'

import ChartExplorer from './ChartExplorer.vue'

const planet = { src: '/planet.png', width: 10, height: 10, circle: { x: 5, y: 5, r: 5 } }
const mounted: VueWrapper[] = []

class ResizeObserverStub {
  observe() {}
  disconnect() {}
}

function render(chart: Chart) {
  const wrapper = mount(ChartExplorer, { props: { chart, planet }, attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

const targets = (w: VueWrapper) => w.findAll('.interaction__target')
const pressed = (w: VueWrapper) => w.findAll('[aria-pressed="true"]').map((b) => b.attributes('data-target') ?? b.text())

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', ResizeObserverStub)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(720)
})

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('ChartExplorer', () => {
  it('puts one 44 px target on every body, in the canonical order', async () => {
    const w = render(chartFixture('known'))
    await w.vm.$nextTick()
    const ids = targets(w).map((t) => t.attributes('data-target'))
    expect(ids).toEqual(chartFixture('known').bodies.map((b) => b.id))
    expect(targets(w).filter((t) => t.attributes('tabindex') === '0')).toHaveLength(1)
    for (const t of targets(w)) expect(t.attributes('aria-label')).toMatch(/\S/)
  })

  it('selects a body on the wheel and in the list as one state', async () => {
    const w = render(chartFixture('known'))
    await w.vm.$nextTick()
    const [first] = targets(w)
    await first?.trigger('click')
    expect(w.find('.interaction').classes()).toContain('is-selecting')
    expect(w.find('.explorer__panel-title').text()).toBe(bodyNames.sun)
    expect(w.findAll('.explorer__row.is-chosen')).toHaveLength(1)

    await w.findAll('.explorer__row')[1]?.trigger('click')
    expect(w.find('.explorer__panel-title').text()).toBe(bodyNames.moon)
    expect(pressed(w)).toContain('moon')

    await w.findAll('.explorer__row')[1]?.trigger('click')
    expect(w.find('.interaction').classes()).not.toContain('is-selecting')
  })

  it('draws again only the chords of the chosen aspect', async () => {
    const w = render(chartFixture('known'))
    await w.vm.$nextTick()
    const aspects = w.findAll('.explorer__row--aspect')
    expect(aspects.length).toBeGreaterThan(0)
    await aspects[0]?.trigger('click')
    expect(w.findAll('.interaction__chord')).toHaveLength(1)
    expect(w.findAll('.explorer__panel-ends li')).toHaveLength(2)
  })

  it('moves focus with arrows, Home and End and clears with Escape', async () => {
    const w = render(chartFixture('known'))
    await w.vm.$nextTick()
    const list = targets(w)
    await list[0]?.trigger('keydown', { key: 'ArrowRight' })
    await w.vm.$nextTick()
    expect(document.activeElement).toBe(list[1]?.element)
    await list[1]?.trigger('keydown', { key: 'End' })
    await w.vm.$nextTick()
    expect(document.activeElement).toBe(list[list.length - 1]?.element)
    await list[list.length - 1]?.trigger('keydown', { key: 'ArrowRight' })
    await w.vm.$nextTick()
    expect(document.activeElement).toBe(list[0]?.element)

    await list[0]?.trigger('click')
    expect(pressed(w)).toContain('sun')
    await list[0]?.trigger('keydown', { key: 'Escape' })
    expect(w.find('.interaction').classes()).not.toContain('is-selecting')
  })

  it.each(['range', 'unknown'] as const)('shows no degrees, houses or ascendant for a %s chart', async (name) => {
    const w = render(chartFixture(name))
    await w.vm.$nextTick()
    const told = () => `${w.find('.explorer__panel').text()} ${w.find('.explorer__lists').text()}`
    for (const t of targets(w)) {
      await t.trigger('click')
      expect(told()).not.toMatch(/\d+°|дом|Асцендент|ASC/i)
    }
    for (const t of targets(w)) expect(t.attributes('aria-label')).not.toMatch(/\d+°/)
  })

  it('shows degrees for a known chart and no percentages anywhere', async () => {
    const w = render(chartFixture('known'))
    await w.vm.$nextTick()
    expect(w.text()).toMatch(/\d+°/)
    expect(w.text()).not.toContain('%')
  })
})
