import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react"
import type { Principal } from "../domain/model"
import type { AdminApi } from "../ports/adminApi"
import { createAdminApi } from "./compose"

interface SessionValue {
  api: AdminApi
  token: string | null
  principal: Principal | null
  ready: boolean
  login(username: string, password: string): Promise<void>
  logout(): Promise<void>
}

const SessionContext = createContext<SessionValue | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const api = useMemo(() => createAdminApi(), [])
  const [token, setToken] = useState<string | null>(null)
  const [ready, setReady] = useState(api.capabilities.mode !== "http")

  useEffect(() => {
    if (api.capabilities.mode !== "http") return
    let cancelled = false
    api
      .refresh()
      .then((response) => {
        if (!cancelled) setToken(response.access_token)
      })
      .catch(() => undefined)
      .finally(() => {
        if (!cancelled) setReady(true)
      })
    return () => {
      cancelled = true
    }
  }, [api])

  const principal = token ? api.currentPrincipal(token) : null

  const value = useMemo<SessionValue>(
    () => ({
      api,
      token,
      principal,
      ready,
      async login(username: string, password: string) {
        const response = await api.login({ username, password })
        setToken(response.access_token)
      },
      async logout() {
        const current = token
        setToken(null)
        await api.logout(current).catch(() => undefined)
      },
    }),
    [api, token, principal, ready],
  )

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export function useSession(): SessionValue {
  const value = useContext(SessionContext)
  if (!value) throw new Error("useSession must be used inside SessionProvider")
  return value
}
