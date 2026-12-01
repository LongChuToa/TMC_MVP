import type { EmployeeStatus, Permission, Principal, RoleCode } from "./model"

export const FACTORIES = [
  { code: "BD", name: "Bình Dương" },
  { code: "LA", name: "Long An" },
] as const

export const SHIFT_CODES = ["SHIFT_A", "SHIFT_B", "SHIFT_C", "OFFICE"] as const

export const ROLE_CODES = [
  "EMPLOYEE",
  "SUPERVISOR",
  "SECURITY_GUARD",
  "HR_STAFF",
  "SYS_ADMIN",
  "EXECUTIVE",
] as const satisfies readonly RoleCode[]

/** Role → permission matrix from the M1 database design, §7.4. */
export const ROLE_PERMISSIONS: Record<RoleCode, readonly Permission[]> = {
  EMPLOYEE: ["profile:read_self", "device:register_self", "qr:rotate_self", "qr:emergency_self"],
  SUPERVISOR: ["employee:read", "employee:access_status"],
  SECURITY_GUARD: ["employee:read", "employee:access_status"],
  HR_STAFF: [
    "employee:read",
    "employee:read_pii",
    "employee:create",
    "employee:update",
    "employee:change_status",
    "employee:access_status",
    "device:revoke",
    "qr:revoke",
  ],
  SYS_ADMIN: ["employee:read", "account:manage", "role:assign", "device:revoke", "qr:revoke", "audit:read"],
  EXECUTIVE: ["employee:read", "audit:read"],
}

export const STATUS_LABEL: Record<EmployeeStatus, string> = {
  ACTIVE: "Đang làm",
  ON_LEAVE: "Nghỉ phép",
  SUSPENDED: "Đình chỉ",
  TERMINATED: "Đã nghỉ việc",
}

export const ACCOUNT_LABEL = {
  ACTIVE: "Đang mở",
  LOCKED: "Đang khóa đăng nhập",
  DISABLED: "Đã tắt",
} as const

export const ROLE_LABEL: Record<RoleCode, string> = {
  EMPLOYEE: "Công nhân",
  SUPERVISOR: "Giám sát sản xuất",
  SECURITY_GUARD: "Bảo vệ",
  HR_STAFF: "Nhân sự",
  SYS_ADMIN: "Quản trị hệ thống",
  EXECUTIVE: "Ban lãnh đạo",
}

export const EMPLOYEE_CODE = /^TMC-[A-Z]{2}-\d{4,6}$/

export function factoryName(code: string): string {
  return FACTORIES.find((factory) => factory.code === code)?.name ?? code
}

export function codeMatchesFactory(employeeCode: string, factoryCode: string): boolean {
  return employeeCode.slice(4, 6) === factoryCode
}

/** Show controls only with a known permission, respecting a supplied factory. */
export function allows(principal: Principal | null, permission: Permission, factory?: string): boolean {
  if (!principal?.permissions.includes(permission)) return false
  const scope = principal.permissionFactories?.[permission]
  return !factory || scope === undefined || scope === null || scope.includes(factory)
}

export function nextStatuses(status: EmployeeStatus): EmployeeStatus[] {
  switch (status) {
    case "ACTIVE":
      return ["ON_LEAVE", "SUSPENDED", "TERMINATED"]
    case "ON_LEAVE":
      return ["ACTIVE", "SUSPENDED", "TERMINATED"]
    case "SUSPENDED":
      return ["ACTIVE", "TERMINATED"]
    case "TERMINATED":
      return []
  }
}

/** Local reading of the gate rule. The portal does not call the Edge. */
export function gateReading(status: EmployeeStatus): { allowed: boolean; text: string } {
  switch (status) {
    case "ACTIVE":
      return {
        allowed: true,
        text: "Cổng có thể cho vào nếu khóa QR còn hiệu lực. Việc quét xảy ra trên Edge, không đi qua màn hình này.",
      }
    case "ON_LEAVE":
      return {
        allowed: false,
        text: "Máy và khóa QR được giữ. Cổng vẫn từ chối. Hết phép thì không phải đăng ký điện thoại lại.",
      }
    case "SUSPENDED":
      return {
        allowed: false,
        text: "Khóa QR và token khẩn cấp bị thu hồi. Tài khoản vẫn đăng nhập được. Khi trở lại Đang làm, nhân viên phải đăng ký điện thoại lại.",
      }
    case "TERMINATED":
      return {
        allowed: false,
        text: "Máy, khóa QR và token bị thu hồi, tài khoản bị tắt, role bị gỡ. Trạng thái này không đổi lại được.",
      }
  }
}

export function describeChanges(changes: unknown): string {
  if (!changes || typeof changes !== "object") return ""
  return Object.entries(changes as Record<string, unknown>)
    .map(([key, value]) => {
      if (value && typeof value === "object" && "from" in value && "to" in value) {
        const pair = value as { from: unknown; to: unknown }
        if (show(pair.from) === "∅" && show(pair.to) === "∅") return ""
        return `${key}: ${show(pair.from)} → ${show(pair.to)}`
      }
      return `${key}: ${show(value)}`
    })
    .filter((line) => line.length > 0)
    .join(" · ")
}

function show(value: unknown): string {
  if (value === null || value === undefined || value === "") return "∅"
  return String(value)
}

export function formatWhen(iso?: string | null): string {
  if (!iso) return "—"
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat("vi-VN", {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date)
}
