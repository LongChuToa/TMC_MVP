import { ApiError, type AuditPage, type Employee, type Principal, type RoleGrant, type TokenResponse } from "../../domain/model"
import type { AdminApi } from "../../ports/adminApi"

/**
 * Adapter for the real M1 API. The browser calls the same origin; Vite proxies
 * /api to the Go server so the refresh cookie stays first-party.
 */
export class HttpAdminApi implements AdminApi {
  readonly capabilities = {
    mode: "http" as const,
    listsRoleGrants: true,
    canSimulateConflict: false,
  }

  constructor(private readonly baseUrl: string) {}

  private session: TokenResponse | null = null
  private principal: Principal | null = null
  private refreshPending: Promise<TokenResponse> | null = null
  private changingSession = false
  private sessionEpoch = 0
  private readonly listeners = new Set<(session: TokenResponse | null) => void>()

  currentPrincipal(accessToken: string) {
    return accessToken === this.session?.access_token ? this.principal : null
  }

  subscribeSession(listener: (session: TokenResponse | null) => void) {
    this.listeners.add(listener)
    return () => { this.listeners.delete(listener) }
  }

  async login(body: { username: string; password: string }) {
    this.sessionEpoch++
    this.changingSession = true
    try {
      await this.refreshPending?.catch(() => undefined)
      return await this.sessionLock(async () => {
        const response = await this.send<TokenResponse>("/auth/login", { method: "POST", body })
        return this.acceptSession(response)
      })
    } finally {
      this.changingSession = false
    }
  }

  refresh(): Promise<TokenResponse> {
    if (this.refreshPending) return this.refreshPending
    if (this.changingSession) return Promise.reject(new ApiError(401, "SESSION_CHANGING", "Phiên đang thay đổi."))
    this.refreshPending = this.sessionLock(async () => {
      try {
        const response = await this.send<TokenResponse>("/auth/refresh", { method: "POST" })
        return await this.acceptSession(response)
      } catch (error) {
        if (error instanceof ApiError && (error.status === 401 || error.status === 403)) this.clearSession()
        throw error
      }
    }).finally(() => { this.refreshPending = null })
    return this.refreshPending
  }

  async logout(_accessToken: string | null) {
    this.sessionEpoch++
    this.changingSession = true
    try {
      await this.refreshPending?.catch(() => undefined)
      await this.sessionLock(() => this.send<void>("/auth/logout", { method: "POST" }))
      this.clearSession()
    } finally {
      this.changingSession = false
    }
  }

  private async acceptSession(response: TokenResponse) {
    this.principal = await this.send<Principal>("/me/session", {}, response.access_token, false)
    this.session = response
    for (const listener of this.listeners) listener(response)
    return response
  }

  private clearSession() {
    this.session = null
    this.principal = null
    for (const listener of this.listeners) listener(null)
  }

  private async sessionLock<T>(operation: () => Promise<T>): Promise<T> {
    // Serialize shared-cookie rotations between tabs where Web Locks are available.
    if (typeof navigator !== "undefined" && navigator.locks) {
      return await navigator.locks.request("tmc-admin-session", operation)
    }
    return operation()
  }

  async listEmployees(query: { factory?: string; status?: string; q?: string; cursor?: string; limit?: number }, accessToken: string) {
    const params = new URLSearchParams()
    if (query.factory) params.set("factory", query.factory)
    if (query.status) params.set("status", query.status)
    if (query.q) params.set("q", query.q)
    if (query.cursor) params.set("cursor", query.cursor)
    if (query.limit) params.set("limit", String(query.limit))
    const suffix = params.size ? `?${params}` : ""
    return this.send<EmployeePageShape>(`/employees${suffix}`, {}, accessToken)
  }

  async getEmployee(id: string, accessToken: string) {
    const response = await this.raw(`/employees/${id}`, {}, accessToken)
    const employee = (await response.json()) as Employee
    return { employee, etag: response.headers.get("ETag") ?? `"${employee.version}"` }
  }

  createEmployee(body: Parameters<AdminApi["createEmployee"]>[0], idempotencyKey: string, accessToken: string) {
    return this.send<Employee>("/employees", { method: "POST", body, idempotencyKey }, accessToken)
  }

  async updateEmployee(
    id: string,
    body: Parameters<AdminApi["updateEmployee"]>[1],
    ifMatch: string,
    accessToken: string,
  ) {
    const response = await this.raw(`/employees/${id}`, { method: "PATCH", body, ifMatch }, accessToken)
    const employee = (await response.json()) as Employee
    return { employee, etag: response.headers.get("ETag") ?? `"${employee.version}"` }
  }

  changeStatus(
    id: string,
    body: Parameters<AdminApi["changeStatus"]>[1],
    ifMatch: string,
    idempotencyKey: string,
    accessToken: string,
  ) {
    return this.send<Awaited<ReturnType<AdminApi["changeStatus"]>>>(
      `/employees/${id}/status`,
      { method: "POST", body, ifMatch, idempotencyKey },
      accessToken,
    )
  }

  listAudit(id: string, query: { cursor?: string; limit?: number }, accessToken: string) {
    const params = new URLSearchParams()
    if (query.cursor) params.set("cursor", query.cursor)
    if (query.limit) params.set("limit", String(query.limit))
    const suffix = params.size ? `?${params}` : ""
    return this.send<AuditPage>(`/employees/${id}/audit${suffix}`, {}, accessToken)
  }

  listRoleGrants(accountId: string, accessToken: string): Promise<RoleGrant[]> {
    return this.send<RoleGrant[]>(`/accounts/${accountId}/roles`, {}, accessToken)
  }

  grantRole(
    accountId: string,
    body: Parameters<AdminApi["grantRole"]>[1],
    idempotencyKey: string,
    accessToken: string,
  ): Promise<RoleGrant> {
    return this.send<RoleGrant>(`/accounts/${accountId}/roles`, { method: "POST", body, idempotencyKey }, accessToken)
  }

  async revokeRole(accountId: string, grantId: string, accessToken: string) {
    await this.send<void>(`/accounts/${accountId}/roles/${grantId}`, { method: "DELETE" }, accessToken)
  }

  async unlockAccount(accountId: string, idempotencyKey: string, accessToken: string) {
    await this.send<void>(`/accounts/${accountId}/unlock`, { method: "POST", idempotencyKey }, accessToken)
  }

  simulateExternalUpdate(): Promise<void> {
    return Promise.reject(new ApiError(501, "ENDPOINT_NOT_IN_CONTRACT", "Conflict simulation exists only in the sample gateway."))
  }

  private send<T>(path: string, init: RequestInitEx, accessToken?: string, recover = true): Promise<T> {
    return this.raw(path, init, accessToken, recover).then(async (response) => {
      if (response.status === 204) return undefined as T
      return (await response.json()) as T
    })
  }

  private async raw(path: string, init: RequestInitEx, accessToken?: string, recover = true): Promise<Response> {
    const epoch = this.sessionEpoch
    const headers = new Headers()
    headers.set("Accept", "application/json")
    headers.set("X-Request-Id", crypto.randomUUID())
    if (init.body !== undefined) headers.set("Content-Type", "application/json")
    const sentToken = recover ? this.session?.access_token ?? accessToken : accessToken
    if (accessToken) headers.set("Authorization", `Bearer ${sentToken}`)
    if (init.ifMatch) headers.set("If-Match", init.ifMatch)
    if (init.idempotencyKey) headers.set("Idempotency-Key", init.idempotencyKey)
    if (path === "/auth/refresh" || path === "/auth/logout") {
      const csrf = document.cookie.split("; ").find((cookie) => cookie.startsWith("csrf_token="))?.slice(11)
      if (csrf) headers.set("X-CSRF-Token", decodeURIComponent(csrf))
    }

    const response = await fetch(`${this.baseUrl}/api/v1${path}`, {
      method: init.method ?? "GET",
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      credentials: "include",
    })
    if (accessToken && epoch !== this.sessionEpoch) {
      throw new ApiError(401, "SESSION_CHANGED", "Phiên đã thay đổi. Hãy thực hiện lại thao tác.")
    }
    if (response.status === 401 && accessToken && recover && !this.changingSession) {
      const session = this.session?.access_token !== sentToken && this.session
        ? this.session
        : await this.refresh()
      // Retry once with the same body, If-Match and idempotency key.
      return this.raw(path, init, session.access_token, false)
    }
    if (!response.ok) {
      if (response.status === 401 && accessToken && !recover) this.clearSession()
      throw await toError(response)
    }
    return response
  }
}

interface RequestInitEx {
  method?: string
  body?: unknown
  ifMatch?: string
  idempotencyKey?: string
}

interface EmployeePageShape {
  items: Employee[]
  next_cursor: string | null
}

async function toError(response: Response): Promise<ApiError> {
  let code = "REQUEST_FAILED"
  let message = response.statusText || "Request failed."
  let requestId: string | undefined
  try {
    const body = (await response.json()) as { error?: { code?: string; message?: string; request_id?: string } }
    if (body.error?.code) code = body.error.code
    if (body.error?.message) message = body.error.message
    if (body.error?.request_id) requestId = body.error.request_id
  } catch {
    /* The body was not the error schema. */
  }
  return new ApiError(response.status, code, message, requestId)
}
