import { useEffect, useMemo, useState } from "react"
import { Link, useParams } from "react-router-dom"
import type { AuditPage, Employee, EmployeeStatus, RoleGrant } from "../domain/model"
import {
  ACCOUNT_LABEL,
  FACTORIES,
  ROLE_CODES,
  ROLE_LABEL,
  STATUS_LABEL,
  allows,
  describeChanges,
  factoryName,
  formatWhen,
  gateReading,
  nextStatuses,
} from "../domain/rules"
import { useSession } from "../app/session"
import { ErrorBanner, InfoBanner, StatusChip } from "./ui"

export function EmployeeDetailPage() {
  const { id = "" } = useParams()
  const { api, token, principal } = useSession()
  const [employee, setEmployee] = useState<Employee | null>(null)
  const [etag, setEtag] = useState("")
  const [error, setError] = useState<unknown>(null)
  const [notice, setNotice] = useState("")
  const [loading, setLoading] = useState(true)
  const [logKey, setLogKey] = useState(0)

  function reload() {
    if (!token) return Promise.resolve()
    return api.getEmployee(id, token).then((record) => {
      setEmployee(record.employee)
      setEtag(record.etag)
    })
  }

  useEffect(() => {
    if (!token || !allows(principal, "employee:read")) return
    let cancelled = false
    setLoading(true)
    setError(null)
    api
      .getEmployee(id, token)
      .then((record) => {
        if (cancelled) return
        setEmployee(record.employee)
        setEtag(record.etag)
      })
      .catch((caught) => {
        if (!cancelled) setError(caught)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [api, token, principal, id])

  if (!allows(principal, "employee:read")) {
    return <DeniedText>Tài khoản này không xem hồ sơ trên cổng quản trị.</DeniedText>
  }

  const gate = employee ? gateReading(employee.status) : null

  return (
    <section className="page">
      <p className="crumb">
        <Link to="/employees">Danh bạ</Link>
        <span>/</span>
        {employee?.employee_code ?? "Hồ sơ"}
      </p>
      <ErrorBanner error={error} />
      {notice ? <InfoBanner>{notice}</InfoBanner> : null}
      {loading && !employee ? <p className="hint">Đang tải hồ sơ…</p> : null}
      {employee ? (
        <>
          <header className="page-head">
            <div>
              <p className="eyebrow">{factoryName(employee.factory_code)} · phiên bản {etag}</p>
              <h1>{employee.full_name ?? employee.employee_code}</h1>
              <p className="sub">
                {employee.employee_code}
                {employee.job_title ? ` · ${employee.job_title}` : ""}
                {employee.department ? ` · ${employee.department}` : ""}
              </p>
            </div>
            <StatusChip status={employee.status} />
          </header>
          {gate ? <p className={gate.allowed ? "banner ok" : "banner warn"}>{gate.text}</p> : null}
          <div className="split">
            <section className="panel">
              <h2>Hồ sơ</h2>
              <dl className="facts">
                <Fact label="Ca" value={employee.shift_code} />
                <Fact label="Ngày vào" value={employee.hired_on} />
                <Fact label="Ngày nghỉ việc" value={employee.terminated_on || "—"} />
                <Fact label="Họ tên" value={employee.full_name ?? "Không được trả về"} />
                <Fact label="Email" value={employee.work_email ?? "Không được trả về"} />
                <Fact label="Điện thoại" value={employee.phone_number ?? "Không được trả về"} />
                <Fact label="CCCD" value={employee.national_id ?? "Không được trả về"} />
              </dl>
              {allows(principal, "employee:update", employee.factory_code) && employee.status !== "TERMINATED" ? (
                <Link className="text-link" to={`/employees/${employee.employee_id}/edit`}>
                  Sửa hồ sơ
                </Link>
              ) : null}
              {api.capabilities.canSimulateConflict && allows(principal, "employee:update") ? (
                <button
                  type="button"
                  className="ghost"
                  onClick={() => {
                    if (!token) return
                    void api.simulateExternalUpdate(employee.employee_id, token).then(() => {
                      setNotice("Đã có một phiên khác sửa hồ sơ này. ETag trên màn hình vẫn là bản cũ. Lệnh tiếp theo sẽ bị từ chối.")
                    })
                  }}
                >
                  Giả lập người khác vừa sửa
                </button>
              ) : null}
            </section>
            <StatusPanel
              employee={employee}
              etag={etag}
              onChanged={async (message) => {
                setNotice(message)
                await reload()
              }}
              onConflict={async () => {
                await reload()
                setNotice("Hồ sơ vừa được người khác sửa. Đã tải bản mới, hãy gửi lại.")
              }}
            />
          </div>
          <div className="split">
            <AccountPanel
              employee={employee}
              onChanged={async () => {
                await reload()
                setLogKey((value) => value + 1)
              }}
            />
            <RolePanel employee={employee} onChanged={() => setLogKey((value) => value + 1)} />
          </div>
          <AuditPanel key={`${employee.employee_id}-${logKey}`} employeeId={employee.employee_id} factoryCode={employee.factory_code} />
        </>
      ) : null}
    </section>
  )
}

function Fact({ label, value }: { label: string; value?: string | null }) {
  return (
    <>
      <dt>{label}</dt>
      <dd>{value || "—"}</dd>
    </>
  )
}

function DeniedText({ children }: { children: string }) {
  return (
    <section className="panel denied">
      <h2>Ngoài quyền của tài khoản này</h2>
      <p>{children}</p>
    </section>
  )
}

function StatusPanel({
  employee,
  etag,
  onChanged,
  onConflict,
}: {
  employee: Employee
  etag: string
  onChanged: (message: string) => Promise<void>
  onConflict: () => Promise<void>
}) {
  const { api, token, principal } = useSession()
  const options = nextStatuses(employee.status)
  const [status, setStatus] = useState<EmployeeStatus>(options[0] ?? employee.status)
  const [reason, setReason] = useState("")
  const [terminatedOn, setTerminatedOn] = useState("")
  const [error, setError] = useState<unknown>(null)
  const [pending, setPending] = useState(false)
  const signature = `${employee.employee_id}|${etag}|${status}|${reason}|${terminatedOn}`
  const idempotencyKey = useMemo(() => crypto.randomUUID(), [signature])

  useEffect(() => {
    setStatus(options[0] ?? employee.status)
  }, [employee.employee_id, employee.status, employee.version])

  if (!allows(principal, "employee:change_status", employee.factory_code)) {
    return (
      <section className="panel">
        <h2>Trạng thái</h2>
        <p className="hint">Đổi trạng thái thuộc quyền nhân sự. Tài khoản này chỉ xem.</p>
      </section>
    )
  }

  if (options.length === 0) {
    return (
      <section className="panel">
        <h2>Trạng thái</h2>
        <p className="hint">Đã nghỉ việc là trạng thái cuối. Không còn lệnh đổi nào.</p>
      </section>
    )
  }

  return (
    <section className="panel">
      <h2>Đổi trạng thái</h2>
      <p className="hint">Lệnh gửi kèm ETag {etag}. Nếu version không khớp, server trả 409 và không ghi gì.</p>
      <form
        onSubmit={(event) => {
          event.preventDefault()
          if (!token) return
          setPending(true)
          setError(null)
          void api
            .changeStatus(
              employee.employee_id,
              {
                status,
                reason: reason.trim(),
                terminated_on: status === "TERMINATED" ? terminatedOn : null,
              },
              etag,
              idempotencyKey,
              token,
            )
            .then(async (result) => {
              const revoked = `Thu hồi ${result.revoked.qr_credentials} khóa QR và ${result.revoked.emergency_tokens} token khẩn cấp.`
              setReason("")
              await onChanged(`${STATUS_LABEL[result.status]}. ${revoked}`)
            })
            .catch(async (caught) => {
              setError(caught)
              if (caught && typeof caught === "object" && "code" in caught && caught.code === "VERSION_CONFLICT") {
                await onConflict()
              }
            })
            .finally(() => setPending(false))
        }}
      >
        <label>
          Trạng thái mới
          <select value={status} onChange={(event) => setStatus(event.target.value as EmployeeStatus)}>
            {options.map((item) => (
              <option key={item} value={item}>
                {STATUS_LABEL[item]}
              </option>
            ))}
          </select>
        </label>
        {status === "TERMINATED" ? (
          <label>
            Ngày nghỉ việc
            <input type="date" value={terminatedOn} required onChange={(event) => setTerminatedOn(event.target.value)} />
          </label>
        ) : null}
        <label>
          Lý do
          <textarea value={reason} required onChange={(event) => setReason(event.target.value)} />
        </label>
        <ErrorBanner error={error} />
        <button className="primary" type="submit" disabled={pending || !reason.trim()}>
          {pending ? "Đang ghi…" : "Ghi trạng thái"}
        </button>
      </form>
    </section>
  )
}

function AccountPanel({ employee, onChanged }: { employee: Employee; onChanged: () => Promise<void> }) {
  const { api, token, principal } = useSession()
  const [error, setError] = useState<unknown>(null)
  const [pending, setPending] = useState(false)
  if (!employee.account_id) {
    return (
      <section className="panel">
        <h2>Tài khoản</h2>
        <p className="hint">Phản hồi chưa có account_id, nên cổng chưa mở khóa hoặc gán role từ hồ sơ này.</p>
      </section>
    )
  }
  const locked = employee.account_status === "LOCKED"
  return (
    <section className="panel">
      <h2>Tài khoản đăng nhập</h2>
      <dl className="facts">
        <Fact label="Username" value={employee.username} />
        <Fact label="Trạng thái" value={employee.account_status ? ACCOUNT_LABEL[employee.account_status] : "—"} />
        <Fact label="Khóa đến" value={employee.locked_until ? formatWhen(employee.locked_until) : "—"} />
      </dl>
      {employee.account_status === "DISABLED" ? (
        <p className="hint">Tài khoản tắt khi nhân viên nghỉ việc. Thao tác mở khóa chỉ dành cho tài khoản đang bị khóa đăng nhập.</p>
      ) : null}
      {allows(principal, "account:manage", employee.factory_code) && locked ? (
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!token || !employee.account_id) return
            setPending(true)
            setError(null)
            void api
              .unlockAccount(employee.account_id, crypto.randomUUID(), token)
              .then(() => onChanged())
              .catch(setError)
              .finally(() => setPending(false))
          }}
        >
          <ErrorBanner error={error} />
          <button className="primary" type="submit" disabled={pending}>
            {pending ? "Đang mở…" : "Mở khóa đăng nhập"}
          </button>
        </form>
      ) : null}
      {!allows(principal, "account:manage", employee.factory_code) && locked ? (
        <p className="hint">Tài khoản đang khóa. Chỉ quản trị hệ thống được mở khóa.</p>
      ) : null}
    </section>
  )
}

function RolePanel({ employee, onChanged }: { employee: Employee; onChanged: () => void }) {
  const { api, token, principal } = useSession()
  const [grants, setGrants] = useState<RoleGrant[]>([])
  const [role, setRole] = useState<(typeof ROLE_CODES)[number]>("SUPERVISOR")
  const assignScope = principal?.permissionFactories?.["role:assign"]
  const [factory, setFactory] = useState(assignScope?.[0] ?? "")
  const [error, setError] = useState<unknown>(null)
  const [pending, setPending] = useState(false)

  useEffect(() => {
    if (!token || !employee.account_id || !api.capabilities.listsRoleGrants || !allows(principal, "role:assign", employee.factory_code)) return
    let cancelled = false
    api
      .listRoleGrants(employee.account_id, token)
      .then((rows) => {
        if (!cancelled) setGrants(rows)
      })
      .catch((caught) => {
        if (!cancelled) setError(caught)
      })
    return () => {
      cancelled = true
    }
  }, [api, token, principal, employee.account_id])

  if (!allows(principal, "role:assign", employee.factory_code)) {
    return (
      <section className="panel">
        <h2>Role</h2>
        <p className="hint">Gán và gỡ role thuộc quản trị hệ thống. Nhân sự không làm việc này.</p>
      </section>
    )
  }

  return (
    <section className="panel">
      <h2>Role</h2>
      {!api.capabilities.listsRoleGrants ? (
        <p className="hint">API công khai có lệnh gán và gỡ, chưa có lệnh liệt kê. Danh sách dưới đây chỉ gồm role vừa gán trong phiên này.</p>
      ) : null}
      <ul className="grants">
        {grants.map((grant) => (
          <li key={grant.grant_id}>
            <span>
              <strong>{ROLE_LABEL[grant.role_code]}</strong>
              {grant.factory_code ? ` · ${factoryName(grant.factory_code)}` : " · mọi nhà máy"}
              {grant.revoked_at ? ` · đã gỡ ${formatWhen(grant.revoked_at)}` : ""}
            </span>
            {!grant.revoked_at && grant.role_code !== "EMPLOYEE" ? (
              <button
                type="button"
                onClick={() => {
                  if (!token || !employee.account_id) return
                  const accountId = employee.account_id
                  setError(null)
                  void api
                    .revokeRole(accountId, grant.grant_id, token)
                    .then(() => {
                      if (!api.capabilities.listsRoleGrants) {
                        setGrants((current) =>
                          current.map((item) =>
                            item.grant_id === grant.grant_id
                              ? { ...item, revoked_at: new Date().toISOString() }
                              : item,
                          ),
                        )
                        return null
                      }
                      return api.listRoleGrants(accountId, token)
                    })
                    .then((rows) => {
                      if (rows) setGrants(rows)
                      onChanged()
                    })
                    .catch(setError)
                }}
              >
                Gỡ
              </button>
            ) : null}
          </li>
        ))}
      </ul>
      {employee.account_status === "DISABLED" ? (
        <p className="hint">Tài khoản đã tắt, không gán role mới.</p>
      ) : (
        <form
          className="inline-form"
          onSubmit={(event) => {
            event.preventDefault()
            if (!token || !employee.account_id) return
            setPending(true)
            setError(null)
            void api
              .grantRole(
                employee.account_id,
                { role_code: role, factory_code: factory || null },
                crypto.randomUUID(),
                token,
              )
              .then((created) => {
                if (!api.capabilities.listsRoleGrants || !employee.account_id) {
                  setGrants((current) => [...current, created])
                  return null
                }
                return api.listRoleGrants(employee.account_id, token)
              })
              .then((rows) => {
                if (rows) setGrants(rows)
                onChanged()
              })
              .catch(setError)
              .finally(() => setPending(false))
          }}
        >
          <label>
            Role
            <select value={role} onChange={(event) => setRole(event.target.value as (typeof ROLE_CODES)[number])}>
              {ROLE_CODES.filter((item) => item !== "EMPLOYEE").map((item) => (
                <option key={item} value={item}>
                  {ROLE_LABEL[item]}
                </option>
              ))}
            </select>
          </label>
          <label>
            Phạm vi
            <select value={factory} onChange={(event) => setFactory(event.target.value)}>
              {assignScope == null ? <option value="">Mọi nhà máy</option> : null}
              {FACTORIES.filter((item) => allows(principal, "role:assign", item.code)).map((item) => (
                <option key={item.code} value={item.code}>
                  {item.name}
                </option>
              ))}
            </select>
          </label>
          <button className="primary" type="submit" disabled={pending}>
            Gán
          </button>
        </form>
      )}
      <p className="hint">Role Công nhân đi cùng mọi tài khoản và không gỡ từ cổng này. Để trống phạm vi nghĩa là mọi nhà máy.</p>
      <ErrorBanner error={error} />
    </section>
  )
}

function AuditPanel({ employeeId, factoryCode }: { employeeId: string; factoryCode: string }) {
  const { api, token, principal } = useSession()
  const [page, setPage] = useState<AuditPage | null>(null)
  const [cursor, setCursor] = useState<string | undefined>()
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    if (!token || !allows(principal, "audit:read", factoryCode)) return
    let cancelled = false
    api
      .listAudit(employeeId, { cursor, limit: 8 }, token)
      .then((next) => {
        if (cancelled) return
        setPage((current) => (cursor && current ? { items: [...current.items, ...next.items], next_cursor: next.next_cursor } : next))
      })
      .catch((caught) => {
        if (!cancelled) setError(caught)
      })
    return () => {
      cancelled = true
    }
  }, [api, token, principal, employeeId, factoryCode, cursor])

  if (!allows(principal, "audit:read", factoryCode)) {
    return (
      <section className="panel">
        <h2>Nhật ký</h2>
        <p className="hint">Nhật ký dành cho quản trị hệ thống và ban lãnh đạo.</p>
      </section>
    )
  }

  return (
    <section className="panel">
      <h2>Nhật ký</h2>
      <ErrorBanner error={error} />
      <ul className="audit">
        {page?.items.map((item, index) => (
          <li key={`${item.occurred_at}-${item.action}-${index}`}>
            <div>
              <strong>{item.action ?? "Sự kiện"}</strong>
              <span>{formatWhen(typeof item.occurred_at === "string" ? item.occurred_at : undefined)}</span>
            </div>
            <p>{[item.actor_role, item.reason].filter(Boolean).join(" · ") || "—"}</p>
            {describeChanges(item.changes) ? <p className="changes">{describeChanges(item.changes)}</p> : null}
            {!item.action && !item.occurred_at ? <pre>{JSON.stringify(item, null, 2)}</pre> : null}
          </li>
        ))}
      </ul>
      {page && page.items.length === 0 ? <p className="hint">Chưa có dòng nhật ký.</p> : null}
      {page?.next_cursor ? (
        <button type="button" onClick={() => setCursor(page.next_cursor ?? undefined)}>
          Xem thêm
        </button>
      ) : null}
    </section>
  )
}
