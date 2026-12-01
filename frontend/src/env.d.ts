/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** "1" enables MSW in the dev server (npm run dev). */
  readonly VITE_API_MOCKS?: string
  /** SCR-06 animation rollback: `v2` builds the V2 fallback instead of the approved V3. */
  readonly VITE_CREATION_CINEMA?: string
  /** "intake" sends places and profile checks to the real backend while the rest stays mocked (npm run dev:intake). */
  readonly VITE_API_REAL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
