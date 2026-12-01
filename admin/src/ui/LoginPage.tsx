import { useState } from "react"
import { Navigate } from "react-router-dom"
import { isApiError } from "../domain/model"
import { useSession } from "../app/session"
import { ErrorBanner } from "./ui"

const DEMOS = [
  { username: "binh.tran", label: "Trần Thị Bình", duty: "Nhân sự — hồ sơ, trạng thái, dữ liệu cá nhân" },
  { username: "an.nguyen", label: "Nguyễn Văn An", duty: "Quản trị — role, mở khóa, nhật ký" },
  { username: "kim.ngo", label: "Ngô Thị Kim", duty: "Lãnh đạo — xem hồ sơ và nhật ký" },
  { username: "tmc-bd-0413", label: "Phạm Thị Dung", duty: "Giám sát Bình Dương — chỉ nhà máy BD" },
  { username: "tmc-bd-0050", label: "Hoàng Văn Em", duty: "Bảo vệ Bình Dương — chỉ xem danh sách BD" },
  { username: "tmc-la-0002", label: "Đặng Văn Giang", duty: "Đang bị khóa đăng nhập" },
  { username: "tmc-bd-0412", label: "Lê Văn Cường", duty: "Công nhân — không dùng cổng này" },
]

export function LoginPage() {
  const { api, token, login, ready, error: sessionError } = useSession()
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

  const sample = api.capabilities.mode === "mock"

  return (
    <main className="login">
      <section className="login-story">
        <p className="eyebrow">TMC · Module M1</p>
        <h1>Cổng quản trị hồ sơ và quyền</h1>
        <p>
          Dành cho nhân sự, quản trị, giám sát và ban lãnh đạo. Cổng này chạy trên Cloud và chỉ nói chuyện với API công khai.
          Mã QR của công nhân nằm ở ứng dụng điện thoại, không nằm ở đây.
        </p>
        <ul>
          <li>Bình Dương và Long An dùng chung một danh bạ.</li>
          <li>Quyền do server kiểm tra. Nút biến mất khi cổng biết tài khoản không có quyền đó.</li>
          <li>Sửa hồ sơ phải gửi đúng phiên bản đang xem. Ai đó sửa trước thì lệnh bị từ chối.</li>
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
            <p className="hint">Sai mật khẩu 5 lần thì tài khoản khóa 15 phút. Bản mẫu xóa khóa khi tải lại trang.</p>
          ) : null}
          <button className="primary" type="submit" disabled={!ready || pending || !username || !password}>
            {pending ? "Đang kiểm tra…" : "Vào cổng"}
          </button>
        </form>
        {sample ? (
          <div className="demos">
            <p>Bản mẫu. Mật khẩu mọi tài khoản là <code>password</code>.</p>
            <ul>
              {DEMOS.map((demo) => (
                <li key={demo.username}>
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() => {
                      setUsername(demo.username)
                      setPassword("password")
                      void submit(demo.username, "password")
                    }}
                  >
                    <strong>{demo.label}</strong>
                    <span>{demo.duty}</span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        ) : (
          <p className="hint">Đang nối API thật qua cùng địa chỉ với cổng này.</p>
        )}
      </section>
    </main>
  )
}
