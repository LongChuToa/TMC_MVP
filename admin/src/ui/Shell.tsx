import { NavLink, Navigate, Outlet } from "react-router-dom"
import { allows, ROLE_LABEL, factoryName } from "../domain/rules"
import { useSession } from "../app/session"
import { ErrorBanner } from "./ui"

export function RequireAuth() {
  const { token, ready } = useSession()
  if (!ready) return <p className="booting">Đang khôi phục phiên…</p>
  if (!token) return <Navigate to="/login" replace />
  return <Outlet />
}

export function Shell() {
  const { api, principal, logout, error } = useSession()
  const duty = principal?.roles.find((role) => role.role_code !== "EMPLOYEE")
  const scope = principal?.factoryScope

  return (
    <div className="shell">
      <aside className="rail">
        <div className="brand">
          <span>TMC</span>
          <strong>Cổng quản trị</strong>
        </div>
        <nav>
          <NavLink to="/employees" end>
            Danh bạ nhân viên
          </NavLink>
          {allows(principal, "employee:create") ? <NavLink to="/employees/new">Thêm nhân viên</NavLink> : null}
        </nav>
        <div className="rail-foot">
          <p className="who">{principal?.displayName ?? "Phiên làm việc"}</p>
          <p className="duty">
            {duty ? ROLE_LABEL[duty.role_code] : principal ? ROLE_LABEL.EMPLOYEE : "Quyền do server quyết định"}
            {scope ? ` · ${factoryName(scope)}` : ""}
          </p>
          <p className="mode">{api.capabilities.mode === "mock" ? "Dữ liệu mẫu" : "API thật"}</p>
          <button type="button" onClick={() => void logout()}>
            Đăng xuất
          </button>
        </div>
      </aside>
      <div className="workspace">
        <ErrorBanner error={error} />
        <Outlet />
      </div>
    </div>
  )
}
