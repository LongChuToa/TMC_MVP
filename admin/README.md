# Admin kết nối backend

Admin mặc định gọi API thật. Chỉ đặt `VITE_API_MODE=mock` khi muốn dùng dữ liệu mẫu.

## Chạy phát triển

Chuẩn bị backend theo README ở thư mục gốc; giữ nguyên `.env`, credentials và volumes hiện có. Để thử thao tác ghi, dùng môi trường phát triển riêng.

Từ thư mục `admin/`:

```powershell
npm.cmd ci --ignore-scripts
npm.cmd run build
npm.cmd test
npm.cmd run dev
```

Mở `http://localhost:5173`. API mặc định được proxy tới `http://127.0.0.1:5000`. Nếu backend dùng cổng khác, tạo `admin/.env.local` theo `.env.example` và đổi `API_PROXY_TARGET`; không đưa secrets backend vào biến `VITE_*` vì chúng được nhúng vào JavaScript trình duyệt. `VITE_API_BASE_URL` nên để trống để dùng cùng origin. Khi chạy `npm run preview`, proxy và cổng cũng là 5173; không chạy dev và preview cùng lúc.

Đăng nhập bằng tài khoản đã seed và `SEED_PASSWORD` của môi trường tương ứng. HR quản lý hồ sơ; SYS_ADMIN quản lý tài khoản/role/audit. Mật khẩu tạo nhân viên được nhập riêng trong form và không lưu vào localStorage.

## Chạy bản build bằng Docker

Sau khi hoàn tất kiểm chứng, từ thư mục gốc:

```powershell
docker compose --env-file backend/.env -f backend/compose.yaml --profile admin up -d --build --wait
```

Admin được phục vụ tại `http://localhost:5173` bằng Nginx, có SPA fallback và proxy `/api/` tới backend trong mạng Compose. Profile admin cố định cổng 5173 cho khớp CORS mặc định. Nó sử dụng database của stack này; không chạy lệnh trên chỉ để kiểm thử dữ liệu khi stack chứa dữ liệu cần bảo toàn. Không dùng `down -v` để dọn môi trường.

Backend đặt cookie refresh và CSRF với `Secure`; giữ thuộc tính này. Với môi trường ngoài localhost cần HTTPS tại reverse proxy và thêm origin HTTPS chính xác vào `CORS_ALLOWED_ORIGINS`. Cấu hình Nginx trong repo là điểm phục vụ nội bộ/local; chưa cấu hình chứng chỉ TLS hay tên miền công khai. Nếu bật TLS trực tiếp trên backend, phải điều chỉnh upstream HTTPS và chứng chỉ tin cậy tương ứng trước khi dùng profile admin.

## Kiểm chứng

`npm test` kiểm tra adapter HTTP với các tình huống CSRF, refresh đồng thời, retry, hết phiên và logout lỗi. Kiểm tra API với database thật nằm ở `backend/integration/admin/`; chỉ chạy khi đã chọn rõ môi trường phát triển riêng. Xem `LOG.md` ở thư mục gốc để biết những kiểm chứng đã thực sự chạy.

Stack thử riêng đã có cấu hình, chạy từ thư mục gốc:

```powershell
docker compose --env-file backend/.env -f backend/compose.yaml -f backend/integration/admin/compose.yaml --profile admin up -d --build --wait
```

Project `tmc-admin-integration` có volumes riêng, dùng lại secrets từ `.env` hiện có mà không sửa file đó. Admin ở `http://localhost:5273`, API ở `http://localhost:5200`. Không dùng tên project này cho dữ liệu thật: bài kiểm tra sẽ tạo hồ sơ thử và khóa/mở khóa tài khoản do nó vừa tạo.

Từ thư mục gốc, cấu hình bài kiểm tra bằng đường dẫn env file; không đưa mật khẩu lên dòng lệnh:

```powershell
$env:ADMIN_INTEGRATION_DISPOSABLE='true'
$env:ADMIN_INTEGRATION_ENV_FILE=(Resolve-Path backend/.env).Path
$env:ADMIN_INTEGRATION_URL='http://localhost:5273'
Push-Location backend
try { go test ./integration/admin -count=1 -v } finally { Pop-Location }
node admin/tests/browser-smoke.mjs
```

Script trình duyệt dùng Chrome/Edge headless với profile tạm riêng trên Windows, thử các luồng HR và SYS_ADMIN trên UI thật, lưu ảnh tại `admin/test-results/admin-detail.png` (git-ignored), rồi đóng trình duyệt và dọn profile tạm. Đặt `ADMIN_SMOKE_BROWSER` nếu executable nằm ở vị trí khác. Để kiểm tra StrictMode, chạy Vite với `API_PROXY_TARGET=http://127.0.0.1:5200` rồi đặt `ADMIN_SMOKE_URL=http://127.0.0.1:5173` trước khi chạy script. Script kích hoạt callback gia hạn đã lên lịch để kiểm tra cơ chế renewal; không chờ đủ 15 phút thực tế hay thay đổi thời gian server.

Để dừng stack thử mà giữ database, dùng cùng các tham số Compose phía trên với `stop`; không thêm `-v`.
