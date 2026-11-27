import { createRouter, createWebHistory, type Router, type RouterHistory } from 'vue-router'

import { guardAccess, guardConsent, guardIntake } from '@/features/intake/guard'

import { routes } from './routes'

const SITE_NAME = 'Личный космос'

const completedNavigations = new WeakMap<Router, number>()
const previousPaths = new WeakMap<Router, string>()

export function documentTitle(title: string): string {
  return `${title} — ${SITE_NAME}`
}

/** True while the router is still on the page the user opened directly. */
export function isFirstNavigation(router: Router): boolean {
  return (completedNavigations.get(router) ?? 0) <= 1
}

/**
 * Path of the page the last navigation left, `null` on the first one. Unlike
 * `history.state.back` it also knows the page a `replace` came from.
 */
export function previousPath(router: Router): string | null {
  return isFirstNavigation(router) ? null : (previousPaths.get(router) ?? null)
}

export function createAppRouter(history: RouterHistory = createWebHistory()) {
  const router = createRouter({ history, routes })

  router.beforeEach(guardIntake)
  router.beforeEach(guardAccess)
  router.beforeEach(guardConsent)

  router.afterEach((to, from, failure) => {
    if (failure) return
    completedNavigations.set(router, (completedNavigations.get(router) ?? 0) + 1)
    previousPaths.set(router, from.path)
    document.title = documentTitle(to.meta.title)
  })

  return router
}
