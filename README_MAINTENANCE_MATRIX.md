# Ma trận Bảo trì, Giới hạn Kích thước File (`<= 800 dòng`) & Unit Tests

Tài liệu tra cứu nhanh phục vụ bảo trì định kỳ, tách module sạch và kiểm soát chất lượng cho **AxisTech ISO Enterprise ERP Platform** (`2026_axistech_module`).

- **Ngày kiểm toán gần nhất:** `2026-12-28` (sau AgTech Bento, Dự báo 9 ngày + `dashboard_meta`, Rainfall `timeSeriesData` fix & Email normalization)
- **Tổng số Unit Test tự động:** **`202` tests** (**`123` Go** + **`79` Python**)
- **Quy chuẩn kích thước source file:** **`<= 800` dòng/file** — **0 file vi phạm** (max hiện tại: `761` dòng; khóa tự động bởi `TestGUT099_AllSourceFilesUnder800Lines`)

---

## 1. Quy tắc Kích thước File (`<= 800 dòng`)

Áp dụng cho mọi file mã nguồn tự viết (`*.go`, `*.js`, `*.css`, `*.py`, `*.html`, `*.sql`), ngoại trừ thư viện vendor và thư mục build/cache (`.venv`, `.gocache`, `.gopath`, `vendor`, `__pycache__`, `.git`).

- **Tầng Đạt (`<= 800` dòng):** **100% mã nguồn toàn repo** (Go, JS, CSS, Python, HTML, SQL) — gồm cả `services/axisstream-bridge` (max `562` dòng), `db/migrations/` (`001`–`009`), và toàn bộ `services/erp-platform` sau khi tách 12 file lớn nhất và thêm bundler nhúng zero-overhead trong `router.go`.
- **Kiểm soát tự động:** `TestGUT099_AllSourceFilesUnder800Lines` tự quét toàn bộ repo và báo lỗi nếu bất kỳ file code nào vượt `800` dòng vật lý.

### Lệnh kiểm tra nhanh trước khi commit (Windows PowerShell)
```powershell
Set-Location d:\Project\2026_SATO\axisstream_erp_platform
Get-ChildItem -Recurse -File -Include *.go,*.js,*.css,*.py,*.html,*.sql |
  Where-Object { $_.FullName -notmatch '\\(\.venv|\.gocache|\.gopath|vendor|__pycache__|\.git)\\' } |
  ForEach-Object {
    $c = (Get-Content $_.FullName | Measure-Object -Line).Lines
    if ($c -gt 800) {
      [PSCustomObject]@{ Lines = $c; Path = $_.FullName.Replace((Get-Location).Path + '\', '') }
    }
  } | Sort-Object Lines -Descending | Format-Table -AutoSize
```

---

## 2. Kết quả Tách 12 File Vượt Ngưỡng `> 800` Dòng (P0 / P1 / P2 — ĐÃ HOÀN TẤT)

| # | File gốc (trước tách) | Trạng thái | Các module mới (`<= 800` dòng vật lý) |
|---|---|---:|---|
| 1 | `static/js/app.js` (3,991) | **DONE (P0 + W1)** | `static/js/app/01-core-state.js` (684), `02-series-routing.js` (554), `03-overview-forecast.js` (631), `04-api-module-device.js` (749), `05-governance-compare.js` (634), `06-refresh-search-events.js` (411), `07-events-boot.js` (366) |
| 2 | `static/js/charts.js` (2,353) | **DONE (P0)** | `static/js/charts/01-core-theme.js` (600), `02-controls-lightbox.js` (492), `03-interactions-chrome.js` (532), `04-render-grid.js` (729) |
| 3 | `module_governance_handlers.go` (1,934) | **DONE (P0 + W1)** | `module_governance_handlers.go` (326), `module_thresholds_handlers.go` (308), `module_users_handlers.go` (614), `composite_compare_handlers.go` (528), `telemetry_csv_import_handler.go` (282) |
| 4 | `static/js/module-view.js` (1,963) | **DONE (P1)** | `static/js/module-view/01-core-compare.js` (728), `02-views-sidebar.js` (672), `03-auth-thresholds.js` (639) |
| 5 | `static/css/app.css` (1,914) | **DONE (P1)** | `static/css/app/01-layout-base.css` (646), `02-components-tables.css` (706), `03-standalone-mobile.css` (694) |
| 6 | `handlers.go` (1,200) | **DONE (P1)** | `handlers.go` (352), `handlers_modules.go` (530), `handlers_composite.go` (341) |
| 7 | `service/phase2_governance.go` (1,058) | **DONE (P1)** | `phase2_governance.go` (632), `phase2_email_reporter.go` (437) |
| 8 | `repository/postgres_mirror.go` (1,003) | **DONE (P1 + W3)** | `postgres_mirror.go` (406), `postgres_mirror_sync.go` (607), `postgres_mirror_integration_test.go` (283) |
| 9 | `repository/store.go` (838) | **DONE (P1)** | `store.go` (562), `store_governance.go` (283) |
| 10 | `handlers_test.go` (1,897) | **DONE (P2)** | `handlers_test.go` (599), `handlers_modules_test.go` (669), `handlers_mobile_phase2_test.go` (661) |
| 11 | `governance_wave_test.go` (1,198) | **DONE (P2 + W1)** | `governance_wave_test.go` (608), `governance_compare_ux_test.go` (399), `governance_sort_motion_test.go` (388) |
| 12 | `static/index.html` (917) | **DONE (P2)** | `static/index.html` (653) + `static/partials/index-governance-modals.html` (265) |

> **Cơ chế phục vụ không đổi API/CSP:** `router.go` tự ghép nội dung các thư mục con (`js/app/*.js`, `js/charts/*.js`, `js/module-view/*.js`, `css/app/*.css`) và xử lý `<!-- @include static/partials/... -->` tại runtime, giữ nguyên 100% URL `/js/app.js`, `/js/charts.js`, `/js/module-view.js`, `/css/app.css` và `?v=<sha256>`.

---

## 3. Ma trận Bảo trì theo Chức năng

| Chức năng | Backend (Go / Python) | Frontend (HTML / JS / CSS) | DB Migration | Unit Tests chính |
|---|---|---|---|---|
| **Bridge đồng bộ AxisStream & cửa sổ mới nhất** | `services/axisstream-bridge/src/axisstream_bridge/infrastructure/storage/{postgres_store.py,state_store.py}`, `services/erp-platform/internal/service/erp_service.go` | `app.js` | `001`–`004` | `UT-021..035`, `UT-065`, `UT-070`, `UT-077`, `UT-078` |
| **Import CSV & giới hạn 400 điểm/thông số** | `handlers.go`, `module_governance_handlers.go`, `erp_service.go`, `store.go` | `index.html`, `app.js` | `001`, `002` | `G-UT-094`, `G-UT-095` |
| **API Tổng hợp & So sánh khớp giờ `±30 phút` (1-1)** | `module_governance_handlers.go`, `domain/governance.go`, `store.go`, `postgres_mirror.go` | `module-view.html`, `module-view.js`, `app.js` | `008`, `009` | `G-UT-082`, `G-UT-083`, `G-UT-084`, `G-UT-092`, `G-UT-094`, `G-UT-097` |
| **Lưu lịch sử so sánh & Xuất Excel (UTF-8 BOM)** | `module_governance_handlers.go`, `store.go`, `postgres_mirror.go` | `module-view.js`, `app.js` | `009_composite_compare_history.sql` | `G-UT-094`, `G-UT-097` |
| **Phân trang thiết bị 5 dòng/trang (gộp trùng phút)** | `handlers.go` (`GetDeviceModule`) | `module-view.js`, `app.js` | — | `G-UT-046`, `G-UT-080`, `G-UT-093`, `G-UT-097` |
| **Hướng gió tiếng Việt & thứ tự 3 trang (5/trang)** | `handlers.go` (`metricDisplayRank`) | `icons.js`, `charts.js`, `module-view.js`, `app.js` | — | `G-UT-056`, `G-UT-082`, `G-UT-098` |
| **Đồ thị tương tác (hover, crosshair, pinch-zoom, lightbox)** | — | `charts.js`, `charts-interactive.css` | — | `G-UT-042`, `G-UT-075`, `G-UT-095`, `G-UT-098` |
| **Chuyển mục tức thì & Skeleton Lucian `#439`** | — | `skeleton-u439.css`, `module-view.html`, `module-view.js` | — | `G-UT-096` |
| **Tài khoản theo API Page (kích hoạt 24h, đổi mật khẩu, Admin toàn quyền)** | `module_governance_handlers.go`, `phase2_governance.go`, `security/auth.go` | `module-view.html`, `module-view.js`, `app.js` | `005`, `008` | `G-UT-061`, `G-UT-087`, `G-UT-088`, `G-UT-089`, `G-UT-091` |
| **Ngưỡng cảnh báo Email (SMTP RFC 5322/2047)** | `module_governance_handlers.go`, `phase2_governance.go` | `module-view.html`, `module-view.js`, `index.html`, `app.js` | `008` | `G-UT-086`, `G-UT-090` |
| **Xoay vòng Token, MAC/IP Tracking & Audit bất biến** | `security/token.go`, `phase2_governance.go`, `middleware.go` | `index.html`, `app.js` | `003`, `006`, `007` | `G-UT-038`, `G-UT-039`, `G-UT-049`, `G-UT-070..074`, `G-UT-079`, `G-UT-085` |
| **Bento Trạm Thời Tiết, Dự báo 9 ngày (`dashboard_meta`) & Micro-SVG** | `handlers.go`, `handlers_modules.go`, `telemetry_client.py` (`timeSeriesData` rainfall) | `static/js/charts/05-agtech-overlays.js`, `static/css/app/04-agtech-bento.css`, `static/js/app/03-overview-forecast.js`, `static/js/icons.js` | — | `UT-079`, `G-UT-104`, `G-UT-105`, `G-UT-106` |
| **Observability `/metrics` (Prometheus text)** | `internal/api/metrics_handler.go`, `middleware.go`, `router.go`, `cmd/erp-server/main.go` (`IdleTimeout: 60s`) | — | — | `G-UT-103` (`metrics_handler_test.go`) |
| **Triển khai Synology NAS, Backup/Restore & CI** | `docker-compose.synology.yml` (log cap `10m×5`), `scripts/nas_backup_postgres.sh`, `scripts/nas_restore_postgres.sh`, `.github/workflows/ci.yml` | `module-view.html`, `index.html` | `001`–`009` | `G-UT-060`, `G-UT-078`, `UT-072..076`, `TestMigrationSQLStaticValidation`, `TestPostgresMirrorIntegration` |

---

## 4. Ma trận Unit Tests (`202` Tests: `123` Go + `79` Python)

### 4.1 Golang ERP (`services/erp-platform` — `123` tests)

| Package | Số test | Phạm vi chính |
|---|---:|---|
| `internal/api` | **80** | REST API, Security Headers/CSP, RFC 9457, Iframe Embed, Phase 2 Governance, Composite/Compare/Excel, Lucian UI, Charts, Mobile, Cache-busting, `<=800` lines guard, Forecast icons & 6h intervals, Prometheus `/metrics`, strict `±10m` compare, uppercase email normalization, `dashboard_meta` & AgTech Bento (`G-UT-023..106`) |
| `internal/service` | **13** | Dashboard KPI, Incident FSM, Weather CSV 17 cột, SyncWorker, SSE, AccessTracker MAC/IP, Daily Report, Pagination (`G-UT-015..019`, `G-UT-031`, `Phase2_*`) |
| `internal/repository` | **10** | Dedup, Concurrency, Incident Upsert, Audit Hash Chain, Atomic Encrypted Persistence, Forecast, Governance CRUD, PostgresMirror Helpers, SQL Migration Static Validation & Postgres 16 Integration (`G-UT-010..014`, `G-UT-030`, `TestStore_*`, `TestPostgresMirror_*`, `TestMigrationSQLStaticValidation`) |
| `internal/bridgeclient` | **6** | API Key + Correlation ID, Retry 503, Circuit Breaker, SSE Subscribe, Forecast & History Fetch (`G-UT-006..009`, `G-UT-029`, `G-UT-043`) |
| `internal/config` | **5** | Env defaults/overrides, Validation, Secret masking, `DATABASE_URL`, SMTP config (`G-UT-001..003`, `G-UT-059`, `TestPhase2_Config*`) |
| `internal/security` | **4** | AES-256-GCM tamper reject, Audit chain tamper detect, Opaque token, Token rotation (`G-UT-038`, `G-UT-039`, `G-UT-049`, `TestPhase2_Token*`) |
| `internal/realtime` | **3** | Multi-client fan-out, Unsubscribe cleanup, Slow consumer drop (`G-UT-020..022`) |
| `internal/logger` | **2** | JSON structured logger, ISO 27001 secret redaction (`G-UT-004`, `G-UT-005`) |

### 4.2 Python AxisStream Bridge (`services/axisstream-bridge` — `78` tests)

| Thư mục / File test | Số test | Mã test |
|---|---:|---|
| `tests/unit/test_p1_core_security.py` | 5 | `UT-001..005` |
| `tests/unit/test_p2_domain_iso.py` | 7 | `UT-006..012` |
| `tests/unit/test_p3_http_auth.py` | 8 | `UT-013..020` |
| `tests/unit/test_p4_v2_mappers.py` | 7 | `UT-021..027` |
| `tests/unit/test_p5_telemetry_batch.py` | 9 | `UT-028..035`, `UT-077` |
| `tests/unit/test_p6_alerts_outbox.py` | 6 | `UT-036..041` |
| `tests/unit/test_p7_api_gateway.py` | 7 | `UT-042..048` |
| `tests/security/test_p8_iso_compliance.py` | 6 | `UT-049..054` |
| `tests/unit/test_p9_live_forecast.py` | 9 | `UT-055..062`, `UT-071` |
| `tests/unit/test_p11_full_phases.py` | 8 | `UT-063..070` |
| `tests/unit/test_postgres_store.py` | 6 | `UT-072..076`, `UT-078` |

### 4.3 Lệnh chạy toàn bộ Unit Tests
```powershell
# Golang ISO ERP (120 tests)
Set-Location d:\Project\2026_SATO\axisstream_erp_platform\services\erp-platform
$env:GOCACHE="$PWD\.gocache"; $env:GOPATH="$PWD\.gopath"
go vet ./...
go test -count=1 ./...

# Python AxisStream Bridge (78 tests)
Set-Location d:\Project\2026_SATO\axisstream_erp_platform\services\axisstream-bridge
$env:PYTHONPATH="src"
.\.venv\Scripts\python.exe -m pytest -q
```

### 4.4 Backup & Restore PostgreSQL trên Synology NAS (Task Scheduler)
```bash
# Backup hằng ngày (02:00) — mặc định giữ 14 ngày, kèm sha256sum
POSTGRES_DB=tbsgagtech_db bash scripts/nas_backup_postgres.sh

# Restore (bắt buộc verify sha256sum và xác nhận CONFIRM_RESTORE=YES)
CONFIRM_RESTORE=YES POSTGRES_DB=tbsgagtech_db bash scripts/nas_restore_postgres.sh /volume1/docker/axistech/backups/<file>.sql.gz
```

---

## 5. Checklist Bảo trì & Triển khai (Pre-Commit / Synology NAS)

- [ ] Không commit `.env*`, `init.js`, mật khẩu SMTP/Postgres hoặc token thật lên Git.
- [ ] File code mới tạo hoặc vừa tách đảm bảo **`<= 800` dòng** (chạy lệnh mục 1).
- [ ] Không dùng inline JS (`onclick=`, `onchange=`) — tuân thủ Strict CSP (`script-src 'self'`).
- [ ] Migration SQL mới (`010+`) phải idempotent (`IF NOT EXISTS`, `ADD COLUMN IF NOT EXISTS`).
- [ ] Toàn bộ `go vet ./...`, `go test -count=1 ./...` (`120` tests) và `pytest -q` (`78` tests) đều `PASS`.
- [ ] Khi thay đổi `ops.*` trên NAS, kiểm tra log startup `ensureGovernanceTables` và `GET /health/live` trả `{"status":"UP"}`.

---

### Tài liệu liên quan
- [README.md](README.md) · [BRAIN.md](BRAIN.md)
- [Tổng hợp chi tiết Unit Tests](docs/unit_tests_detailed_summary.md)
- [Ma trận truy vết ISO/IEC/IEEE 29119](docs/traceability_matrix_29119.md)
- [Hướng dẫn triển khai Synology NAS](docs/deploy_synology_nas.md)
