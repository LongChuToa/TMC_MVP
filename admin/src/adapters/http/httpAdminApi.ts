import { ApiError, type AuditPage, type Employee, type RoleGrant, type TokenResponse } from "../../domain/model"
import type { AdminApi } from "../../ports/adminApi"

/**
 * Adapter for the real M1 API. The browser calls the same origin; Vite proxies
 * /api to the Go server so the refresh cookie stays first-party.
 */
export class HttpAdminApi implements AdminApi {
  readonly capabilities = {
    mode: "http" as const,
    listsRoleGrants: false,
    canSimulateConflict: false,
  }

  constructor(private readonly baseUrl: string) {}

  currentPrincipal() {
    return null
  }

  login(body: { username: string; password: string }) {
    return this.send<TokenResponse>("/auth/login", { method: "POST", body })
  }

  refresh() {
    return this.send<TokenResponse>("/auth/refresh", { method: "POST" })
  }

  async logout(_accessToken: string | null) {
    await this.send<void>("/auth/logout", { method: "POST" })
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

  listRoleGrants(): Promise<never> {
    return Promise.reject(
      new ApiError(501, "ENDPOINT_NOT_IN_CONTRACT", "The public API has no operation that lists role grants."),
    )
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

  private send<T>(path: string, init: RequestInitEx, accessToken?: string): Promise<T> {
    return this.raw(path, init, accessToken).then(async (response) => {
      if (response.status === 204) return undefined as T
      return (await response.json()) as T
    })
  }

  private async raw(path: string, init: RequestInitEx, accessToken?: string): Promise<Response> {
    const headers = new Headers()
    headers.set("Accept", "application/json")
    headers.set("X-Request-Id", crypto.randomUUID())
    if (init.body !== undefined) headers.set("Content-Type", "application/json")
    if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`)
    if (init.ifMatch) headers.set("If-Match", init.ifMatch)
    if (init.idempotencyKey) headers.set("Idempotency-Key", init.idempotencyKey)

    const response = await fetch(`${this.baseUrl}/api/v1${path}`, {
      method: init.method ?? "GET",
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      credentials: "include",
    })
    if (!response.ok) throw await toError(response)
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
