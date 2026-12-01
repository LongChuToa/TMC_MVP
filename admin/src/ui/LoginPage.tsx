import { useState } from "react"
import { Navigate } from "react-router-dom"
import { isApiError } from "../domain/model"
import { useSession } from "../app/session"
import { ErrorBanner } from "./ui"

export function LoginPage() {
  const { token, login, ready, error: sessionError } = useSession()
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState<unknown>(null)
  const [pending, setPending] = useState(false)

  if (token) return <Navigate to="/employees" replace />

  async function submit(nextUser = username, nextPassword = password) {
    setPending(true)
    setError(null)
    try {
      await login(nextUser, nextPassword)
    } catch (caught) {
      setError(caught)
    } finally {
      setPending(false)
    }
  }

  return (
    <main className="login">
      <section className="login-story">
        <p className="eyebrow">TMC</p>
        <h1>Cổng quản trị hồ sơ và quyền</h1>
        <p>
          Dành cho nhân sự, quản trị, giám sát và ban lãnh đạo.
        </p>
        <ul>
          <li>Bình Dương và Long An dùng chung một danh bạ.</li>
        </ul>
      </section>
      <section className="login-card">
        <h2>Đăng nhập</h2>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            void submit()
          }}
        >
          <label>
            Tên đăng nhập
            <input value={username} autoComplete="username" onChange={(event) => setUsername(event.target.value)} />
          </label>
          <label>
            Mật khẩu
            <input
              type="password"
              value={password}
              autoComplete="current-password"
              onChange={(event) => setPassword(event.target.value)}
            />
          </label>
          <ErrorBanner error={error ?? sessionError} />
          {isApiError(error) && error.code === "ACCOUNT_LOCKED" ? (
            <p className="hint">Sai mật khẩu 5 lần thì tài khoản khóa 15 phút.</p>
          ) : null}
          <button className="primary" type="submit" disabled={!ready || pending || !username || !password}>
            {pending ? "Đang kiểm tra…" : "Vào cổng"}
          </button>
        </form>
      </section>
    </main>
  )
}
