import { ApiError, type AuditEntry, type Employee, type EmployeeCreateRequest, type EmployeeUpdateRequest, type Principal, type RoleCode } from "../../domain/model"
import { EMPLOYEE_CODE, ROLE_PERMISSIONS, codeMatchesFactory, nextStatuses } from "../../domain/rules"
import type { AdminApi } from "../../ports/adminApi"
import { createDatabase, type Database, type StoredEmployee } from "./catalog"

const DEMO_PASSWORD = "password"

interface IdempotencyRecord {
  hash: string
  replay: () => unknown
}

/**
 * In-memory stand-in for M1. It enforces the same permissions, factory scope,
 * optimistic version and status cascades as the service is specified to do.
 * Reloading the page starts again from the sample directory.
 */
export class MockAdminApi implements AdminApi {
  readonly capabilities = {
    mode: "mock" as const,
    listsRoleGrants: true,
    canSimulateConflict: true,
  }

  private readonly db: Database = createDatabase()
  private readonly sessions = new Map<string, string>()
  private readonly idempotency = new Map<string, IdempotencyRecord>()

  async login(body: { username: string; password: string }) {
    await pause()
    const employee = this.db.employees.find((item) => item.account.username === body.username.trim().toLowerCase())
    if (!employee) throw new ApiError(401, "INVALID_CREDENTIALS", "Username or password is incorrect.")
    const account = employee.account
    this.releaseExpiredLock(account)

    if (account.status === "LOCKED") {
      throw new ApiError(423, "ACCOUNT_LOCKED", "Account is temporarily locked.")
    }
    if (account.status === "DISABLED") {
      throw new ApiError(401, "ACCOUNT_DISABLED", "Account is disabled.")
    }
    if (body.password !== (account.password ?? DEMO_PASSWORD)) {
      account.failed += 1
      if (account.failed >= 5) {
        account.status = "LOCKED"
        account.lockedUntil = new Date(Date.now() + 15 * 60 * 1000).toISOString()
        this.pushAudit(employee, "ACCOUNT.LOCK", "Too many failed logins", {
          failed_login_count: { from: 4, to: 5 },
        })
        throw new ApiError(423, "ACCOUNT_LOCKED", "Account is temporarily locked.")
      }
      throw new ApiError(401, "INVALID_CREDENTIALS", "Username or password is incorrect.")
    }

    account.failed = 0
    const token = crypto.randomUUID()
    this.sessions.set(token, account.accountId)
    return { access_token: token, token_type: "Bearer" as const, expires_in: 900 }
  }

  async refresh(): Promise<never> {
    throw new ApiError(401, "SESSION_EXPIRED", "The sample portal keeps the access token in memory only.")
  }

  async logout(accessToken: string | null) {
    await pause()
    if (accessToken) this.sessions.delete(accessToken)
  }

  currentPrincipal(accessToken: string): Principal | null {
    const employee = this.employeeForToken(accessToken)
    if (!employee) return null
    return toPrincipal(employee)
  }

  async listEmployees(query: { factory?: string; status?: string; q?: string; cursor?: string; limit?: number }, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "employee:read")
    const limit = clampLimit(query.limit)
    const term = query.q?.trim().toLowerCase()
    const rows = this.db.employees
      .filter((employee) => this.visible(actor, employee))
      .filter((employee) => !query.factory || employee.factoryCode === query.factory)
      .filter((employee) => !query.status || employee.status === query.status)
      .filter((employee) => {
        if (!term) return true
        return [employee.employeeCode, employee.fullName, employee.workEmail ?? ""]
          .join(" ")
          .toLowerCase()
          .includes(term)
      })
      .sort((a, b) => a.employeeCode.localeCompare(b.employeeCode))

    const start = query.cursor ? rows.findIndex((employee) => employee.employeeCode === query.cursor) + 1 : 0
    const page = rows.slice(Math.max(start, 0), Math.max(start, 0) + limit)
    const last = page[page.length - 1]
    const hasMore = last !== undefined && rows.some((employee) => employee.employeeCode > last.employeeCode)
    return {
      items: page.map((employee) => this.project(actor, employee)),
      next_cursor: hasMore && last ? last.employeeCode : null,
    }
  }

  async getEmployee(id: string, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "employee:read")
    const employee = this.findVisible(actor, id)
    return { employee: this.project(actor, employee), etag: etag(employee.version) }
  }

  async createEmployee(
    body: EmployeeCreateRequest,
    idempotencyKey: string,
    accessToken: string,
  ) {
    await pause()
    const actor = this.require(accessToken, "employee:create")
    return this.once(actor.account.accountId, idempotencyKey, body, () => {
      const code = body.employee_code.trim().toUpperCase()
      if (!EMPLOYEE_CODE.test(code) || !codeMatchesFactory(code, body.factory_code)) {
        throw new ApiError(400, "VALIDATION_FAILED", "Employee code must look like TMC-BD-0412 and match the factory.")
      }
      const email = body.work_email.trim().toLowerCase()
      if (!body.username.trim() || !body.password.trim()) throw new ApiError(400, "VALIDATION_FAILED", "Username and password are required.")
      if (this.db.employees.some((item) => item.account.username.toLowerCase() === body.username.trim().toLowerCase())) {
        throw new ApiError(409, "DUPLICATE_USERNAME", "Username already exists.")
      }
      if (!body.full_name.trim() || !email.includes("@") || !body.phone_number.trim() || !body.hired_on) {
        throw new ApiError(400, "VALIDATION_FAILED", "Request validation failed.")
      }
      const duplicate = this.db.employees.some(
        (employee) =>
          employee.employeeCode === code ||
          employee.workEmail === email ||
          (body.national_id && employee.nationalId === body.national_id),
      )
      if (duplicate) throw new ApiError(409, "DUPLICATE_EMPLOYEE", "Employee already exists.")

      const employeeId = crypto.randomUUID()
      const accountId = crypto.randomUUID()
      const created: StoredEmployee = {
        employeeId,
        employeeCode: code,
        factoryCode: body.factory_code,
        fullName: body.full_name.trim(),
        workEmail: email,
        phoneNumber: body.phone_number.trim(),
        nationalId: body.national_id?.trim() || null,
        department: body.department.trim(),
        jobTitle: body.job_title.trim(),
        shiftCode: body.shift_code,
        status: "ACTIVE",
        hiredOn: body.hired_on,
        terminatedOn: null,
        version: 1,
        account: {
          accountId,
          username: body.username.trim().toLowerCase(),
          password: body.password,
          status: "ACTIVE",
          failed: 0,
          lockedUntil: null,
        },
        grants: [
          {
            grant_id: crypto.randomUUID(),
            account_id: accountId,
            role_code: "EMPLOYEE",
            factory_code: null,
            granted_at: new Date().toISOString(),
            revoked_at: null,
          },
        ],
        credentials: [],
        tokens: [],
      }
      this.db.employees.push(created)
      this.pushAudit(created, "EMPLOYEE.CREATE", null, {
        employee_code: { from: null, to: code },
        national_id: { from: null, to: created.nationalId ? "***masked***" : null },
      }, actor)
      return this.project(actor, created)
    })
  }

  async updateEmployee(
    id: string,
    body: EmployeeUpdateRequest,
    ifMatch: string,
    accessToken: string,
  ) {
    await pause()
    const actor = this.require(accessToken, "employee:update")
    const employee = this.findVisible(actor, id)
    this.assertVersion(employee, ifMatch)
    if (employee.status === "TERMINATED") {
      throw new ApiError(409, "VALIDATION_FAILED", "A terminated employee cannot be edited.")
    }
    const email = body.work_email.trim().toLowerCase()
    if (!body.full_name.trim() || !email.includes("@") || !body.phone_number.trim()) {
      throw new ApiError(400, "VALIDATION_FAILED", "Request validation failed.")
    }
    const emailTaken = this.db.employees.some(
      (other) => other.employeeId !== employee.employeeId && other.workEmail === email,
    )
    const nationalId = body.national_id === undefined ? employee.nationalId : body.national_id?.trim() || null
    const idTaken = nationalId
      ? this.db.employees.some((other) => other.employeeId !== employee.employeeId && other.nationalId === nationalId)
      : false
    if (emailTaken || idTaken) throw new ApiError(409, "DUPLICATE_EMPLOYEE", "Employee already exists.")

    const before = { full_name: employee.fullName, work_email: employee.workEmail, phone_number: employee.phoneNumber }
    employee.fullName = body.full_name.trim()
    employee.shiftCode = body.shift_code
    employee.department = body.department.trim()
    employee.jobTitle = body.job_title.trim()
    employee.workEmail = email
    employee.phoneNumber = body.phone_number.trim()
    employee.nationalId = nationalId
    employee.version += 1
    this.pushAudit(employee, "EMPLOYEE.UPDATE", null, {
      full_name: { from: mask(before.full_name), to: mask(employee.fullName) },
      work_email: { from: mask(before.work_email), to: mask(employee.workEmail) },
      phone_number: { from: mask(before.phone_number), to: mask(employee.phoneNumber) },
    }, actor)
    return { employee: this.project(actor, employee), etag: etag(employee.version) }
  }

  async changeStatus(
    id: string,
    body: { status: StoredEmployee["status"]; reason: string; terminated_on?: string | null },
    ifMatch: string,
    idempotencyKey: string,
    accessToken: string,
  ) {
    await pause()
    const actor = this.require(accessToken, "employee:change_status")
    return this.once(actor.account.accountId, idempotencyKey, { id, ...body, ifMatch }, () => {
      const employee = this.findVisible(actor, id)
      this.assertVersion(employee, ifMatch)
      if (!body.reason.trim()) throw new ApiError(400, "VALIDATION_FAILED", "Request validation failed.")
      if (!nextStatuses(employee.status).includes(body.status)) {
        throw new ApiError(400, "VALIDATION_FAILED", "That status change is not allowed.")
      }
      if (body.status === "TERMINATED" && !body.terminated_on) {
        throw new ApiError(400, "VALIDATION_FAILED", "terminated_on is required when status is TERMINATED.")
      }

      const from = employee.status
      employee.status = body.status
      employee.version += 1
      const revoked = { qr_credentials: 0, emergency_tokens: 0 }

      if (body.status === "SUSPENDED" || body.status === "TERMINATED") {
        for (const credential of employee.credentials) {
          if (credential.status === "ACTIVE") {
            credential.status = "REVOKED"
            revoked.qr_credentials += 1
          }
        }
        for (const token of employee.tokens) {
          if (token.status === "ISSUED") {
            token.status = "REVOKED"
            revoked.emergency_tokens += 1
          }
        }
      }
      if (body.status === "TERMINATED") {
        employee.terminatedOn = body.terminated_on ?? null
        employee.account.status = "DISABLED"
        for (const role of employee.grants) {
          if (!role.revoked_at) role.revoked_at = new Date().toISOString()
        }
      }

      this.pushAudit(employee, "EMPLOYEE.STATUS_CHANGE", body.reason.trim(), {
        status: { from, to: body.status },
      }, actor)
      return { employee_id: employee.employeeId, status: body.status, revoked }
    })
  }

  async listAudit(id: string, query: { cursor?: string; limit?: number }, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "audit:read")
    this.findVisible(actor, id)
    const limit = clampLimit(query.limit)
    const rows = this.db.audits
      .filter((audit) => audit.employeeId === id)
      .sort((a, b) => String(b.entry.occurred_at).localeCompare(String(a.entry.occurred_at)))
    const start = query.cursor ? rows.findIndex((audit) => auditKey(audit.entry) === query.cursor) + 1 : 0
    const page = rows.slice(Math.max(start, 0), Math.max(start, 0) + limit)
    const last = page[page.length - 1]
    const more = Boolean(last) && start + page.length < rows.length
    return {
      items: page.map((audit) => audit.entry),
      next_cursor: more && last ? auditKey(last.entry) : null,
    }
  }

  async listRoleGrants(accountId: string, accessToken: string) {
    await pause()
    this.require(accessToken, "role:assign")
    const employee = this.db.employees.find((item) => item.account.accountId === accountId)
    if (!employee) throw new ApiError(404, "NOT_FOUND", "Resource not found.")
    return employee.grants.map((grant) => ({ ...grant }))
  }

  async grantRole(
    accountId: string,
    body: { role_code: RoleCode; factory_code?: string | null },
    idempotencyKey: string,
    accessToken: string,
  ) {
    await pause()
    const actor = this.require(accessToken, "role:assign")
    return this.once(actor.account.accountId, idempotencyKey, { accountId, ...body }, () => {
      const employee = this.db.employees.find((item) => item.account.accountId === accountId)
      if (!employee) throw new ApiError(404, "NOT_FOUND", "Resource not found.")
      if (employee.account.status === "DISABLED") {
        throw new ApiError(409, "VALIDATION_FAILED", "The account is disabled.")
      }
      const factory = body.factory_code || null
      const duplicate = employee.grants.some(
        (grant) => !grant.revoked_at && grant.role_code === body.role_code && grant.factory_code === factory,
      )
      if (duplicate) throw new ApiError(409, "ROLE_ALREADY_GRANTED", "Role is already granted.")
      const created = {
        grant_id: crypto.randomUUID(),
        account_id: accountId,
        role_code: body.role_code,
        factory_code: factory,
        granted_at: new Date().toISOString(),
        revoked_at: null,
      }
      employee.grants.push(created)
      this.pushAudit(employee, "ROLE.GRANT", null, { role: { from: null, to: body.role_code }, factory: { from: null, to: factory } }, actor)
      return created
    })
  }

  async revokeRole(accountId: string, grantId: string, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "role:assign")
    const employee = this.db.employees.find((item) => item.account.accountId === accountId)
    const grant = employee?.grants.find((item) => item.grant_id === grantId && !item.revoked_at)
    if (!employee || !grant) throw new ApiError(404, "NOT_FOUND", "Resource not found.")
    if (grant.role_code === "EMPLOYEE") {
      throw new ApiError(400, "VALIDATION_FAILED", "Every account keeps the EMPLOYEE role.")
    }
    grant.revoked_at = new Date().toISOString()
    this.pushAudit(employee, "ROLE.REVOKE", null, { role: { from: grant.role_code, to: null } }, actor)
  }

  async unlockAccount(accountId: string, idempotencyKey: string, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "account:manage")
    this.once(actor.account.accountId, idempotencyKey, { unlock: accountId }, () => {
      const employee = this.db.employees.find((item) => item.account.accountId === accountId)
      if (!employee) throw new ApiError(404, "NOT_FOUND", "Resource not found.")
      if (employee.account.status === "DISABLED") {
        throw new ApiError(400, "VALIDATION_FAILED", "A disabled account is not unlocked from this operation.")
      }
      employee.account.status = "ACTIVE"
      employee.account.failed = 0
      employee.account.lockedUntil = null
      this.pushAudit(employee, "ACCOUNT.UNLOCK", null, { status: { from: "LOCKED", to: "ACTIVE" } }, actor)
      return null
    })
  }

  async simulateExternalUpdate(id: string, accessToken: string) {
    await pause()
    const actor = this.require(accessToken, "employee:read")
    const employee = this.findVisible(actor, id)
    employee.version += 1
    this.pushAudit(employee, "EMPLOYEE.UPDATE", "Sửa đồng thời từ một phiên khác", {
      version: { from: employee.version - 1, to: employee.version },
    }, actor)
  }

  private once<T>(accountId: string, key: string, body: unknown, run: () => T): T {
    const slot = `${accountId}:${key}`
    const hash = JSON.stringify(body)
    const existing = this.idempotency.get(slot)
    if (existing) {
      if (existing.hash !== hash) {
        throw new ApiError(422, "IDEMPOTENCY_KEY_REUSED", "This idempotency key was already used with a different body.")
      }
      return existing.replay() as T
    }
    try {
      const value = run()
      this.idempotency.set(slot, { hash, replay: () => value })
      return value
    } catch (error) {
      if (error instanceof ApiError) {
        this.idempotency.set(slot, {
          hash,
          replay: () => {
            throw error
          },
        })
      }
      throw error
    }
  }

  private require(accessToken: string, permission: Principal["permissions"][number]): StoredEmployee {
    const employee = this.employeeForToken(accessToken)
    if (!employee) throw new ApiError(401, "SESSION_EXPIRED", "Missing, invalid, expired or revoked access token.")
    const principal = toPrincipal(employee)
    if (!principal.permissions.includes(permission)) {
      throw new ApiError(403, "FORBIDDEN", "Insufficient permission.")
    }
    return employee
  }

  private employeeForToken(accessToken: string): StoredEmployee | undefined {
    const accountId = this.sessions.get(accessToken)
    return this.db.employees.find((employee) => employee.account.accountId === accountId)
  }

  private visible(actor: StoredEmployee, employee: StoredEmployee): boolean {
    const scope = toPrincipal(actor).factoryScope
    return scope === null || employee.factoryCode === scope
  }

  private findVisible(actor: StoredEmployee, id: string): StoredEmployee {
    const employee = this.db.employees.find((item) => item.employeeId === id)
    if (!employee || !this.visible(actor, employee)) throw new ApiError(404, "NOT_FOUND", "Resource not found.")
    return employee
  }

  private project(actor: StoredEmployee, employee: StoredEmployee): Employee {
    const seePii = toPrincipal(actor).permissions.includes("employee:read_pii")
    return {
      employee_id: employee.employeeId,
      employee_code: employee.employeeCode,
      full_name: employee.fullName,
      factory_code: employee.factoryCode,
      status: employee.status,
      version: employee.version,
      shift_code: employee.shiftCode,
      department: employee.department,
      job_title: employee.jobTitle,
      hired_on: employee.hiredOn,
      terminated_on: employee.terminatedOn,
      account_id: employee.account.accountId,
      username: employee.account.username,
      account_status: employee.account.status,
      locked_until: employee.account.lockedUntil,
      ...(seePii
        ? {
            phone_number: employee.phoneNumber ?? undefined,
            work_email: employee.workEmail ?? undefined,
            national_id: employee.nationalId ?? undefined,
          }
        : {}),
    }
  }

  private assertVersion(employee: StoredEmployee, ifMatch: string) {
    if (ifMatch !== etag(employee.version)) {
      throw new ApiError(409, "VERSION_CONFLICT", "Resource version does not match.")
    }
  }

  private releaseExpiredLock(account: StoredEmployee["account"]) {
    if (account.status === "LOCKED" && account.lockedUntil && new Date(account.lockedUntil).getTime() <= Date.now()) {
      account.status = "ACTIVE"
      account.failed = 0
      account.lockedUntil = null
    }
  }

  private pushAudit(
    employee: StoredEmployee,
    action: string,
    reason: string | null,
    changes: unknown,
    actor?: StoredEmployee,
  ) {
    const who = actor ?? employee
    const duty = who.grants.find((grant) => !grant.revoked_at && grant.role_code !== "EMPLOYEE")
    this.db.audits.push({
      employeeId: employee.employeeId,
      entry: {
        occurred_at: new Date().toISOString(),
        action,
        actor_role: duty?.role_code ?? "EMPLOYEE",
        reason,
        changes,
        request_id: crypto.randomUUID(),
      },
    })
  }
}

function toPrincipal(employee: StoredEmployee): Principal {
  const active = employee.grants.filter((grant) => !grant.revoked_at)
  const permissions = new Set<Principal["permissions"][number]>()
  for (const grant of active) {
    for (const permission of ROLE_PERMISSIONS[grant.role_code]) permissions.add(permission)
  }
  const readGrants = active.filter((grant) => ROLE_PERMISSIONS[grant.role_code].includes("employee:read"))
  const factoryScope = readGrants.some((grant) => grant.factory_code === null)
    ? null
    : readGrants[0]?.factory_code ?? null
  return {
    accountId: employee.account.accountId,
    username: employee.account.username,
    displayName: employee.fullName,
    employeeId: employee.employeeId,
    permissions: [...permissions],
    factoryScope,
    roles: active.map((grant) => ({ role_code: grant.role_code, factory_code: grant.factory_code })),
  }
}

function etag(version: number): string {
  return `"${version}"`
}

function clampLimit(limit: number | undefined): number {
  if (!limit) return 50
  return Math.min(100, Math.max(1, limit))
}

function auditKey(entry: AuditEntry): string {
  return `${entry.occurred_at ?? ""}|${entry.action ?? ""}|${entry.request_id ?? ""}`
}

function mask(value: string | null): string {
  return value ? "***masked***" : "∅"
}

function pause(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 140))
}
