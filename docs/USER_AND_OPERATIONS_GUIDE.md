# Hướng dẫn Sử dụng & Vận hành Hệ thống AxisTech Telemetry & Operations

> **Phạm vi**: Tài liệu hướng dẫn sử dụng theo vai trò và quy trình vận hành 24/7 trên Synology NAS cho nền tảng `axisstream_erp_platform` (`axistech_erp_v2`, `axistech_bridge_v2`, `axistech_postgres`).

---

## 1. Kiến trúc & Vai trò Người dùng (RBAC)

| Vai trò | Quyền hạn chính | Hạn mức truy cập mặc định (`ops.user_rate_limits`) |
|---|---|---|
| **`ADMIN`** | Toàn quyền xem, xác nhận/đóng sự cố, cấu hình & xoay vòng Token API, xem nhật ký truy cập & gửi báo cáo email | `600 req/phút` (burst `120`) |
| **`OPERATOR`** | Xem dữ liệu/đồ thị, thao tác sự cố (`ACKNOWLEDGE`/`RESOLVE`), kích hoạt đồng bộ thủ công (`Sync Now`) | `300 req/phút` (burst `60`) |
| **`VIEWER`** | Chỉ đọc (`GET`), **bị từ chối (`403 Forbidden`)** với mọi lệnh ghi (`POST`) | `120 req/phút` (burst `30`) |
| **API Key (`X-API-Key`)** | Tích hợp hệ thống tự động theo bucket riêng biệt (`key:<sha256>`) | `300 req/phút` (burst `60`) |
| **Module Token (`dev_`/`fcp_`)** | Truy cập công khai có kiểm soát vào đúng 1 thiết bị hoặc 1 dự báo thời tiết (`tok:<sha256>`) | Theo bucket riêng từng token |

- **Bảo vệ chống dò mật khẩu**: Nhập sai mật khẩu `3` lần liên tiếp sẽ **khóa tài khoản tạm thời `15 phút`** (`423 Locked` kèm header `Retry-After`).
- **Tách riêng hạn mức (Per-User Rate Limiting)**: Hệ thống tách bộ đếm theo `user:<email>`, `key:<hash>`, `tok:<hash>`, và chỉ tin header `X-Real-IP` / `X-Forwarded-For` từ Reverse Proxy nội bộ/Docker — tránh tình trạng 1 người dùng làm nghẽn toàn bộ hệ thống (`429`).

---

## 2. Hướng dẫn Sử dụng Giao diện Điều hành

### 2.1 Bố cục Gọn gàng (5 Records · 6 Charts · 5 Tabs)
1. **Thanh Tab Điều hướng (5 tabs/trang)**:
   - Sidebar bên trái hiển thị tối đa **`5` tab/trang** kèm thanh chuyển trang **`1 / 2`** ở dưới danh sách tab (`‹` / `›`).
   - Khi mở tab bằng **Quick Search (`Ctrl+K`)** hoặc đường dẫn sâu, sidebar tự chuyển tới đúng trang chứa tab đang mở.
   - Bấm nút thu gọn cạnh phải sidebar để chuyển sang chế độ thanh biểu tượng gọn (`64px`), hoặc mở dạng ngăn kéo trên di động (`<= 768px`).
2. **Bảng dữ liệu (5 records/trang)**:
   - Mọi bảng dữ liệu (*Devices*, *Forecast Steps*, *Assets*, *Incidents*, *Policies*, *Alert History*, *API Module Data*, *Access Devices/Logs*, *Token History*, *Daily Reports*, *Audit Trail*) đều phân trang **`5` dòng/trang**.
   - Trên màn hình di động (`<= 768px`), bảng tự chuyển sang dạng thẻ dọc có nhãn trường rõ ràng (không cuộn ngang).
3. **Lưới đồ thị (6 đồ thị/trang)**:
   - Lưới đồ thị thời gian thực hiển thị tối đa **`6` đồ thị/trang** trên desktop kèm thanh chuyển trang **`1–6 of N charts`**.
   - Khi dữ liệu thời gian thực (SSE) cập nhật mới, hệ thống giữ nguyên trang bảng, trang đồ thị, trang tab, vị trí cuộn trang và vùng đang zoom.

### 2.2 Thao tác Đồ thị Tương tác
Mỗi đồ thị chuỗi thời gian đều tích hợp thanh điều khiển trực tiếp:
- **Zoom In / Out / Reset**: Nút **`+` / `−` / `100%`**, hoặc cuộn chuột trực tiếp trên đồ thị để phóng to quanh con trỏ.
- **Di chuyển trục thời gian (Pan)**: Nhấn giữ và kéo ngang bằng chuột hoặc cảm ứng khi đang phóng to; hoặc dùng thanh trượt (`scrubber`) bên dưới đồ thị.
- **Lọc nhanh khung thời gian**: Bấm **`1H` · `6H` · `24H` · `7D` · `Tất cả`** (endpoint module hỗ trợ `?hours=1..720`).
- **Chỉ số Min / Avg / Max động**: Tự tính lại tức thời cho đúng vùng đang zoom, kèm đường nét đứt **`Avg`** và điểm đánh dấu **`Min`/`Max`** (có nút **`Min/Avg/Max`** để bật/tắt).

### 2.3 Chia sẻ API Module & Quản lý Nhúng `<iframe>`
1. Vào tab **API Module Device**, chọn mode **Devices** hoặc **Forecast**, chọn thiết bị.
2. Sao chép liên kết đã mã hóa token (`dev_...` / `fcp_...`) bằng nút **Copy** (hiển thị dấu tích xác nhận).
3. **Kiểm soát vòng đời token** (tại tab **Security & Audit Trail**):
   - Đặt **TTL tự xoay vòng** (ví dụ `7` ngày) hoặc bấm **Reset Token** ngay khi cần thu hồi khẩn cấp link cũ.
   - Theo dõi thiết bị/IP/MAC truy cập theo từng trang `5` bản ghi.
4. **Nhúng `<iframe>` vào ứng dụng đối tác** (như *Sổ Nông Nhàn*):
   - Chỉ `GET`/`HEAD` trên `/tbsgagtech/v1/modules/devices/{token}` và `/tbsgagtech/v1/modules/forecast/{token}` cho phép nhúng `<iframe>`.
   - Toàn bộ trang đăng nhập, quản trị ERP và API nội bộ giữ nguyên `X-Frame-Options: DENY`.
   - Khi có tên miền đối tác chính thức, đặt biến `EMBED_ALLOWED_ORIGINS=https://ten-mien-doi-tac.vn` trong `.env.prod` rồi build lại `erp-platform`.

---

## 3. Quy trình Vận hành & Bảo trì trên Synology NAS

### 3.1 Biến Môi trường Thiết yếu (`.env.prod` — Không bao giờ commit lên Git)
- **Database**: `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`.
- **Bridge**: `AXISSTREAM_MODE=live`, `AXISSTREAM_AUTH_MODE=cookie`, `AXISSTREAM_INBOUND_API_KEY` (khớp `BRIDGE_API_KEY`), `AXISSTREAM_ENCRYPTION_KEY`.
- **ERP**: `ERP_REQUIRE_API_KEY=true`, `ERP_ENCRYPTION_KEY` *(không đổi sau khi đã cấp token)*, `ERP_ADMIN_EMAIL`, `ERP_ADMIN_PASSWORD`, `EMBED_ALLOWED_ORIGINS=*`.
- **Gmail SMTP STARTTLS** (outbound TCP `587`, không cần mở port Router): `SMTP_HOST=smtp.gmail.com`, `SMTP_PORT=587`, `SMTP_USERNAME`, `SMTP_PASSWORD` *(Google App Password 16 ký tự)*, `SMTP_FROM`, `REPORT_RECIPIENT_EMAIL`, `REPORT_HOUR_VN=7`.
- Chuyển đổi định dạng dòng nếu chỉnh sửa file `.env.prod` trên Windows: `sed -i 's/\r$//' .env.prod`.

### 3.2 Cập nhật Mã nguồn An toàn (Không Mất Dữ liệu)
- **Khuyến nghị qua SSH** (chỉ build lại container thay đổi):
  ```bash
  cd /volume1/docker/axistech-erp/<thu-muc-du-an>
  docker compose -f docker-compose.synology.yml --env-file .env.prod up -d --build --no-deps erp-platform
  ```
- **Qua File Station & Container Manager (ZIP)**:
  - **Chỉ chép đè thư mục `services/erp-platform/`** (giữ nguyên `.env.prod` và file `docker-compose.yml` riêng của dự án `axistech_erp_v2` đang chạy).
  - Mở **Container Manager → Project → `axistech_erp_v2` → Action → Build** *(tuyệt đối không bấm Clean Volume)*.

### 3.3 Kiểm tra Sức khỏe & Xử lý Sự cố Nhanh
| Hiện tượng | Cách kiểm tra & xử lý |
|---|---|
| Kiểm tra sống/sẵn sàng | `GET /health/live` (200 OK) · `GET /health/ready` (kiểm tra Bridge/DB) |
| Báo lỗi `401` khi gọi `GET /api/erp/v1/*` | Đúng thiết kế bảo mật — cần đăng nhập hoặc truyền `X-API-Key` |
| Báo lỗi `423 Locked` khi đăng nhập | Tài khoản bị khóa tạm `15 phút` sau `3` lần sai; chờ hết thời gian theo header `Retry-After` |
| Báo lỗi `403 FORBIDDEN_ROLE` | Tài khoản vai trò `VIEWER` chỉ có quyền đọc, không được gọi lệnh `POST` |
| Không nhúng được `<iframe>` ở web đối tác | Kiểm tra Reverse Proxy DSM / Cloudflare không tự chèn `X-Frame-Options: DENY/SAMEORIGIN` đè lên header Go; kiểm tra `EMBED_ALLOWED_ORIGINS` |
| Gmail không gửi được | Xác nhận `SMTP_PORT=587` (máy chủ phải hỗ trợ `STARTTLS` — hệ thống từ chối gửi mật khẩu dạng không mã hóa), đúng App Password 16 ký tự và không dính `\r` cuối dòng |

### 3.4 Sao lưu & Khôi phục Dữ liệu (Backup & Restore)
1. **Sao lưu định kỳ**: Lưu trữ riêng file `.env.prod` (mã hóa) + Docker volume `axistech_erp_synology_pg_data` và `axistech_erp_synology_erp_data` (qua *Synology Hyper Backup* bật mã hóa AES-256).
2. **Dump PostgreSQL nóng**:
   ```bash
   docker exec axistech_postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > pg_backup_$(date +%Y%m%d).dump
   ```
3. **Lưu ý khi áp dụng migration `007`**: Không chạy lại `005_users_and_sessions.sql` trên database đang hoạt động (tránh `ON CONFLICT DO UPDATE` ghi đè mật khẩu Admin đã đổi). Chỉ chạy file mới `db/migrations/007_hardening_ratelimit_and_indexes.sql`.
