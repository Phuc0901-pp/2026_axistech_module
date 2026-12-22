# AxisTech ISO Enterprise ERP Platform (`2026_axistech_module`)

Nền tảng ERP vận hành nông nghiệp & giám sát cảm biến thời gian thực **AxisTech (`AxisStream HQ`)**, được kiến trúc và kiểm thử theo chuẩn **ISO/IEC 42010 · ISO/IEC 27001 · ISO/IEC 25010 · ISO/IEC 25012 · ISO/IEC 29119 · OWASP ASVS · WCAG 2.2 AA** và giao diện điều hành **ISA-101 / ISO 9241**.

> **Bộ não kỹ thuật hợp nhất (Unified Brain)**: xem [BRAIN.md](BRAIN.md) để tra cứu kiến trúc, cơ chế mã hóa, hợp đồng API, Phase 2 Governance, Lucian Strict-CSP UI và sổ tay vận hành.
> **Ma trận bảo trì & quy tắc `<= 800 dòng/file`**: xem [README_MAINTENANCE_MATRIX.md](README_MAINTENANCE_MATRIX.md) để theo dõi toàn bộ module đã tách (`0` file `> 800` dòng), ánh xạ chức năng → code → DB migration (`001`–`009`) → **`191` unit tests**.

---

## Kiến trúc 3 Tầng Chuẩn ISO

- **`services/axisstream-bridge` (Python 3.11+ · FastAPI · Pydantic v2 · SQLite WAL)**:
  - Kiến trúc Hexagonal + Anti-Corruption Layer (ACL) dành riêng cho **AxisTech (`*.axisstream.co`)**: tự động xử lý `batch -> per-device` fallback, Epoch `1970-01-01` -> `NO_DATA`, chuẩn hóa đơn vị ISO 80000, GeoJSON thửa ruộng, dự báo MET Norway & Jane's Weather, bảng Weather Exchange 17 cột (`tbncorp.weather`).
  - Dual Auth (`CookieSessionAuthenticator` + `ApiExchangeTokenAuthenticator`) với single-flight re-auth lock.
  - Mã hóa AEAD **`HKDF-SHA256-CTR-HMAC-SHA256` (`ENC:v1:`)** cho `outbox_events` trong SQLite WAL (`data/bridge_state.db`) & PostgreSQL, kèm bảng lịch sử **`telemetry_history`** lên đến 30 ngày (`hours=1..720`).
- **`services/erp-platform` (Go 1.25 stdlib `net/http` · `embed.FS` · `log/slog` · `crypto/aes`)**:
  - Mã hóa dữ liệu lưu trữ trên đĩa bằng **`AES-256-GCM`** (`ERP_ENCRYPTION_KEY`), nhật ký kiểm toán **SHA-256 hash-chained** phát hiện giả mạo (`prev_hash -> entry_hash`), Rate Limiter trượt theo IP, tùy chọn khóa mutation `X-API-Key` constant-time, CSP chặt (`script-src 'self'`) + HSTS + Permissions-Policy, và xác thực phiên cookie PBKDF2 (`axistech_session`).
  - **Phase 2 API Governance & Giám sát Truy cập**:
    - Xoay vòng token thủ công và tự động theo TTL (`TOKEN_DEFAULT_TTL_DAYS`), hỗ trợ link thiết bị (`/tbsgagtech/v1/modules/devices/{token}`) và forecast (`/tbsgagtech/v1/modules/forecast/{token}`) với tham số `?hours=1..720`.
    - Truy vết thiết bị hybrid **MAC / IP / User-Agent Fingerprint** kèm phân trang **`ACCESS_PAGE_SIZE = 10` record/trang** (`/api/erp/v1/access/{summary,devices,logs}`).
    - Lập lịch gửi email báo cáo tự động **mỗi giờ & 07:00 sáng UTC+7** qua **Gmail SMTP STARTTLS** (`SMTP_HOST=smtp.gmail.com:587`) hoặc chế độ xem trước an toàn `DRY_RUN_PREVIEW`.
  - **Giao diện Enterprise ERP Nhúng & Đồ thị Tương tác (`//go:embed static`)**:
    - Tự động gắn hash phiên bản **`?v=<sha256>`** cho mọi `/css/*.css`, `/js/*.js` và auto-reload khi có bản dựng mới (`/api/erp/v1/version`).
    - **Đồ thị Canvas HiDPI Tương tác (`charts.js` + `charts-interactive.css`)**: hỗ trợ **Zoom In / Zoom Out / Reset** (nút + cuộn chuột quanh con trỏ), kéo ngang (**Pan** chuột & cảm ứng), lọc khung thời gian **`1H` · `6H` · `24H` · `7D` · `Tất cả`** + thanh trượt phạm vi, tự động tính lại **`Min` · `Avg` · `Max`** theo vùng đang zoom và vẽ đường tham chiếu nét đứt `Avg` + điểm đánh dấu `Min`/`Max`.
    - Tích hợp 5 module giao diện **Lucian UX/UI** chuẩn Strict CSP (`script-src 'self'`, `0` inline `onclick=`): **Login `#062`**, **Sidebar `#417`**, **Rolling KPI `#098`**, **Stacking Toasts `#070`**, và **Copy Button `#008`**.
- **`db/migrations/` (PostgreSQL 16 · 4 Schemas)**:
  - Tách 4 schema **`core` · `telemetry` · `ops` · `compliance`** (`001`–`006`), phân vùng theo tháng, BRIN/covering indexes, Row-Level Security (RLS), trigger bất biến audit log và quyền tối thiểu `agtech_erp_app`.

---

## Khởi chạy nhanh

### 1. Phát triển Local (Windows)
```powershell
Copy-Item .\init.example.js .\init.js
# Điền thông tin tài khoản AxisStream HQ và encryption_key cục bộ (file init.js được gitignore)
powershell -ExecutionPolicy Bypass -File .\start_live.ps1
```
Truy cập **`http://127.0.0.1:8088/`**.

### 2. Triển khai Production 24/7 trên Synology NAS (Docker Stack)
Xem hướng dẫn đầy đủ tại [docs/deploy_synology_nas.md](docs/deploy_synology_nas.md) và mẫu cấu hình [deploy/.env.prod.example](deploy/.env.prod.example):
```bash
cd /volume1/docker/axistech-erp/axisstream_erp_platform
# Tạo .env.prod từ deploy/.env.prod.example (KHÔNG commit .env.prod lên Git)
docker compose -f docker-compose.synology.yml --env-file .env.prod up -d --build
# Nếu chỉ cập nhật erp-platform không ngắt Postgres/Bridge:
docker compose -f docker-compose.synology.yml --env-file .env.prod up -d --no-deps --force-recreate erp-platform
```

---

## Kiểm thử tự động (191 Tests · ISO 29119 Traceable)

Xem ma trận bảo trì & quy tắc `<= 800 dòng/file` tại [README_MAINTENANCE_MATRIX.md](README_MAINTENANCE_MATRIX.md), thống kê chi tiết tại [docs/unit_tests_detailed_summary.md](docs/unit_tests_detailed_summary.md) và [docs/traceability_matrix_29119.md](docs/traceability_matrix_29119.md).

```powershell
# Python Bridge (78 tests across 11 files: UT-001..UT-078)
cd d:\Project\2026_SATO\axisstream_erp_platform\services\axisstream-bridge
.\.venv\Scripts\python.exe -m pytest -q

# Golang ISO ERP (113 tests across 8 packages: G-UT-001..G-UT-099, Phase2-*, DeviceModuleHours)
cd d:\Project\2026_SATO\axisstream_erp_platform\services\erp-platform
$env:GOCACHE="$PWD\.gocache"; $env:GOPATH="$PWD\.gopath"
go vet ./...
go test -count=1 ./...
go build ./cmd/erp-server
```

---

## Tài liệu Dự án & Bộ não chung
- [Ma trận Bảo trì, Giới hạn `<= 800 dòng` & `191` Unit Tests](README_MAINTENANCE_MATRIX.md)
- [Master Brain Hub](BRAIN.md)
- [Tổng hợp Chi tiết Unit Tests (Go + Python)](docs/unit_tests_detailed_summary.md)
- [Kế hoạch Phân công & Ma trận RACI 6 Agent (20 Tiêu chuẩn)](docs/enterprise_architecture_raci_and_work_plan.md)
- [Hướng dẫn Triển khai Synology NAS](docs/deploy_synology_nas.md) · [VPS & Cloudflare](docs/deploy_vps_cloudflare.md)
- [01 · System Architecture](docs/brain/01_SYSTEM_ARCHITECTURE.md) · [02 · AxisTech Module](docs/brain/02_MODULE_AXISSTREAM.md) · [03 · Security & Encryption](docs/brain/03_SECURITY_AND_ENCRYPTION.md)
- [04 · API & Data Contracts](docs/brain/04_API_AND_DATA_CONTRACTS.md) · [05 · Enterprise ERP UX & Interactive Charts](docs/brain/05_DASHBOARD_UX_AND_CHARTS.md) · [06 · Operations Runbook & ADRs](docs/brain/06_OPERATIONS_RUNBOOK_AND_DECISIONS.md)
- [ISO/IEC/IEEE 42010](docs/iso_architecture_42010.md) · [ISO Database Architecture](docs/iso_database_architecture.md) · [ISO/IEC 27001](docs/iso_security_27001.md) · [ISO/IEC/IEEE 29119 Matrix](docs/traceability_matrix_29119.md)
- [Báo cáo Đánh giá An ninh ISO & Synology NAS](docs/security_assessment_iso_nas_report.md)
