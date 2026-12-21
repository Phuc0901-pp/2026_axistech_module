# Tổng hợp Chi tiết Toàn bộ Unit Tests (`185` Tests — Go & Python)

> **Cập nhật lần cuối**: 2026-12-21  
> **Tiêu chuẩn áp dụng**: ISO/IEC/IEEE 29119 · Backend 16 Pillars · OWASP ASVS · WCAG 2.2 AA  
> **Tổng quy mô kiểm thử đã xác minh**: **`185` tests** (`108` Go `Test*` trên `8` packages + `77` Python `pytest` trên `11` tệp kiểm thử), đồng bộ với [docs/traceability_matrix_29119.md](traceability_matrix_29119.md).

---

## 1. Bảng Tổng quan Theo Ngôn ngữ & Package / Module

### 1.1 Golang ISO ERP Platform (`services/erp-platform`) — **108 Tests**

| Package | Số test | Tệp test | Phạm vi kiểm chứng chính |
|---|---|---|---|
| `cmd/erp-server` | `0` (`[no test files]`) | — | Entrypoint ghép dependency & chạy server (`go build ./cmd/erp-server`) |
| `internal/api` | **`67`** | `handlers_test.go`, `phase2_handlers_test.go`, `charts_interactive_test.go`, `lucian_modules_test.go`, `ui_upgrade_regression_test.go`, `security_hardening_test.go`, `composite_wind_test.go`, `governance_wave_test.go` | HTTP REST/SSE, RFC 9457, CSP/HSTS/Headers, Iframe `frame-ancestors`, Auth/RBAC/Lockout `423`/CSRF/Per-User Rate Limit/`Idempotency-Key`, Đồ thị Tương tác (`Zoom/Range/Min-Avg-Max/Lọc ngày/Hướng gió`), API Tổng hợp (`cmp_...`, lưu cặp so sánh), Audit Trail IP/Module, Ngưỡng email, Tài khoản API Page (24h, gửi mật khẩu, đổi MK lần đầu, xóa, Admin toàn quyền), Mobile layout (`6 pills / 3 rows`) |
| `internal/bridgeclient` | **`6`** | `client_test.go` | HTTP `X-API-Key` & `X-Correlation-ID`, Retry 503, Circuit Breaker, SSE Stream, Forecast & Telemetry History proxy |
| `internal/config` | **`5`** | `config_test.go` | Nạp & kiểm tra giới hạn env (`ERP_PORT`, `ERP_DATABASE_URL`, `SMTP_*`, `REPORT_HOUR_VN`), che giấu secret trong `Config.String()` |
| `internal/domain` | `0` (`[no test files]`) | — | Pure structs & invariants |
| `internal/logger` | **`2`** | `logger_test.go` | Cấu trúc JSON `slog` hợp lệ & lọc che giấu khóa nhạy cảm ISO 27001 |
| `internal/realtime` | **`3`** | `hub_test.go` | Multi-client SSE fan-out, hủy đăng ký sạch sẽ & chống nghẽn slow-consumer |
| `internal/repository` | **`8`** | `store_test.go` | Chống trùng telemetry, đa luồng, giữ trạng thái sự cố, audit log, reload atomic file, forecast persistence, CRUD & mã hóa AES cho 3 bảng Migration `008` (`saved_composites`, `alert_thresholds`, `module_users`) & helper/nil-safety của `PostgresMirror` |
| `internal/security` | **`4`** | `token_rotation_test.go`, `security_test.go` | Mã hóa `AES-256-GCM`, chuỗi hash audit `SHA-256`, opaque token `dev_`/`fcp_`/`cmp_`, xoay vòng token & thu hồi theo TTL |
| `internal/service` | **`13`** | `erp_service_test.go`, `phase2_governance_test.go` | Tổng hợp KPI Dashboard, Incident FSM, xuất CSV 17 cột, đồng bộ dự phòng, Hybrid MAC/IP Access Tracker, Email Digest, phân trang `ACCESS_PAGE_SIZE = 10` & chống tràn `math.MaxInt` |
| **Tổng Go** | **`108`** | — | **8 packages test + `cmd/erp-server` build** |

### 1.2 Python AxisStream Bridge (`services/axisstream-bridge`) — **77 Tests**

| Tệp kiểm thử | Số test | Mã truy vết | Phạm vi kiểm chứng chính |
|---|---|---|---|
| `tests/unit/test_p1_core_security.py` | **`5`** | `UT-001`..`UT-005` | HTTPS & live credentials config, che `SecretStr`, redaction log, `correlation_id`, che chi tiết lỗi |
| `tests/unit/test_p2_domain_iso.py` | **`7`** | `UT-006`..`UT-012` | Chuẩn hóa ngày giờ UTC ISO 8601, Epoch-1970 `NO_DATA`, chuẩn đơn vị ISO 80000, GeoJSON, kiến trúc sạch domain |
| `tests/unit/test_p3_http_auth.py` | **`8`** | `UT-013`..`UT-020` | Circuit Breaker, Rate Limiter, Retry-After, single-flight re-auth 401, chống lặp vô hạn, whitelist TLS/redirect, token expiry |
| `tests/unit/test_p4_v2_mappers.py` | **`7`** | `UT-021`..`UT-027` | Map Project/RBAC, 4 loại thiết bị, Field/Polygon, Asset/GPS, Weather Exchange 17 cột, Auto-Paginator, Schema Drift |
| `tests/unit/test_p5_telemetry_batch.py` | **`9`** | `UT-028`..`UT-035`, `UT-077` | Waterflow, Soil Probe đa độ sâu, Waterlevel + Epoch sentinel, Weather 12 metric (`wind_direction` + alias), Batch isolation, chunking ngày, fallback cảm biến |
| `tests/unit/test_p6_alerts_outbox.py` | **`6`** | `UT-036`..`UT-041` | Alert policies, idempotency key, rollback cursor an toàn, Outbox retry & DLQ, lưu bền SQLite qua restart |
| `tests/unit/test_p7_api_gateway.py` | **`7`** | `UT-042`..`UT-048` | Auth `X-API-Key`, input validation, `/health/{live,ready}`, RFC 9457 Problem JSON, HMAC webhook, `/metrics`, fail-open |
| `tests/security/test_p8_iso_compliance.py` | **`6`** | `UT-049`..`UT-054` | E2E mocked pipeline, quét tĩnh **0 credentials thật**, chặn SSRF/Path Traversal, SLA `15,000` dòng `< 3s`, OpenAPI 3.1, đủ ma trận 29119 |
| `tests/unit/test_p9_live_forecast.py` | **`9`** | `UT-055`..`UT-062`, `UT-071` | Live login cookies, `items` envelope, live CamelCase weather, alert array, MET Norway (kèm WGS84 coords), Jane's Weather, E2E live |
| `tests/unit/test_p11_full_phases.py` | **`8`** | `UT-063`..`UT-070` | `ENC:v1:` AEAD outbox, SQLite `telemetry_history` 24h+, `/security/posture` + HSTS, fallback `batch->per-device`, dual auth, scope check |
| `tests/unit/test_postgres_store.py` | **`5`** | `UT-072`..`UT-076` | Migration PostgreSQL `001`–`007` (4 schema, partition, BRIN, RLS, PBKDF2 zero-plaintext, Phase 2 tables, `ops.user_rate_limits`, composite indexes, non-root `USER bridgeuser`) & `PostgresStateStore` |
| **Tổng Python** | **`77`** | **`UT-001`..`UT-077`** | **11 tệp kiểm thử (`unit` + `security`)** |

---

## 2. Chi tiết Các Nhóm Unit Tests Quan trọng & Tính năng Mới Nhất

### 2.1 Nhóm Giao diện Hiện đại, Đồ thị Tương tác & Strict CSP (`internal/api`)
- **`TestGUT075_InteractiveChartZoomRangeMinMaxAvg`** ([charts_interactive_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/charts_interactive_test.go)):
  - Xác nhận phục vụ HTTP `200` cho `charts-interactive.css`, `charts.js`, `module-view.js`, `index.html`, `module-view.html`.
  - Kiểm tra đủ 6 hàm export `window.ERPCharts`, nút & xử lý **Zoom In / Zoom Out / Reset**, **cuộn chuột `wheel`**, **kéo pan** (`pointerdown`/`pointermove`/`pointerup` + `ontouchmove`), chọn khoảng thời gian **`1H` / `6H` / `24H` / `7D` / `Tất cả`** + thanh trượt `erp-chart-scrubber`, tính lại động `Min / Avg / Max` + vẽ **đường nét đứt Avg** (`setLineDash`) + nút bật/tắt marker, hỗ trợ `[data-theme="light"]` & `prefers-reduced-motion`, đồng bộ `#standaloneMetricStats` qua `onWindowStats`, và `0` inline `onclick=`/`onchange=`.
- **`TestGUT076_LucianModules098_070_008StrictCSPAndMIT`** ([lucian_modules_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/lucian_modules_test.go)):
  - Xác nhận HTTP `200` và header `Content-Security-Policy` chứa `script-src 'self'` cho cả 6 file Lucian mới (`kpi-u098.*`, `toasts-u070.*`, `copy-u008.*`) và 2 trang HTML.
  - Kiểm tra header **MIT License** nguyên bản (`#098`, `#070`, `#008`), ánh xạ token `--ux-*` cho cả **Dark** & **Light (`[data-theme="light"]`)**, `@media (prefers-reduced-motion: reduce)`, public globals (`ERPKpiRolling`, `ERPToasts`, `ERPCopyButton`), và tuyệt đối không có `<script>` nội tuyến, `onclick=`, `onchange=`, hay `javascript:`.
- **`TestGUT077_StaticAssetCacheBustingAndBackwardsCompat`** ([ui_upgrade_regression_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/ui_upgrade_regression_test.go)):
  - Kiểm chứng HTML trả về từ `/` và `/module-view.html` mang `X-App-Version == staticBuildVersion`, `Cache-Control: no-store...`, tự động gắn `?v=<sha256>` lên mọi thẻ `<link>`/`<script>` mới, tài nguyên có `?v=` trả về `Cache-Control: public, max-age=31536000, immutable`, và `app.js` giữ nguyên `PAGE_SIZE = 20`, `ACCESS_PAGE_SIZE = 10`, `orientationchange`.
- **`TestGUT078_TokenModuleIframeEmbedAllowedWhileAdminDenied`** ([ui_upgrade_regression_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/ui_upgrade_regression_test.go#L187-L246)):
  - Kiểm tra mở nhúng `<iframe>` (`frame-ancestors` linh hoạt `*` / `'none'` / whitelist HTTPS qua `EMBED_ALLOWED_ORIGINS` kèm lọc chống chèn CSP `;`) chỉ cho các route module đã mã hóa token (`GET` `/tbsgagtech/v1/modules/{devices,forecast}/*`), đồng thời vẫn khóa chặt `X-Frame-Options: DENY` cho `/`, `/login`, `/tbsgagtech/v1/overview`, `/health/live`, `/api/erp/v1/telemetry` và `POST`.
- **`TestGUT079_PerUserRateLimitAuthRBACLockoutCSRFAndIdempotency`** ([security_hardening_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/security_hardening_test.go)):
  - 7 subtests: `AuthNOnGET` (`401` khi thiếu session/API key trên `GET /api/erp/v1/audit` & `/modules/catalog`), `AccountLockout423` (`423 Locked` + `Retry-After` sau 3 lần sai), `SecureCookieOnHTTPS`, `CSRFOriginGuard`, `RBACViewerDeny` (`403` cho `VIEWER`), `PerUserRateLimitIsolation` (2 user sau cùng loopback không chặn chéo nhau), và `IdempotencyKeyReplay` (`X-Idempotent-Replay: true`).
- **`TestGUT080_CleanSemanticUILabelsAnd5_6_5Pagination`** ([ui_upgrade_regression_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/ui_upgrade_regression_test.go)):
  - Xác nhận HTML `/`, `/login`, `/module-view.html` có `0` chuỗi tự nhận chứng nhận (`"ISO "`, `"ISA-101"`, `"chuẩn ISO"`, `"đạt chuẩn"`, `"WGS84 Verified"`, `"ISO PAGE"`), và kiểm tra đầy đủ `5 records / 6 charts / 5 tabs` (`.u417-pager`, `.chart-grid-pager`, `prefers-reduced-motion`).
- **`TestDeviceModuleHoursQueryForwardingAndClamp`** ([handlers_test.go](file:///d:/Project/2026_SATO/axisstream_erp_platform/services/erp-platform/internal/api/handlers_test.go#L1825-L1878)):
  - Xác nhận `GetDeviceModule` truyền đúng tham số `?hours=1..720` (`7D`/`All`), mặc định `24` khi bỏ trống và kẹp biên hợp lệ.
- **`TestGUT057`, `TestGUT058`, `TestGUT062`–`TestGUT069`**: Bảo phủ Sidebar `#417`, Login `#062`, Responsive `1024/768/480px`, chống tràn lưới/canvas mobile, `.mobile-cards`, `UTC+7` (`window.ERPTime`), `ui-guard.js`, và auto-reload khi đổi hash static.

### 2.2 Nhóm Phase 2 — Token Rotation, Hybrid MAC/IP Access, Email 07:00 & Phân trang `10/page`
- **Backend / Security (`internal/security`, `internal/config`, `internal/service`, `internal/api`)**:
  - `TestPhase2_TokenRotationLifecycleAndRejection`: Xoay vòng token thủ công và tự động theo TTL; vô hiệu hóa token cũ ngay sau xoay vòng.
  - `TestPhase2_ConfigSMTPDefaultsValidationAndMasking`: Kiểm tra mặc định SMTP (`587`, `07:00 UTC+7`, `7` ngày), kiểm tra biên hợp lệ và che `SMTPPassword` trong log.
  - `TestPhase2_AccessTrackerHybridMACFingerprintAndARP`, `TestPhase2_DailyReportDryRunAndVietnameseHTML`: Ghi nhận MAC/IP/fingerprint, đếm lượt truy cập & thời điểm gần nhất, xuất HTML báo cáo tiếng Việt & kiểm tra `DRY_RUN_PREVIEW` vs `SMTP_ACTIVE`.
  - `TestPhase2_AccessPaginationDefaultsAndMultiPageBoundaries`, `TestPhase2_AccessPaginationEmptyAndNilTracker`, `TestPhase2_AccessPaginationIndependencePartitionOrderAndKPIInvariance`, `TestPhase2_AccessPaginationNormalizationClampingAndLiveRecordAccess`, `TestPhase2_PaginateBoundsMaxIntOverflowGuard`: Kiểm chứng phân trang `10/page`, kẹp biên trang/kích thước, độc lập phân trang `devices`/`logs`, và chống tràn số nguyên `math.MaxInt`.
  - `TestPhase2_TokenGovernanceAccessSummaryDailyReportAndSessionBypass`, `TestPhase2_AccessSummaryPaginationHTTP`, `TestPhase2_AccessDevicesAndLogsEndpointsHTTP`, `TestGUT070`–`TestGUT074`: Kiểm định toàn diện HTTP API và UI bảng Giám sát MAC (`10 records/page`).

### 2.3 Nhóm PostgreSQL 16 & An ninh Tĩnh (`services/axisstream-bridge` + `internal/api`)
- **`test_ut_072`–`test_ut_075`** (`test_postgres_store.py`) + **`TestGUT060`** (`handlers_test.go`): Xác minh đầy đủ 6 file SQL migration `001`–`006` (4 schema, monthly range partition, BRIN, RLS, trigger bất biến audit, zero plaintext password/secret, Phase 2 schema) và cô lập mạng Postgres trong `docker-compose.yml` / `docker-compose.synology.yml`.
- **`test_ut_050_static_secret_scan_zero_real_credentials`** & **`test_ut_054_iso29119_traceability_matrix_completeness`**: Quét tĩnh toàn repo bảo đảm **0** thông tin đăng nhập/key thật bị lộ và ma trận 29119 khớp đầy đủ.

### 2.4 Nhóm API Tổng hợp, Ngưỡng Cảnh báo, Quản trị Tài khoản & Mobile (`TestGUT082`–`TestGUT093`)
- **`TestGUT082` & `TestGUT083`** (`composite_wind_test.go`): Đồ thị hướng gió (Compass Rose + 12 metric thiết bị + `test_ut_077`), API Tổng hợp `cmp_...`, bản đồ đa GPS, bảng so sánh sai lệch (`0%` khi thiếu dữ liệu), hiệu ứng real-time & hướng dẫn tương tác (`guided-tour.js`).
- **`TestGUT084`–`TestGUT087`** (`governance_wave_test.go`): Chống giật bảng dữ liệu, lưu trữ API Tổng hợp (`3/trang`), Audit Trail thống kê số lượng API phát hành & IP truy cập, CRUD + đánh giá ngưỡng cảnh báo email (chống lặp theo cooldown), đăng ký/kích hoạt 24h (1 lần)/đăng nhập/khóa/hết hạn cho tài khoản API Page.
- **`TestGUT088`–`TestGUT093`** (`governance_wave_test.go`):
  - `TestGUT088`: Gửi mật khẩu ban đầu trong email kích hoạt (không gửi plaintext khi `resend`), cờ `must_change_password` và API đổi mật khẩu lần đầu `POST /api/tbsgagtech/v1/modules/auth/change-password`.
  - `TestGUT089`: `DELETE /api/erp/v1/modules/users/{id}` xóa tài khoản và thu hồi ngay session `axs_mod_session`.
  - `TestGUT090`: Phân quyền ngưỡng email cho nguồn con (`dev_...`/`fcp_...`) trong API Tổng hợp, chặn chéo token (`401`), kiểm tra badge user + dropdown nguồn API.
  - `TestGUT091`: Quyền `ADMIN` đăng nhập và truy cập toàn bộ API Page (`dev_`/`fcp_`/`cmp_`), chặn `VIEWER`.
  - `TestGUT092`: Lưu và nạp lại cố định cặp so sánh `POST /api/tbsgagtech/v1/modules/composite/compare-pairs`.
  - `TestGUT093`: Giao diện Mobile (`<= 768px`) — header 2 hàng, menu API Tổng hợp thu gọn, `6 pills/trang`, đồ thị lên trên bảng dữ liệu (`3 bản ghi/trang`), chế độ chỉ đọc cặp so sánh Admin cấu hình sẵn.
- **`TestStore_GovernanceCRUDAndEncryptedPersistence` & `TestPostgresMirror_HelpersAndNilSafety`** (`store_test.go`): Kiểm chứng lưu trữ bền vững AES-GCM và đồng bộ `ops.saved_composite_modules`, `ops.module_alert_thresholds`, `ops.module_users` trong `PostgresMirror` (tự tạo bảng/cột idempotent khi khởi động).

---

## 3. Lệnh Chạy Cổng Kiểm định Toàn phần

Chạy bắt buộc trước mỗi đợt `git push` hoặc cập nhật lên Synology NAS:

```powershell
# 1. Go Static Analysis, Full Unit/UI Tests & Production Build
cd d:\Project\2026_SATO\axisstream_erp_platform\services\erp-platform
$env:GOCACHE="$PWD\.gocache"; $env:GOPATH="$PWD\.gopath"
go vet ./...
go test -count=1 ./...
go build ./cmd/erp-server

# 2. Python Bridge Unit & ISO Security Suite
cd d:\Project\2026_SATO\axisstream_erp_platform\services\axisstream-bridge
.\.venv\Scripts\python.exe -m pytest -q
```
