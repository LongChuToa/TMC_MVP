import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react"
import { isApiError, type Principal, type TokenResponse } from "../domain/model"
import type { AdminApi } from "../ports/adminApi"
import { createAdminApi } from "./compose"

interface SessionValue {
  api: AdminApi
  token: string | null
  principal: Principal | null
  ready: boolean
  error: unknown
  login(username: string, password: string): Promise<void>
  logout(): Promise<void>
}

const SessionContext = createContext<SessionValue | null>(null)
// The adapter outlives StrictMode effect replays and owns the pending refresh.
const api = createAdminApi()

export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<TokenResponse | null>(null)
  const [ready, setReady] = useState(api.capabilities.mode !== "http")
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    const unsubscribe = api.subscribeSession?.((value) => {
      setSession(value)
      if (value) setError(null)
    })
    if (api.capabilities.mode !== "http") return unsubscribe
    let cancelled = false
    api
      .refresh()
      .catch((caught: unknown) => {
        if (!cancelled && !(isApiError(caught) && caught.status === 401)) setError(caught)
      })
      .finally(() => {
        if (!cancelled) setReady(true)
      })
    return () => {
      cancelled = true
      unsubscribe?.()
    }
  }, [])

  useEffect(() => {
    if (!session || api.capabilities.mode !== "http") return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout>
    const renew = () => {
      void api.refresh().catch((caught: unknown) => {
        if (cancelled) return
        setError(caught)
        if (!(isApiError(caught) && (caught.status === 401 || caught.status === 403))) {
          timer = setTimeout(renew, 30_000)
        }
      })
    }
    timer = setTimeout(renew, Math.max(1_000, (session.expires_in - 30) * 1_000))
    return () => { cancelled = true; clearTimeout(timer) }
  }, [session])

  const token = session?.access_token ?? null
  const principal = useMemo(() => session ? api.currentPrincipal(session.access_token) : null, [session])

  const value = useMemo<SessionValue>(
    () => ({
      api,
      token,
      principal,
      ready,
      error,
      async login(username: string, password: string) {
        setError(null)
        setSession(await api.login({ username, password }))
      },
      async logout() {
        setError(null)
        try {
          await api.logout(token)
          setSession(null)
        } catch (caught) {
          setError(caught)
        }
      },
    }),
    [token, principal, ready, error],
  )

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export function useSession(): SessionValue {
  const value = useContext(SessionContext)
  if (!value) throw new Error("useSession must be used inside SessionProvider")
  return value
}
