import { createPinia } from 'pinia'
import { createApp } from 'vue'

import App from './app/App.vue'
import { createAppRouter } from './app/router'
import '@fontsource-variable/manrope'
import '@fontsource/cormorant-garamond/400-italic.css'
import './ui/tokens.css'
import './ui/base.css'

// MSW runs only in the dev server with VITE_API_MOCKS=1. The DEV check is a
// compile-time constant, so production builds drop the import entirely.
async function enableApiMocks(): Promise<void> {
  if (!import.meta.env.DEV || import.meta.env.VITE_API_MOCKS !== '1') return
  const { worker } = await import('./mocks/browser')
  // Quiet: MSW otherwise prints every request body, access codes included.
  await worker.start({ onUnhandledRequest: 'bypass', quiet: true })
}

async function bootstrap(): Promise<void> {
  await enableApiMocks()
  // Dev only: remember `?cinema=v2|v3` from any page, so the SCR-06 choice survives the path to it.
  if (import.meta.env.DEV) (await import('./features/creation/v3/cinemaV3')).cinemaVersion()

  const app = createApp(App)
  const router = createAppRouter()
  app.use(createPinia())
  app.use(router)
  await router.isReady()
  app.mount('#app')
}

void bootstrap()
