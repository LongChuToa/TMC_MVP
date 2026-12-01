/** Public contract of M1 as the admin portal is allowed to see it. */

export type EmployeeStatus = "ACTIVE" | "ON_LEAVE" | "SUSPENDED" | "TERMINATED"

export type AccountStatus = "ACTIVE" | "LOCKED" | "DISABLED"

export type RoleCode =
  | "EMPLOYEE"
  | "SUPERVISOR"
  | "SECURITY_GUARD"
  | "HR_STAFF"
  | "SYS_ADMIN"
  | "EXECUTIVE"

export type Permission =
  | "profile:read_self"
  | "device:register_self"
  | "qr:rotate_self"
  | "qr:emergency_self"
  | "employee:read"
  | "employee:read_pii"
  | "employee:create"
  | "employee:update"
  | "employee:change_status"
  | "employee:access_status"
  | "account:manage"
  | "role:assign"
  | "device:revoke"
  | "qr:revoke"
  | "audit:read"

/** What GET /api/v1/employees returns. Absent PII fields were omitted on purpose. */
export interface Employee {
  employee_id: string
  employee_code: string
  factory_code: string
  status: EmployeeStatus
  version: number
  shift_code?: string
  department?: string
  job_title?: string
  hired_on?: string
  terminated_on?: string | null
  full_name?: string
  phone_number?: string
  work_email?: string
  national_id?: string
  account_id?: string
  username?: string
  account_status?: AccountStatus
  locked_until?: string | null
}

export interface EmployeePage {
  items: Employee[]
  next_cursor: string | null
}

export interface EmployeeQuery {
  factory?: string
  status?: EmployeeStatus
  q?: string
  cursor?: string
  limit?: number
}

/** Employee profile and initial account credentials accepted by the public API. */
export interface EmployeeCreateRequest {
  username: string
  password: string
  employee_code: string
  full_name: string
  factory_code: "BD" | "LA"
  shift_code: string
  department: string
  job_title: string
  work_email: string
  phone_number: string
  hired_on: string
  national_id?: string
}

export interface EmployeeUpdateRequest {
  full_name: string
  shift_code: string
  department: string
  job_title: string
  work_email: string
  phone_number: string
  national_id?: string | null
}

export interface ChangeEmployeeStatusRequest {
  status: EmployeeStatus
  reason: string
  terminated_on?: string | null
}

export interface ChangeEmployeeStatusResponse {
  employee_id: string
  status: EmployeeStatus
  revoked: {
    qr_credentials: number
    emergency_tokens: number
  }
}

export interface LoginRequest {
  username: string
  password: string
}

export interface TokenResponse {
  access_token: string
  token_type: "Bearer"
  expires_in: number
}

export interface RoleGrant {
  grant_id: string
  account_id: string
  role_code: RoleCode
  factory_code: string | null
  granted_at: string
  revoked_at?: string | null
}

export interface GrantRoleRequest {
  role_code: RoleCode
  factory_code?: string | null
}

/** The audit draft does not list properties. These names match audit_log; anything else is still shown. */
export interface AuditEntry {
  occurred_at?: string
  action?: string
  actor_role?: string
  reason?: string | null
  changes?: unknown
  request_id?: string
  [key: string]: unknown
}

export interface AuditPage {
  items: AuditEntry[]
  next_cursor: string | null
}

/** Known only when the gateway can say who is logged in. The access token itself does not carry roles. */
export interface Principal {
  /** Server-authoritative factory codes per permission; null means global. */
  permissionFactories?: Partial<Record<Permission, string[] | null>>
  accountId: string
  username: string
  displayName: string
  employeeId: string
  permissions: Permission[]
  /** null means every factory. A code means the directory is limited to that factory. */
  factoryScope: string | null
  roles: { role_code: RoleCode; factory_code: string | null }[]
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly requestId?: string

  constructor(status: number, code: string, message: string, requestId?: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
    this.code = code
    this.requestId = requestId
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}
