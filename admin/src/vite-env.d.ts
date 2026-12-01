/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** HTTP is the default. Set "mock" explicitly to use sample data. */
  readonly VITE_API_MODE?: string
  readonly VITE_API_BASE_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
