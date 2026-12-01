import { useEffect, useMemo, useState } from "react"
import { Link, useNavigate, useParams } from "react-router-dom"
import { isApiError, type EmployeeCreateRequest, type EmployeeUpdateRequest } from "../domain/model"
import { EMPLOYEE_CODE, FACTORIES, SHIFT_CODES, allows, codeMatchesFactory } from "../domain/rules"
import { useSession } from "../app/session"
import { Denied, ErrorBanner } from "./ui"

const EMPTY: EmployeeCreateRequest = {
  username: "",
  password: "",
  employee_code: "",
  full_name: "",
  factory_code: "BD",
  shift_code: "SHIFT_A",
  department: "",
  job_title: "",
  work_email: "",
  phone_number: "",
  hired_on: "",
  national_id: "",
}

export function EmployeeFormPage({ mode }: { mode: "create" | "edit" }) {
  const { id = "" } = useParams()
  const navigate = useNavigate()
  const { api, token, principal } = useSession()
  const [form, setForm] = useState<EmployeeCreateRequest>(() => ({
    ...EMPTY,
    factory_code: FACTORIES.find((factory) => allows(principal, "employee:create", factory.code))?.code ?? "BD",
  }))
  const [etag, setEtag] = useState("")
  const [error, setError] = useState<unknown>(null)
  const [pending, setPending] = useState(false)
  const needed = mode === "create" ? "employee:create" : "employee:update"
  const signature = JSON.stringify({ mode, id, etag, form })
  const idempotencyKey = useMemo(() => crypto.randomUUID(), [signature])

  useEffect(() => {
    if (mode !== "edit" || !token || !allows(principal, "employee:update")) return
    let cancelled = false
    api
      .getEmployee(id, token)
      .then((record) => {
        if (cancelled) return
        setEtag(record.etag)
        setForm({
          username: "",
          password: "",
          employee_code: record.employee.employee_code,
          full_name: record.employee.full_name ?? "",
          factory_code: record.employee.factory_code === "LA" ? "LA" : "BD",
          shift_code: record.employee.shift_code ?? "SHIFT_A",
          department: record.employee.department ?? "",
          job_title: record.employee.job_title ?? "",
          work_email: record.employee.work_email ?? "",
          phone_number: record.employee.phone_number ?? "",
          hired_on: record.employee.hired_on ?? "",
          national_id: record.employee.national_id ?? "",
        })
      })
      .catch((caught) => {
        if (!cancelled) setError(caught)
      })
    return () => {
      cancelled = true
    }
  }, [api, token, principal, mode, id])

  if (!allows(principal, needed, form.factory_code)) {
    return (
      <Denied>
        {mode === "create"
          ? "Chỉ nhân sự được tạo hồ sơ mới."
          : "Chỉ nhân sự được sửa hồ sơ."}
      </Denied>
    )
  }

  function update<K extends keyof EmployeeCreateRequest>(key: K, value: EmployeeCreateRequest[K]) {
    setForm((current) => ({ ...current, [key]: value }))
  }

  const problem = validate(form, mode)

  return (
    <section className="page narrow">
      <p className="crumb">
        <Link to="/employees">Danh bạ</Link>
        <span>/</span>
        {mode === "create" ? "Thêm" : form.employee_code || "Sửa"}
      </p>
      <header className="page-head">
        <div>
          <p className="eyebrow">{mode === "create" ? "Tạo hồ sơ và tài khoản" : `Sửa · ETag ${etag}`}</p>
          <h1>{mode === "create" ? "Nhân viên mới" : "Sửa hồ sơ"}</h1>
        </div>
      </header>
      <p className="lede">
        {mode === "create"
          ? "Một lệnh tạo hồ sơ, tài khoản đăng nhập và role Công nhân. Ca làm việc là mã do module quản trị hệ thống sở hữu; cổng này chỉ ghi mã đó lên hồ sơ."
          : "Mã nhân viên và nhà máy không đổi ở lệnh này. Nếu người khác vừa sửa, server từ chối và cổng tải lại bản mới."}
      </p>
      <form
        className="stack-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (!token || problem) return
          setPending(true)
          setError(null)
          const run = mode === "create" ? submitCreate() : submitEdit()
          void run.catch(async (caught) => {
            setError(caught)
            if (mode === "edit" && isApiError(caught) && caught.code === "VERSION_CONFLICT") {
              const fresh = await api.getEmployee(id, token)
              setEtag(fresh.etag)
              setForm((current) => ({
                ...current,
                full_name: fresh.employee.full_name ?? current.full_name,
                work_email: fresh.employee.work_email ?? current.work_email,
                phone_number: fresh.employee.phone_number ?? current.phone_number,
                shift_code: fresh.employee.shift_code ?? current.shift_code,
                department: fresh.employee.department ?? current.department,
                job_title: fresh.employee.job_title ?? current.job_title,
                national_id: fresh.employee.national_id ?? "",
              }))
            }
          }).finally(() => setPending(false))
        }}
      >
        <div className="form-grid">
          {mode === "create" ? (
            <>
              <label>
                Tên đăng nhập
                <input value={form.username} autoComplete="off" maxLength={64} required
                  onChange={(event) => update("username", event.target.value)} />
              </label>
              <label>
                Mật khẩu ban đầu
                <input type="password" value={form.password} autoComplete="new-password" minLength={12} maxLength={1024} required
                  onChange={(event) => update("password", event.target.value)} />
              </label>
            </>
          ) : null}
          <label>
            Mã nhân viên
            <input
              value={form.employee_code}
              disabled={mode === "edit"}
              placeholder="TMC-BD-0412"
              onChange={(event) => update("employee_code", event.target.value.toUpperCase())}
            />
          </label>
          <label>
            Nhà máy
            <select
              value={form.factory_code}
              disabled={mode === "edit"}
              onChange={(event) => update("factory_code", event.target.value as "BD" | "LA")}
            >
              {FACTORIES.filter((factory) => mode === "edit" || allows(principal, "employee:create", factory.code)).map((factory) => (
                <option key={factory.code} value={factory.code}>
                  {factory.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            Họ tên
            <input value={form.full_name} onChange={(event) => update("full_name", event.target.value)} />
          </label>
          <label>
            Email công việc
            <input type="email" value={form.work_email} onChange={(event) => update("work_email", event.target.value)} />
          </label>
          <label>
            Điện thoại
            <input value={form.phone_number} onChange={(event) => update("phone_number", event.target.value)} />
          </label>
          <label>
            CCCD
            <input value={form.national_id ?? ""} onChange={(event) => update("national_id", event.target.value)} />
          </label>
          <label>
            Bộ phận
            <input value={form.department} onChange={(event) => update("department", event.target.value)} />
          </label>
          <label>
            Vị trí
            <input value={form.job_title} onChange={(event) => update("job_title", event.target.value)} />
          </label>
          <label>
            Ca
            <select value={form.shift_code} onChange={(event) => update("shift_code", event.target.value)}>
              {SHIFT_CODES.map((shift) => (
                <option key={shift} value={shift}>
                  {shift}
                </option>
              ))}
            </select>
          </label>
          <label>
            Ngày vào
            <input
              type="date"
              value={form.hired_on}
              disabled={mode === "edit"}
              onChange={(event) => update("hired_on", event.target.value)}
            />
          </label>
        </div>
        {problem ? <p className="hint">{problem}</p> : null}
        {mode === "create" ? (
          <p className="hint">
            Tài khoản được tạo cùng hồ sơ bằng tên đăng nhập và mật khẩu ban đầu bạn nhập.
            Mật khẩu cần ít nhất 12 ký tự; bàn giao riêng cho nhân viên.
          </p>
        ) : null}
        <ErrorBanner error={error} />
        <div className="form-actions">
          <button className="primary" type="submit" disabled={pending || Boolean(problem)}>
            {pending ? "Đang ghi…" : mode === "create" ? "Tạo hồ sơ" : "Lưu hồ sơ"}
          </button>
          <Link to={mode === "edit" ? `/employees/${id}` : "/employees"}>Hủy</Link>
        </div>
      </form>
    </section>
  )

  function submitCreate() {
    if (!token) return Promise.resolve()
    const body: EmployeeCreateRequest = {
      ...form,
      username: form.username.trim(),
      employee_code: form.employee_code.trim().toUpperCase(),
      national_id: form.national_id?.trim() || undefined,
    }
    return api.createEmployee(body, idempotencyKey, token).then((created) => {
      navigate(`/employees/${created.employee_id}`)
    })
  }

  function submitEdit() {
    if (!token) return Promise.resolve()
    const body: EmployeeUpdateRequest = {
      full_name: form.full_name.trim(),
      shift_code: form.shift_code,
      department: form.department.trim(),
      job_title: form.job_title.trim(),
      work_email: form.work_email.trim(),
      phone_number: form.phone_number.trim(),
      national_id: form.national_id?.trim() || null,
    }
    return api.updateEmployee(id, body, etag, token).then(() => {
      navigate(`/employees/${id}`)
    })
  }
}

function validate(form: EmployeeCreateRequest, mode: "create" | "edit"): string | null {
  if (!form.full_name.trim() || !form.department.trim() || !form.job_title.trim()) return "Điền họ tên, bộ phận và vị trí."
  if (!form.work_email.includes("@")) return "Email công việc chưa đúng."
  if (!form.phone_number.trim()) return "Điền số điện thoại."
  if (mode === "create") {
    if (!form.username.trim() || form.username.trim().length > 64) return "Điền tên đăng nhập, tối đa 64 ký tự."
    if (form.password.length < 12 || form.password.length > 1024) return "Mật khẩu cần từ 12 đến 1024 ký tự."
    const code = form.employee_code.trim().toUpperCase()
    if (!EMPLOYEE_CODE.test(code)) return "Mã có dạng TMC-BD-0412."
    if (!codeMatchesFactory(code, form.factory_code)) return "Hai chữ sau TMC- phải trùng nhà máy."
    if (!form.hired_on) return "Chọn ngày vào."
  }
  return null
}
