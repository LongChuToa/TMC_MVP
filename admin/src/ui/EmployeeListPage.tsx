import { useEffect, useState } from "react"
import { Link, useSearchParams } from "react-router-dom"
import type { EmployeePage, EmployeeStatus } from "../domain/model"
import { FACTORIES, STATUS_LABEL, allows, factoryName } from "../domain/rules"
import { useSession } from "../app/session"
import { Denied, ErrorBanner, StatusChip } from "./ui"

const LIMIT = 5

export function EmployeeListPage() {
  const { api, token, principal } = useSession()
  const [params, setParams] = useSearchParams()
  const factory = params.get("factory") ?? ""
  const status = (params.get("status") ?? "") as EmployeeStatus | ""
  const q = params.get("q") ?? ""
  const cursor = params.get("cursor") ?? ""
  const [draftQ, setDraftQ] = useState(q)
  const filterKey = `${factory}|${status}|${q}`
  const [history, setHistory] = useState<{ key: string; cursors: string[] }>({ key: filterKey, cursors: [] })
  const cursors = history.key === filterKey ? history.cursors : []
  const [page, setPage] = useState<EmployeePage | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    setDraftQ(q)
  }, [q])

  useEffect(() => {
    if (!token || !allows(principal, "employee:read")) return
    let cancelled = false
    setLoading(true)
    setError(null)
    api
      .listEmployees(
        {
          factory: factory || undefined,
          status: status || undefined,
          q: q || undefined,
          cursor: cursor || undefined,
          limit: LIMIT,
        },
        token,
      )
      .then((next) => {
        if (!cancelled) setPage(next)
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
  }, [api, token, principal, factory, status, q, cursor])

  if (!allows(principal, "employee:read")) {
    return (
      <Denied>
        Tài khoản công nhân dùng ứng dụng điện thoại để hiện mã QR. Cổng quản trị không mở danh bạ cho tài khoản này.
      </Denied>
    )
  }

  function write(next: { factory?: string; status?: string; q?: string; cursor?: string | null }) {
    const following = new URLSearchParams(params)
    setPair(following, "factory", next.factory)
    setPair(following, "status", next.status)
    setPair(following, "q", next.q)
    if ("cursor" in next) {
      if (next.cursor) following.set("cursor", next.cursor)
      else following.delete("cursor")
    }
    setParams(following)
  }

  const seeNames = principal ? principal.permissions.includes("employee:read_pii") : null

  return (
    <section className="page">
      <header className="page-head">
        <div>
          <p className="eyebrow">M1 · Danh bạ</p>
          <h1>Nhân viên</h1>
        </div>
      </header>
      <p className="lede">
        {seeNames === false
          ? "Danh bạ có họ tên. Điện thoại, email và CCCD chỉ được trả về khi có quyền xem dữ liệu cá nhân tại nhà máy tương ứng."
          : seeNames
            ? "Bạn đang xem cả họ tên và thông tin liên hệ."
            : "Cột họ tên hiện khi server trả các trường đó về."}
        {principal?.factoryScope ? ` Phạm vi nhà máy: ${factoryName(principal.factoryScope)}.` : ""}
      </p>
      <form
        className="filters"
        onSubmit={(event) => {
          event.preventDefault()
          write({ factory, status, q: draftQ.trim(), cursor: null })
        }}
      >
        <label>
          Nhà máy
          <select
            value={factory}
            onChange={(event) => write({ factory: event.target.value, status, q, cursor: null })}
          >
            <option value="">Cả hai</option>
            {FACTORIES.map((item) => (
              <option key={item.code} value={item.code}>
                {item.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Trạng thái
          <select
            value={status}
            onChange={(event) => write({ factory, status: event.target.value, q, cursor: null })}
          >
            <option value="">Tất cả</option>
            {(Object.keys(STATUS_LABEL) as EmployeeStatus[]).map((item) => (
              <option key={item} value={item}>
                {STATUS_LABEL[item]}
              </option>
            ))}
          </select>
        </label>
        <label className="grow">
          Tìm mã, tên hoặc email
          <input value={draftQ} onChange={(event) => setDraftQ(event.target.value)} placeholder="TMC-BD hoặc Cường" />
        </label>
        <button type="submit">Lọc</button>
      </form>
      <ErrorBanner error={error} />
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Mã</th>
              <th>Nhân viên</th>
              <th>Nhà máy</th>
              <th>Ca</th>
              <th>Trạng thái</th>
            </tr>
          </thead>
          <tbody>
            {page?.items.map((employee) => (
              <tr key={employee.employee_id}>
                <td>
                  <Link to={`/employees/${employee.employee_id}`}>{employee.employee_code}</Link>
                </td>
                <td>{employee.full_name ?? "Ẩn"}</td>
                <td>{factoryName(employee.factory_code)}</td>
                <td>{employee.shift_code ?? "—"}</td>
                <td>
                  <StatusChip status={employee.status} />
                </td>
              </tr>
            ))}
            {!loading && page && page.items.length === 0 ? (
              <tr>
                <td colSpan={5} className="empty">
                  Không có hồ sơ khớp bộ lọc.
                </td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </div>
      <div className="pager">
        <button
          type="button"
          disabled={cursors.length === 0 || loading}
          onClick={() => {
            const previous = cursors[cursors.length - 1] ?? ""
            setHistory({ key: filterKey, cursors: cursors.slice(0, -1) })
            write({ factory, status, q, cursor: previous || null })
          }}
        >
          Trang trước
        </button>
        <button
          type="button"
          disabled={!page?.next_cursor || loading}
          onClick={() => {
            if (!page?.next_cursor) return
            setHistory({ key: filterKey, cursors: [...cursors, cursor] })
            write({ factory, status, q, cursor: page.next_cursor })
          }}
        >
          {loading ? "Đang tải…" : "Trang sau"}
        </button>
      </div>
    </section>
  )
}

function setPair(params: URLSearchParams, key: string, value: string | undefined) {
  if (value === undefined) return
  if (value) params.set(key, value)
  else params.delete(key)
}
