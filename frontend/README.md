# Employee PWA

Ứng dụng nhân viên tạo và ký QR Ed25519 trên thiết bị. Private key không export, lưu trong IndexedDB; access token chỉ ở bộ nhớ. Backend quản lý chứng thực, phiên và trạng thái mã dự phòng.

Xuất bản build qua reverse proxy và link HTTPS để máy khác dùng: xem [hướng dẫn triển khai](deploy/README.md).

## Chạy local

Chuẩn bị backend theo README gốc, giữ nguyên secrets và database đang dùng. Từ thư mục `frontend/`:

```powershell
npm.cmd ci --ignore-scripts
npm.cmd run dev
```

Mở `http://localhost:5174` hoặc `http://127.0.0.1:5174`. Vite dùng cổng cố định và proxy `/api` tới `http://127.0.0.1:5000`. Với backend ở cổng khác, đặt biến cho tiến trình hoặc tạo `.env.local` từ `.env.example`:

```powershell
$env:API_PROXY_TARGET='http://127.0.0.1:5100'
npm.cmd run dev
```

`API_PROXY_TARGET` chỉ dành cho Vite, không chứa secrets. Nếu cấu hình backend đang đặt `CORS_ALLOWED_ORIGINS` riêng, giá trị đó cần chứa origin employee chính xác; giá trị override không tự kế thừa default mới. Không tắt CORS/CSRF hoặc bỏ thuộc tính Secure của cookie để chạy thử.

## Luồng sử dụng

- Đăng nhập bằng username thực tế. Khi xác thực lại, principal server phải trùng employee trong vault.
- Reload online khôi phục phiên từ cookie; mất phiên mạng không tự xóa khóa offline còn hạn.
- Thay khóa lưu thao tác pending trước khi gọi API. Nếu mất mạng/response, dùng `Phục hồi thao tác`; không tạo thêm cặp khóa chỉ vì retry. Sau thời hạn replay gần 24 giờ, app dừng retry tự động và hướng dẫn đăng ký lại có chủ đích.
- QR dừng khi credential cache hết hạn, bị xác nhận không còn dùng được hoặc đang thay khóa. TTL QR luôn 30 giây; app ngừng ký khi không còn đủ cửa sổ 30 giây trước hạn credential.
- Mã dự phòng được đối chiếu bằng SHA-256 với endpoint self trả trạng thái/hạn dùng. Nút đánh dấu chỉ ẩn mã local; server/gate quyết định đã tiêu thụ hay chưa.
- `Đăng xuất & xóa dữ liệu` kết thúc refresh session rồi xóa vault. `Chỉ xóa dữ liệu trên máy` không thu hồi phiên hoặc thiết bị trên server.

Cookie có thể dùng chung giữa các cổng trên cùng hostname. Khi chạy admin và employee đồng thời, app kiểm tra principal trước khi chấp nhận phiên được khôi phục; dùng các hostname riêng khi cần hai phiên độc lập.

## Build và phục vụ PWA

```powershell
npm.cmd run build
npm.cmd run preview
```

Preview dùng cùng cổng 5174 và cùng cấu hình proxy. Chỉ chạy một trong dev/preview tại một thời điểm. Khi deploy thư mục `dist/`, web server cần SPA fallback và reverse proxy `/api/` tới backend, ví dụ các location trong server Nginx:

```nginx
location /api/ {
    proxy_pass http://backend:5000;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
location / {
    try_files $uri $uri/ /index.html;
}
```

Dùng HTTPS ngoài localhost và cấu hình đúng origin HTTPS ở backend. Service worker cache giao diện; không cache API/token response. Offline cold launch chỉ hoạt động sau khi giao diện đã được tải và service worker đã kiểm soát trang. Metadata offline có thể cũ; validator vẫn kiểm tra trạng thái và thời gian thực tế.

## Kiểm thử

```powershell
npm.cmd test
npm.cmd run build
```

Kiểm thử trình duyệt chỉ chạy trên backend/PostgreSQL kiểm thử riêng từ `backend/integration/compose.yaml`. Nó tạo nhân viên thử và kết thúc họ khi dọn; không chạy với database thật.

Từ `frontend/`, khi backend integration ở 5100 và Vite dev đang chạy ở 5174:

```powershell
$env:EMPLOYEE_INTEGRATION_DISPOSABLE='true'
$env:EMPLOYEE_INTEGRATION_ENV_FILE=(Resolve-Path '../backend/integration/.env').Path
npm.cmd run test:browser
```

Sau đó dừng dev, build và chạy preview với cùng `API_PROXY_TARGET`. Trong terminal khác có hai biến kiểm thử bên trên:

```powershell
node tests/pwa-offline.mjs
```

Các script dùng Chrome/Edge headless với profile tạm. Đặt `EMPLOYEE_SMOKE_BROWSER` khi cần chỉ định executable. Không in mật khẩu hoặc token. Xem `LOG.md` ở thư mục gốc để biết kiểm chứng nào thực sự đã chạy.
