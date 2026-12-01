import type { AccountStatus, AuditEntry, EmployeeStatus, RoleCode, RoleGrant } from "../../domain/model"

export interface StoredAccount {
  accountId: string
  username: string
  password?: string
  status: AccountStatus
  failed: number
  lockedUntil: string | null
}

export interface StoredCredential {
  status: "ACTIVE" | "ROTATED" | "REVOKED"
}

export interface StoredToken {
  status: "ISSUED" | "USED" | "REVOKED"
}

export interface StoredEmployee {
  employeeId: string
  employeeCode: string
  factoryCode: "BD" | "LA"
  fullName: string
  workEmail: string | null
  phoneNumber: string | null
  nationalId: string | null
  department: string
  jobTitle: string
  shiftCode: string
  status: EmployeeStatus
  hiredOn: string
  terminatedOn: string | null
  version: number
  account: StoredAccount
  grants: RoleGrant[]
  credentials: StoredCredential[]
  tokens: StoredToken[]
}

export interface Database {
  employees: StoredEmployee[]
  audits: { employeeId: string; entry: AuditEntry }[]
}

const ROLE = (code: RoleCode): RoleCode => code

function grant(
  id: string,
  accountId: string,
  role: RoleCode,
  factory: string | null,
  grantedAt: string,
  revokedAt?: string,
): RoleGrant {
  return {
    grant_id: id,
    account_id: accountId,
    role_code: role,
    factory_code: factory,
    granted_at: grantedAt,
    revoked_at: revokedAt ?? null,
  }
}

function person(input: {
  n: number
  code: string
  factory: "BD" | "LA"
  name: string
  email: string | null
  phone: string | null
  department: string
  title: string
  shift: string
  status: EmployeeStatus
  hired: string
  terminated?: string
  version?: number
  username: string
  accountStatus?: AccountStatus
  failed?: number
  locked?: boolean
  grants: RoleGrant[]
  credentials?: StoredCredential[]
  tokens?: StoredToken[]
}): StoredEmployee {
  const id = `e0000000-0000-4000-8000-${String(input.n).padStart(12, "0")}`
  const accountId = `a0000000-0000-4000-8000-${String(input.n).padStart(12, "0")}`
  return {
    employeeId: id,
    employeeCode: input.code,
    factoryCode: input.factory,
    fullName: input.name,
    workEmail: input.email,
    phoneNumber: input.phone,
    nationalId: null,
    department: input.department,
    jobTitle: input.title,
    shiftCode: input.shift,
    status: input.status,
    hiredOn: input.hired,
    terminatedOn: input.terminated ?? null,
    version: input.version ?? 1,
    account: {
      accountId,
      username: input.username,
      status: input.accountStatus ?? "ACTIVE",
      failed: input.failed ?? 0,
      lockedUntil: input.locked ? new Date(Date.now() + 15 * 60 * 1000).toISOString() : null,
    },
    grants: input.grants,
    credentials: input.credentials ?? [],
    tokens: input.tokens ?? [],
  }
}

/** Sample directory from backend/db/seed/sample_data.sql. Passwords in the sample gateway are all "password". */
export function createDatabase(): Database {
  const at = "2024-06-01T01:00:00.000Z"
  const employees: StoredEmployee[] = [
    person({
      n: 1, code: "TMC-BD-0001", factory: "BD", name: "Nguyễn Văn An", email: "an.nguyen@tmc.vn",
      phone: "0901000001", department: "IT", title: "System Administrator", shift: "OFFICE",
      status: "ACTIVE", hired: "2019-03-01", username: "an.nguyen",
      grants: [
        grant("g0000000-0000-4000-8000-000000000011", "a0000000-0000-4000-8000-000000000001", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000012", "a0000000-0000-4000-8000-000000000001", ROLE("SYS_ADMIN"), null, at),
      ],
    }),
    person({
      n: 2, code: "TMC-BD-0002", factory: "BD", name: "Trần Thị Bình", email: "binh.tran@tmc.vn",
      phone: "0901000002", department: "Human Resources", title: "HR Specialist", shift: "OFFICE",
      status: "ACTIVE", hired: "2020-06-15", username: "binh.tran",
      grants: [
        grant("g0000000-0000-4000-8000-000000000021", "a0000000-0000-4000-8000-000000000002", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000022", "a0000000-0000-4000-8000-000000000002", ROLE("HR_STAFF"), null, at),
      ],
    }),
    person({
      n: 3, code: "TMC-BD-0003", factory: "BD", name: "Ngô Thị Kim", email: "kim.ngo@tmc.vn",
      phone: "0901000003", department: "Board", title: "Deputy Director", shift: "OFFICE",
      status: "ACTIVE", hired: "2015-01-05", username: "kim.ngo",
      grants: [
        grant("g0000000-0000-4000-8000-000000000031", "a0000000-0000-4000-8000-000000000003", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000032", "a0000000-0000-4000-8000-000000000003", ROLE("EXECUTIVE"), null, at),
      ],
    }),
    person({
      n: 4, code: "TMC-BD-0413", factory: "BD", name: "Phạm Thị Dung", email: "dung.pham@tmc.vn",
      phone: "0901000413", department: "Production", title: "Line Supervisor", shift: "SHIFT_A",
      status: "ACTIVE", hired: "2018-09-10", username: "tmc-bd-0413",
      credentials: [{ status: "ACTIVE" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000041", "a0000000-0000-4000-8000-000000000004", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000042", "a0000000-0000-4000-8000-000000000004", ROLE("SUPERVISOR"), "BD", at),
      ],
    }),
    person({
      n: 5, code: "TMC-BD-0050", factory: "BD", name: "Hoàng Văn Em", email: null,
      phone: "0901000050", department: "Security", title: "Security Guard", shift: "SHIFT_B",
      status: "ACTIVE", hired: "2021-02-01", username: "tmc-bd-0050",
      credentials: [{ status: "ACTIVE" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000051", "a0000000-0000-4000-8000-000000000005", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000052", "a0000000-0000-4000-8000-000000000005", ROLE("SECURITY_GUARD"), "BD", at),
      ],
    }),
    person({
      n: 6, code: "TMC-BD-0412", factory: "BD", name: "Lê Văn Cường", email: null,
      phone: "0901000412", department: "Production", title: "Machine Operator", shift: "SHIFT_A",
      status: "ACTIVE", hired: "2022-04-18", username: "tmc-bd-0412",
      credentials: [{ status: "ACTIVE" }],
      tokens: [{ status: "USED" }, { status: "ISSUED" }, { status: "ISSUED" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000061", "a0000000-0000-4000-8000-000000000006", ROLE("EMPLOYEE"), null, at),
        grant("g0000000-0000-4000-8000-000000000062", "a0000000-0000-4000-8000-000000000006", ROLE("SECURITY_GUARD"), "BD", "2025-01-01T01:00:00.000Z", "2025-04-01T01:00:00.000Z"),
      ],
    }),
    person({
      n: 7, code: "TMC-LA-0001", factory: "LA", name: "Võ Thị Phương", email: null,
      phone: "0902000001", department: "Packaging", title: "Packaging Operator", shift: "SHIFT_A",
      status: "ACTIVE", hired: "2023-01-09", username: "tmc-la-0001",
      credentials: [{ status: "ROTATED" }, { status: "ACTIVE" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000071", "a0000000-0000-4000-8000-000000000007", ROLE("EMPLOYEE"), null, at),
      ],
    }),
    person({
      n: 8, code: "TMC-LA-0002", factory: "LA", name: "Đặng Văn Giang", email: null,
      phone: "0902000002", department: "Warehouse", title: "Forklift Driver", shift: "SHIFT_C",
      status: "ON_LEAVE", hired: "2021-11-22", version: 2, username: "tmc-la-0002",
      accountStatus: "LOCKED", failed: 5, locked: true,
      credentials: [{ status: "ACTIVE" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000081", "a0000000-0000-4000-8000-000000000008", ROLE("EMPLOYEE"), null, at),
      ],
    }),
    person({
      n: 9, code: "TMC-LA-0003", factory: "LA", name: "Bùi Thị Hà", email: null,
      phone: "0902000003", department: "Packaging", title: "Quality Inspector", shift: "SHIFT_B",
      status: "SUSPENDED", hired: "2024-05-06", version: 2, username: "tmc-la-0003",
      credentials: [{ status: "REVOKED" }],
      tokens: [{ status: "REVOKED" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000091", "a0000000-0000-4000-8000-000000000009", ROLE("EMPLOYEE"), null, at),
      ],
    }),
    person({
      n: 10, code: "TMC-BD-0099", factory: "BD", name: "Đỗ Văn Inh", email: null,
      phone: "0901000099", department: "Production", title: "Machine Operator", shift: "SHIFT_B",
      status: "TERMINATED", hired: "2020-08-03", terminated: "2026-10-31", version: 2,
      username: "tmc-bd-0099", accountStatus: "DISABLED",
      credentials: [{ status: "REVOKED" }],
      grants: [
        grant("g0000000-0000-4000-8000-000000000101", "a0000000-0000-4000-8000-000000000010", ROLE("EMPLOYEE"), null, at, "2026-10-31T01:00:00.000Z"),
      ],
    }),
  ]

  const audits: Database["audits"] = [
    entry(6, "2026-09-28T02:00:00.000Z", "HR_STAFF", "EMPLOYEE.CREATE", "Tạo hồ sơ", {
      employee_code: { from: null, to: "TMC-BD-0412" },
      national_id: { from: null, to: "***masked***" },
    }),
    entry(7, "2026-11-17T02:00:00.000Z", "EMPLOYEE", "QR_CREDENTIAL.ROTATE", "Scheduled key expiry", {
      status: { from: "ACTIVE", to: "ROTATED" },
      replaced_by: { from: null, to: "k-LA0001-02" },
    }),
    entry(9, "2026-11-24T02:00:00.000Z", "HR_STAFF", "EMPLOYEE.STATUS_CHANGE", "Disciplinary review #DR-2026-118", {
      status: { from: "ACTIVE", to: "SUSPENDED" },
    }),
    entry(9, "2026-11-24T02:00:01.000Z", "HR_STAFF", "QR_CREDENTIAL.REVOKE", "Cascade from employee suspension", {
      status: { from: "ACTIVE", to: "REVOKED" },
    }),
    entry(10, "2026-11-10T02:00:00.000Z", "HR_STAFF", "EMPLOYEE.STATUS_CHANGE", "Resignation", {
      status: { from: "ACTIVE", to: "TERMINATED" },
      terminated_on: { from: null, to: "2026-10-31" },
    }),
    entry(8, "2026-11-28T08:00:00.000Z", undefined, "ACCOUNT.LOCK", "Too many failed logins", {
      status: { from: "ACTIVE", to: "LOCKED" },
      failed_login_count: { from: 4, to: 5 },
    }),
    entry(6, "2026-02-01T02:00:00.000Z", "SYS_ADMIN", "ROLE.REVOKE", "Temporary assignment ended", {
      role: { from: "SECURITY_GUARD", to: null },
    }),
  ]

  return { employees, audits }
}

function entry(
  n: number,
  occurredAt: string,
  actor: string | undefined,
  action: string,
  reason: string,
  changes: unknown,
): Database["audits"][number] {
  return {
    employeeId: `e0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    entry: {
      occurred_at: occurredAt,
      action,
      actor_role: actor,
      reason,
      changes,
    },
  }
}
