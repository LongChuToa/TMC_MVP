import type { ReactNode } from "react"
import { isApiError } from "../domain/model"
import { STATUS_LABEL } from "../domain/rules"
import type { EmployeeStatus } from "../domain/model"

export function ErrorBanner({ error }: { error: unknown }) {
  if (!error) return null
  if (!isApiError(error)) {
    return <p className="banner bad">Không thực hiện được.</p>
  }
  return (
    <p className="banner bad" role="alert">
      <strong>{error.code}</strong>
      <span>{error.message}</span>
    </p>
  )
}

export function InfoBanner({ children }: { children: ReactNode }) {
  return <p className="banner info">{children}</p>
}

export function StatusChip({ status }: { status: EmployeeStatus }) {
  return <span className={`chip status-${status}`}>{STATUS_LABEL[status]}</span>
}

export function Denied({ children }: { children: ReactNode }) {
  return (
    <section className="panel denied">
      <h2>Ngoài quyền của tài khoản này</h2>
      <p>{children}</p>
    </section>
  )
}
