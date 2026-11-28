/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** "http" talks to the Go API through the Vite proxy. Anything else uses the sample gateway. */
  readonly VITE_API_MODE?: string
  readonly VITE_API_BASE_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
