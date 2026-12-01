# Xuất Employee PWA qua HTTPS

Luồng truy cập hiện tại:

```text
Máy/điện thoại khác -> HTTPS Cloudflare Tunnel -> Nginx (bản build PWA)
                                              -> /api/v1/auth/*, /api/v1/me/* -> Go backend
```

Nginx chỉ chuyển tiếp các endpoint employee cần dùng. Các endpoint danh bạ/quản trị và `/internal` trả 404 tại proxy. Trình duyệt luôn gọi API cùng origin với PWA; giữ Origin thực tế, CSRF và cookie Secure/HttpOnly của backend.

## Khởi động với backend kiểm thử đang có

Yêu cầu: Docker Desktop đang chạy; backend/PostgreSQL thuộc project `tmc-qr-integration` đã hoạt động với cấu hình `backend/integration/.env` hiện có. Không dùng script này để khởi tạo hay reset database.

Từ thư mục gốc repo:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File frontend/deploy/start-public.ps1
```

Script build image PWA, chạy Nginx ở `127.0.0.1:5180`, tạo Quick Tunnel, lấy URL HTTPS và thêm đúng origin đó vào cấu hình runtime của backend. Backend được nạp lại bằng `--no-deps`; không chạy lại seed hay thay secrets/database.

Nếu image chưa thay đổi:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File frontend/deploy/start-public.ps1 -NoBuild
```

URL hiện tại lưu tại `frontend/deploy/public-url.txt`; origin runtime tại `frontend/deploy/.env.local`. Hai file bị Git ignore. Khi chạy lại và nhận URL mới, dùng URL mới để truy cập; script cập nhật allowlist tương ứng. Không sửa trực tiếp `backend/integration/.env`.

## Dùng trên máy khác

1. Mở URL HTTPS bằng trình duyệt hỗ trợ PWA.
2. Đăng nhập bằng tài khoản employee; thiết bị tự đăng ký và tạo khóa riêng.
3. Chọn **Cài đặt ứng dụng** hoặc **Thêm vào màn hình chính** trong trình duyệt.
4. Sau khi giao diện tải và service worker hoạt động, app có thể mở lại offline và tạo QR khi chứng thực còn hạn.

Mỗi tài khoản có một đăng ký thiết bị hoạt động. Đăng nhập/kích hoạt trên origin hoặc trình duyệt mới có thể thay thế đăng ký trước đó; dùng tài khoản khác nhau nếu cần thử đồng thời nhiều máy.

Quick Tunnel phục vụ chia sẻ thử nghiệm, không bảo đảm uptime hoặc URL cố định. Máy này, Docker, backend, Nginx và tunnel cần hoạt động để dùng chức năng online. Khi process/container tunnel khởi động lại, URL có thể thay đổi; chạy lại script để đồng bộ origin. Với triển khai lâu dài, dùng named tunnel/tên miền cố định. [Tài liệu Cloudflare](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/).

## Bản build và cấu hình reverse proxy

- `frontend/dist/`: kết quả `npm.cmd run build`, chứa service worker, manifest và icon 192/512 px.
- `frontend/deploy/out/employee-pwa.zip`: bản ZIP của thư mục dist khi xuất artifact; không chứa cấu hình bí mật.
- `frontend/Dockerfile`: build bằng Node và phục vụ bằng Nginx.
- `default.conf.template`: SPA fallback, cache assets, không cache API/service worker, proxy riêng các API employee.
- `compose.yaml`: stack proxy/tunnel, kết nối Docker network `tmc-qr-integration_default`. Có thể thay `BACKEND_NETWORK`, `API_UPSTREAM`, `PWA_LOCAL_PORT` trong `.env.local` khi dùng backend khác; tự cấu hình origin tương ứng trên backend đó.
- `frontend/scripts/generate-icons.ps1`: tái tạo icon TMC từ chữ/khối hình bằng công cụ vẽ có sẵn trên Windows; ảnh được lưu sẵn trong `frontend/public` để Docker build không phụ thuộc trình vẽ.

Icon 192/512 px, manifest và HTTPS phục vụ khả năng cài PWA theo [hướng dẫn MDN](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable).

## Kiểm tra

```powershell
$env:EMPLOYEE_INTEGRATION_DISPOSABLE='true'
Push-Location frontend
try { node tests/public-pwa-smoke.mjs } finally { Pop-Location }
```

Script lấy URL từ file runtime, kiểm tra HTTPS, manifest/icon PNG, giới hạn route, Origin không được phép; sau đó tạo nhân viên thử trong backend local và kiểm tra login/enrollment, cookie Secure/HttpOnly, audit installability, refresh và reload offline bằng Chrome headless. Nhân viên thử được kết thúc sau bài kiểm tra. Không tắt kiểm tra chứng chỉ hay bảo mật trình duyệt.

## Dừng chia sẻ

Từ thư mục gốc:

```powershell
docker compose --env-file frontend/deploy/.env.local -f frontend/deploy/compose.yaml stop tunnel
```

Lệnh này dừng link Internet, giữ backend và giao diện local. Muốn dừng cả proxy thì dùng `stop` không chỉ định service. Không thêm `down -v` để dọn database.
