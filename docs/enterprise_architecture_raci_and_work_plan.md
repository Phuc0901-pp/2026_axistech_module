# Kế hoạch Phân công Công việc & Ma trận RACI Bộ Kiến trúc Doanh nghiệp 3 Phase (20 Tiêu chuẩn)

> **Dự án**: `axisstream_erp_platform` (Module Axistech — `services/erp-platform` Go 1.25 + `services/axisstream-bridge` Python FastAPI + PostgreSQL 16 + Synology NAS Docker Stack)  
> **Cơ cấu tổ chức tham chiếu**: 6 AI Agent chuyên trách (`po-agent`, `pm-agent`, `dba-agent`, `backend-agent`, `uiux-agent`, `qc-agent`) theo [docs/phase2_org_and_charter.md](phase2_org_and_charter.md)  
> **Tài liệu nền tảng**: [docs/pm_plan_access_pagination_and_security.md](pm_plan_access_pagination_and_security.md) · [docs/security_assessment_iso_nas_report.md](security_assessment_iso_nas_report.md) · [docs/traceability_matrix_29119.md](traceability_matrix_29119.md) · `learning_proposal.md`  
> **Phạm vi đợt lập kế hoạch (R2)**: **Chỉ tạo duy nhất tài liệu quản trị & phân công này.** Không chỉnh sửa mã nguồn ứng dụng (`services/`), tệp SQL migration (`db/`), cấu hình Docker/hạ tầng (`docker-compose*.yml`, `Dockerfile*`, `render.yaml`, `deploy/`, `.github/`), các tài liệu `docs/*.md` hiện hữu, và **chưa** thực hiện đề xuất `/learn` (`enterprise-iso-architecture` skill hoặc `GEMINI.md`).

---

## Phần 1 — Tổng quan, Phạm vi & Nguyên tắc Quản trị (Governance & RACI Rules)

### 1.1 Bối cảnh & Mục tiêu Chuẩn hóa 20 Tiêu chuẩn qua 3 Phase

Hệ thống `axisstream_erp_platform` đã hoàn thiện nền tảng cốt lõi (Go ERP Platform, Python AxisStream Bridge, 4-schema PostgreSQL 16 `core`/`telemetry`/`ops`/`compliance`, và các luồng Phase 2 về token lifecycle, truy vết truy cập hybrid MAC/IP/fingerprint, phân trang 10 bản ghi/trang, báo cáo email 07:00 UTC+7). Tuy nhiên, rà soát tại [docs/security_assessment_iso_nas_report.md](security_assessment_iso_nas_report.md) cho thấy hệ thống vẫn còn các khoảng trống quan trọng (`APP-01`..`APP-10`, các mục `Non-Compliant`/`Partial` theo ISO 27001/27002/27033/27034, 6 vector rủi ro malware trên Synology NAS, cùng các tiêu chuẩn vận hành Phase 2 & Phase 3 chưa có pipeline/runbook đầy đủ như OpenTelemetry SDK, DORA Metrics, SLSA/SBOM, ISO 22301/20000-1/27031, và Disaster Recovery Testing).

Tài liệu này ánh xạ đầy đủ **20 tiêu chuẩn thuộc Bộ Kiến trúc Doanh nghiệp 3 Phase** vào quyền hạn và trách nhiệm của **6 agent**:
- **Phase 1 — Core Foundation (Nền tảng bắt buộc — 7 tiêu chuẩn)**: `ISO/IEC 25010:2023`, `ISO/IEC 25012:2008`, `WCAG 2.2 AA`, `OWASP ASVS 5.0`, `OpenAPI`, `Database Engineering Checklist`, `CI/CD và Automated Testing`.
- **Phase 2 — Enterprise Engineering (Chuẩn hóa cấp doanh nghiệp — 7 tiêu chuẩn)**: `ISO 9241 Series`, `ISO/IEC 9075`, `ISO 8000 Series`, `NIST SSDF`, `OpenTelemetry`, `DORA Metrics`, `Data Governance`.
- **Phase 3 — Enterprise Governance (Quản trị và độ tin cậy — 6 tiêu chuẩn)**: `ISO 22301`, `ISO/IEC 20000-1`, `ISO/IEC 27031`, `SLSA / SBOM`, `SRE / SLO / SLA`, `Disaster Recovery Testing`.

### 1.2 Quy ước RACI & Bất biến Quản trị

Kế thừa chuẩn RACI tại [docs/phase2_org_and_charter.md](phase2_org_and_charter.md) (Mục 2):

| Ký hiệu | Vai trò | Định nghĩa & Quyền hạn bắt buộc |
|---|---|---|
| **R** | **Responsible** (Thực thi) | Agent trực tiếp tạo mã nguồn, SQL migration, giao diện, runbook, cấu hình hoặc bộ kiểm thử/báo cáo bằng chứng. |
| **A** | **Accountable** (Phê duyệt / Chịu trách nhiệm cuối) | Agent ký duyệt nghiệm thu (Acceptance Criteria, cổng kiểm chứng hoặc Release Gate). |
| **C** | **Consulted** (Tham vấn) | Agent phản biện thiết kế, kiểm tra tương thích liên tầng (DB ↔ Backend ↔ UI ↔ Security ↔ QC) trước khi chốt hoặc khóa cổng. |
| **I** | **Informed** (Thông báo) | Agent nhận thông báo thay đổi trạng thái, kết quả phát hành hoặc cập nhật kiến trúc qua `handoff.md` / `send_message`. |

**Bất biến RACI bắt buộc trên mọi bảng (Master 20 tiêu chuẩn & Phân rã đầu việc)**:
1. **Đúng 1 `A` trên mỗi dòng**: Không được bỏ trống `A` và không được có `>= 2` vai trò `A` cùng lúc nhằm tránh đùn đẩy trách nhiệm phê duyệt.
2. **Ít nhất 1 `R` (`>= 1`) trên mỗi dòng**: Mọi tiêu chuẩn hoặc hạng mục công việc đều phải có agent trực tiếp thực thi.
3. **Phân tách rạch ròi khi có nhiều `R`**: Khi một tiêu chuẩn cần `>= 2` agent cùng mang `R` (ví dụ `OWASP ASVS 5.0` hoặc `SLSA / SBOM`), phạm vi tệp và đầu ra của từng `R` được tách bạch ở Bảng phân rã Phase (Mục 3.2–3.4) và Phần 4, bảo đảm **không có 2 agent cùng sửa chồng lấn một trách nhiệm** mà không qua điều phối của `pm-agent`.

### 1.3 Chuỗi Chuyển giao Tuần tự, Giải quyết Xung đột & Cổng Nghiệm thu

Theo [docs/phase2_org_and_charter.md](phase2_org_and_charter.md) (Mục 1.1 & Mục 5) và [docs/pm_plan_access_pagination_and_security.md](pm_plan_access_pagination_and_security.md) (Mục 2.3 & Mục 4):

1. **Chuỗi chuyển giao kỹ thuật tuần tự (Sequential Delivery Pipeline)**:
   `dba-agent (SQL Migrations)` → `backend-agent (Domain / Service / Repo / API / Bridge)` → `uiux-agent (Static Dashboard & Module Controls)` → `qc-agent (Unit / Contract / Regression / Traceability)` → `pm-agent (Synology NAS / VPS Cutover & Smoke Verification)`.
2. **Quy tắc giải quyết xung đột & Leo thang (Conflict Resolution & Escalation)**:
   - **Tách Sprint khi xung đột ràng buộc (Sprint Decoupling)**: Nếu hạng mục bảo mật (`P0`/`P1`) làm phá vỡ giả định kiểm thử nền hoặc chạm vùng cấm của sprint đang chạy (ví dụ: khóa xác thực `GET /api/erp/v1/*` trên `internal/api/middleware.go`), `pm-agent` áp dụng nguyên tắc tách sprint: giữ nguyên ranh giới an toàn của sprint hiện tại, ghi nhận nợ kỹ thuật theo mức `P0`–`P3` vào backlog Hardening Sprint kế tiếp.
   - **Tương thích ngược cộng thêm (Additive Backward Compatibility)**: Không phá vỡ hợp đồng kiểm thử đã chốt (ví dụ giữ nguyên `PAGE_SIZE = 20` cho `TestGUT041` và chữ ký `AccessTracker.GetSummary()`; bổ sung hằng số có phạm vi riêng `ACCESS_PAGE_SIZE = 10` và phương thức mới `GetPaginatedSummary(...)`).
   - **Kiểm chứng UI không phụ thuộc Node/npm (Zero-Dependency Static UI Gate)**: Máy chủ build/repo không cài `node`/`npm` và không có `package.json`. Để tránh rủi ro chuỗi cung ứng `ISO 27001 A.5.19`, mọi kiểm thử DOM, JS (`escapeHtml`, không `onclick=`, `ACCESS_PAGE_SIZE`, `addEventListener`) và CSS responsive được thực thi khép kín trong `go test ./...` (`internal/api/handlers_test.go`) đọc từ `//go:embed static`.
   - **Cơ chế leo thang & Cổng phát hành (M3 + M4)**: Khi gặp blocker, agent cập nhật `progress.md`, lập báo cáo 5 thành phần `handoff.md` và gửi `send_message` tới `pm-agent` / orchestrator. Mọi đợt bàn giao code/cấu hình trong tương lai chỉ được phát hành khi vượt qua **M3 QC Gate** (`go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`, `pytest -q`) và **M4 Independent Verification Gate** (`po-agent` + Kiểm định độc lập).

### 1.4 Tuyên bố Giới hạn Phạm vi Đợt Lập Kế hoạch (R2 Scope Disclaimer)

Trong đợt thực hiện hiện tại, **chỉ tạo mới tệp `docs/enterprise_architecture_raci_and_work_plan.md`**. Toàn bộ mã nguồn (`services/`), schema SQL (`db/migrations/`), cấu hình Docker/deploy (`docker-compose*.yml`, `Dockerfile*`, `render.yaml`, `deploy/`, `.github/`), 9 tệp `docs/*.md` + 6 tệp `docs/brain/*.md` hiện có, cũng như các đề xuất `/learn` (`enterprise-iso-architecture` skill, `GEMINI.md`) đều giữ nguyên hiện trạng không chỉnh sửa. Các tệp/pipeline chưa tồn tại trong repo được đánh dấu tường minh là **`[Dự kiến - chưa tồn tại]`**.

---

## Phần 2 — Chân dung & Biên độ Sở hữu của 6 Agent (Verified Repo Ownership)

Bảng tổng hợp dưới đây đối chiếu 100% quyền hạn, tài sản **đã kiểm chứng tồn tại trên đĩa**, tài sản **dự kiến cần bổ sung**, và lệnh kiểm chứng cho từng vai trò:

| Agent ID & Vai trò | Sứ mệnh & Thẩm quyền Quyết định | Thành phần / Đường dẫn Sở hữu Thực tế trong Repo | Thành phần / Tài liệu Dự kiến `[Dự kiến - chưa tồn tại]` | Công cụ & Cổng Kiểm chứng Gắn Vai trò |
|---|---|---|---|---|
| **`po-agent`**<br>*(Product Owner)* | Định nghĩa mục tiêu nghiệp vụ, ranh giới tuân thủ, tiêu chí nghiệm thu (`AC-P2-01`..`AC-P2-06`), thứ tự ưu tiên `P0`–`P3`, phân loại dữ liệu và phê duyệt mục tiêu `RPO`/`RTO`/`SLA`; ký duyệt đầu ra E2E (M4). | • `docs/phase2_org_and_charter.md` *(Mục 3: `AC-P2-01`..`06`)*<br>• `docs/brain/04_API_AND_DATA_CONTRACTS.md`<br>• `docs/iso_architecture_42010.md`<br>• `docs/traceability_matrix_29119.md` *(đối chiếu `REQ-*` ↔ `AC`)* | • `docs/data_governance_charter.md` `[Dự kiến - chưa tồn tại]` *(phân loại dữ liệu, ownership, TTL retention)*<br>• `docs/sla_slo_catalog.md` `[Dự kiến - chưa tồn tại]` *(định nghĩa SLA/SLO/RPO/RTO chính thức)*<br>• `docs/requirements/` `[Dự kiến - chưa tồn tại]` *(hồ sơ sign-off AC từng Phase)* | • Đối chiếu `AC-P2-01..06` & `REQ-*` với `docs/traceability_matrix_29119.md`<br>• Cổng kiểm tra tự động: `test_ut_054_iso29119_traceability_matrix_completeness` trong `pytest -q` |
| **`pm-agent`**<br>*(Project Manager)* | Quản trị lộ trình 3 Phase, điều phối phụ thuộc liên agent (`DBA → Backend → UI/UX → QC → Ops`), ma trận RACI, quản lý rủi ro (`RISK-P2-*`, `RISK-PM-*`), quy trình triển khai Synology NAS/VPS, quản trị ITSM/BCM/DORA và cổng phát hành. | • `docs/phase2_org_and_charter.md`<br>• `docs/pm_plan_access_pagination_and_security.md`<br>• `docs/security_assessment_iso_nas_report.md`<br>• `docs/enterprise_architecture_raci_and_work_plan.md` *(tài liệu này)*<br>• `docs/deploy_synology_nas.md`, `docs/deploy_vps_cloudflare.md`<br>• `docs/brain/06_OPERATIONS_RUNBOOK_AND_DECISIONS.md`<br>• `docker-compose.yml`, `docker-compose.prod.yml`, `docker-compose.synology.yml`, `render.yaml`<br>• `deploy/.env.prod.example`, `deploy/Caddyfile`, `deploy/render_entrypoint.sh`, `deploy/setup_vps.sh`<br>• `.github/workflows/render-keepalive.yml` | • `.github/workflows/ci.yml` `[Dự kiến - chưa tồn tại]`<br>• `.github/workflows/security-scan.yml` `[Dự kiến - chưa tồn tại]`<br>• `docs/bcm_dr_plan_22301.md` `[Dự kiến - chưa tồn tại]`<br>• `docs/itsm_change_incident_20000.md` `[Dự kiến - chưa tồn tại]`<br>• `docs/dora_metrics_log.md` `[Dự kiến - chưa tồn tại]`<br>• `scripts/dr_restore_drill.sh` `[Dự kiến - chưa tồn tại]` | • `git status --short` *(kiểm soát ranh giới thay đổi)*<br>• Checklist pre/post-deploy Synology NAS (`docs/phase2_org_and_charter.md` Mục 5)<br>• `TestGUT060_PostgresComposeIsolationAndMigrationContract` (`go test`) |
| **`dba-agent`**<br>*(Database Administrator)* | Thiết kế kiến trúc 4 schema PostgreSQL 16 (`core`, `telemetry`, `ops`, `compliance`), phân vùng theo tháng, index BRIN/covering, ràng buộc không plaintext, RLS, trigger bất biến audit log và quyền tối thiểu `agtech_erp_app`. | • `db/migrations/001_iso_schema.sql`<br>• `db/migrations/002_indexes_and_partitions.sql`<br>• `db/migrations/003_security_rls_and_audit_immutability.sql`<br>• `db/migrations/004_seed_metric_catalog_vi.sql`<br>• `db/migrations/005_users_and_sessions.sql`<br>• `db/migrations/006_phase2_token_access_and_reports.sql`<br>• `docs/iso_database_architecture.md`<br>• Tham vấn SQL schema tại `services/erp-platform/internal/repository/postgres_mirror.go` và `services/axisstream-bridge/src/axisstream_bridge/infrastructure/storage/{postgres_store.py,state_store.py}` | • `db/migrations/007_hardening_admin_seed_and_retention.sql` `[Dự kiến - chưa tồn tại]` *(sửa `ON CONFLICT DO NOTHING` cho `APP-03` và chính sách lưu trữ/xóa log)*<br>• `docs/db_data_dictionary_iso8000.md` `[Dự kiến - chưa tồn tại]` *(từ điển dữ liệu ISO 8000/25012 & chính sách retention)* | • `.\.venv\Scripts\python.exe -m pytest -q tests/unit/test_postgres_store.py` (`test_ut_072`..`test_ut_075`)<br>• `go test -count=1 ./internal/repository/...`<br>• Kiểm tra hợp đồng zero-plaintext trong `db/migrations/*.sql` |
| **`backend-agent`**<br>*(Backend Engineer)* | Triển khai mã nguồn Go ERP & Python Bridge: cấu hình fail-closed, mã hóa AES-256-GCM & token rotation, AuthN/RBAC/lockout/CSRF, truy vấn SQL tham số hóa, tracking MAC/ARP/fingerprint, email STARTTLS, OpenAPI, logging/OTel, đóng gói container & pin hash phụ thuộc. | • `services/erp-platform/cmd/erp-server/main.go`<br>• `services/erp-platform/go.mod`, `go.sum`, `Dockerfile`<br>• `services/erp-platform/internal/{api,bridgeclient,config,domain,logger,realtime,repository,security,service}/*.go` *(ngoại trừ `internal/api/static/` và `*_test.go`)*<br>• `services/axisstream-bridge/{pyproject.toml,requirements.txt,Dockerfile}`<br>• `services/axisstream-bridge/src/axisstream_bridge/{application,core,domain,infrastructure,interfaces}/**/*.py`<br>• `Dockerfile.render`, `docs/iso_security_27001.md`, `docs/brain/01_SYSTEM_ARCHITECTURE.md`..`04_API_AND_DATA_CONTRACTS.md` | • `docs/api/openapi_erp.yaml` & `docs/api/openapi_bridge.yaml` `[Dự kiến - chưa tồn tại]` *(hiện chỉ có runtime `app.openapi()` tại Python Bridge)*<br>• `.dockerignore` `[Dự kiến - chưa tồn tại]` *(ở thư mục gốc repo)*<br>• `services/axisstream-bridge/requirements-dev.txt` & `requirements.txt` khóa hash SHA-256 `[Dự kiến - chưa tồn tại]`<br>• Gói OTel SDK/instrumentation trong `internal/telemetry/` & `bridge/core/logging.py` `[Dự kiến - chưa tồn tại]` | • Go: `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`<br>• Python: `.\.venv\Scripts\python.exe -m pytest -q` (gồm `UT-050`, `UT-051`, `UT-053`)<br>• Công cụ dự kiến: `govulncheck ./...`, `pip-audit`, `golangci-lint` `[Dự kiến - chưa tồn tại]` |
| **`uiux-agent`**<br>*(UI/UX Engineer)* | Thiết kế & triển khai giao diện nhúng (`//go:embed static` — **không có `frontend/` hay `package.json`**): tuân thủ WCAG 2.2 AA, ISO 9241 / ISA-101, Light/Dark tokens `.u417`/`.u062`, responsive `<=1024/768/480px` & `.mobile-cards`, hiển thị `UTC+7` (`window.ERPTime`), chuẩn hóa tiếng Việt (`getMetricMeta`), `escapeHtml()`, `addEventListener`, `<iframe sandbox="">`. | • `services/erp-platform/internal/api/static/{index.html,login.html,module-view.html,favicon.svg}`<br>• `services/erp-platform/internal/api/static/css/{app.css,login-u062.css,sidebar-u417.css,tokens.css}`<br>• `services/erp-platform/internal/api/static/js/{app.js,charts.js,icons.js,inspector.js,login-u062.js,map-engine.js,module-view.js,sidebar-u417.js,ui-guard.js}`<br>• `services/erp-platform/internal/api/static/img/logo.png`, `vendor/{leaflet.min.css,leaflet.min.js,lucide.min.js}`<br>• `docs/brain/05_DASHBOARD_UX_AND_CHARTS.md` | • `docs/ux_accessibility_wcag_iso9241.md` `[Dự kiến - chưa tồn tại]` *(bảng kiểm tra tương phản màu, bàn phím, `44x44px`, ISA-101)*<br>• *(Ghi chú: Tuyệt đối không tạo `frontend/` hoặc `package.json` trừ khi có quyết định kiến trúc mới)* | • `go test -count=1 ./internal/api -run "TestGUT0(27\|32\|33\|34\|37\|41\|42\|46\|47\|51\|52\|53\|56\|57\|58\|62\|63\|64\|65\|66\|67\|68\|69\|73\|74)"`<br>• Kiểm tra bằng chứng DOM, zero `onclick=`, `escapeHtml()`, CSP `script-src 'self'` |
| **`qc-agent`**<br>*(Quality Control)* | Thực thi kiểm thử tự động Go (`*_test.go`) & Python (`pytest`), rà soát hợp đồng schema/bảo mật/UI tĩnh, duy trì ma trận truy vết ISO/IEC/IEEE 29119, vận hành cổng quét lỗ hổng/SBOM và xác nhận bằng chứng diễn tập DR. | • `services/erp-platform/internal/**/*_test.go` *(11 tệp, 86 hàm `Test*`)*<br>• `services/axisstream-bridge/tests/{fixtures,security,unit}/**/*.py` *(11 tệp test, 75 test)*<br>• `docs/traceability_matrix_29119.md`<br>• Tham chiếu kiểm định: `docs/security_assessment_iso_nas_report.md` | • Cập nhật chỉ mục `UT-075` & `G-UT-063..073` vào `docs/traceability_matrix_29119.md` và mở rộng `test_ut_054` `[Dự kiến - chưa tồn tại]`<br>• `scripts/verify_all.ps1` `[Dự kiến - chưa tồn tại]`<br>• `sbom/` *(CycloneDX/SPDX + báo cáo `trivy`/`govulncheck`/`pip-audit`)* `[Dự kiến - chưa tồn tại]`<br>• `docs/dr_drill_records/` `[Dự kiến - chưa tồn tại]` | • 1. `go vet ./...`<br>• 2. `go test -count=1 ./...`<br>• 3. `go build ./cmd/erp-server`<br>• 4. `.\.venv\Scripts\python.exe -m pytest -q`<br>• 5. `git status --short`<br>• Cổng Phase 3 dự kiến: `govulncheck`, `pip-audit`, `trivy` `[Dự kiến]` |

---

## Phần 3 — Ma trận RACI Tổng hợp 20 Tiêu chuẩn × 6 Agent & Phân rã Chi tiết

### 3.1 Ma trận RACI Tổng hợp — 20/20 Tiêu chuẩn (3 Phase)

> **Kiểm tra bất biến**: Mỗi dòng tiêu chuẩn dưới đây có **đúng 1 `A`** và **ít nhất 1 `R`** across 6 cột agent (`po-agent`, `pm-agent`, `dba-agent`, `backend-agent`, `uiux-agent`, `qc-agent`).

| Mã / Phase | Tiêu chuẩn | `po-agent` | `pm-agent` | `dba-agent` | `backend-agent` | `uiux-agent` | `qc-agent` | Thành phần / Tài liệu sở hữu trong repo *(Thực tế vs `[Dự kiến]`)* | Cổng kiểm chứng & Tiêu chí nghiệm thu |
|---|---|---|---|---|---|---|---|---|---|
| **P1-01**<br>Phase 1 (1/7) | **ISO/IEC 25010:2023** | **A** | C | C | **R** | **R** | **R** | **Thực tế**: `docs/iso_architecture_42010.md`, `services/erp-platform/internal/{service,api}/*.go`, `internal/api/static/*`, `services/axisstream-bridge/src/**`, `docs/traceability_matrix_29119.md`.<br>`[Dự kiến]`: `docs/requirements/` *(bảng chỉ tiêu 8 đặc tính chất lượng)*. | `go test -count=1 ./...` (86 tests), `pytest -q` (75 tests), `UT-052` (SLA 15.000 dòng `tbncorp.weather`), `G-UT-015..028`. |
| **P1-02**<br>Phase 1 (2/7) | **ISO/IEC 25012:2008** | **A** | I | C | **R** | I | **R** | **Thực tế**: `services/axisstream-bridge/src/axisstream_bridge/domain/{models.py,normalizers.py}`, `services/erp-platform/internal/domain/{models.go,governance.go}`.<br>`[Dự kiến]`: `docs/db_data_dictionary_iso8000.md` *(mục tiêu Accuracy/Completeness/Currentness)*. | `UT-006..UT-011`, `UT-027` (`SchemaDriftError`), `UT-030` (`NO_DATA`), `UT-034`, `G-UT-010` (dedup). |
| **P1-03**<br>Phase 1 (3/7) | **WCAG 2.2 AA** | **A** | C | I | I | **R** | C | **Thực tế**: `services/erp-platform/internal/api/static/css/{tokens.css,app.css,sidebar-u417.css,login-u062.css}`, `static/js/sidebar-u417.js`, `static/{index,login,module-view}.html`.<br>`[Dự kiến]`: `docs/ux_accessibility_wcag_iso9241.md`. | `G-UT-057` (keyboard + `prefers-reduced-motion` + contrast tokens), `G-UT-058` (`>=44x44px` mobile/touch), `G-UT-062`. |
| **P1-04**<br>Phase 1 (4/7) | **OWASP ASVS 5.0** | **A** | C | **R** | **R** | **R** | C | **Thực tế**: `internal/api/{middleware,auth_handlers,handlers,phase2_handlers}.go`, `internal/security/{auth,crypto,token}.go`, `db/migrations/005_users_and_sessions.sql`, `static/js/{app,inspector,map-engine,charts,module-view}.js`, `bridge/interfaces/api/security.py`.<br>`[Dự kiến]`: Vá `APP-01..09`, `db/migrations/007_*`. | `UT-042`, `UT-050`, `UT-051`, `UT-063`, `UT-066`, `G-UT-025`, `G-UT-038`, `G-UT-045`, `G-UT-061`, `G-UT-073`, cùng test `401`/`403`/`423`/CSRF/`escapeHtml` `[Dự kiến]`. |
| **P1-05**<br>Phase 1 (5/7) | **OpenAPI** | **A** | C | I | **R** | C | C | **Thực tế**: `services/axisstream-bridge/src/axisstream_bridge/interfaces/api/app.py` *(runtime `app.openapi()` 3.1)*, `internal/api/{router,handlers,phase2_handlers}.go`, `docs/brain/04_API_AND_DATA_CONTRACTS.md`.<br>`[Dự kiến]`: `docs/api/openapi_erp.yaml`, `docs/api/openapi_bridge.yaml`. | `UT-043`, `UT-045` (RFC 9457), `UT-053` (OpenAPI 3.1 validation), `G-UT-026` (`application/problem+json`), `Phase2-PAG-UT` (`page`, `page_size`, `total_count`, `total_pages`). |
| **P1-06**<br>Phase 1 (6/7) | **Database Engineering Checklist** | C | **A** | **R** | C | I | **R** | **Thực tế**: `db/migrations/001_iso_schema.sql`..`006_phase2_token_access_and_reports.sql`, `docs/iso_database_architecture.md`, `tests/unit/test_postgres_store.py`.<br>`[Dự kiến]`: `db/migrations/007_*`. | `UT-072`, `UT-073`, `UT-074`, `test_ut_075_phase2_migration_contract` (bắt buộc zero plaintext secret, partition, BRIN, RLS, `GRANT agtech_erp_app`). |
| **P1-07**<br>Phase 1 (7/7) | **CI/CD và Automated Testing** | C | **A** | C | **R** | C | **R** | **Thực tế**: `.github/workflows/render-keepalive.yml`, `services/erp-platform/internal/**/*_test.go`, `services/axisstream-bridge/tests/**/*.py`, `docs/traceability_matrix_29119.md`.<br>`[Dự kiến]`: `.github/workflows/ci.yml`, `scripts/verify_all.ps1`. | `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`, `.\.venv\Scripts\python.exe -m pytest -q`, `UT-054` *(chờ cập nhật bounds 75/74)*. |
| **P2-01**<br>Phase 2 (1/7) | **ISO 9241 Series** | **A** | C | I | I | **R** | C | **Thực tế**: `services/erp-platform/internal/api/static/css/*.css`, `static/js/{app,charts,inspector,map-engine,module-view,sidebar-u417}.js`, `docs/brain/05_DASHBOARD_UX_AND_CHARTS.md`.<br>`[Dự kiến]`: `docs/ux_accessibility_wcag_iso9241.md`. | `G-UT-037` (ISA-101), `G-UT-056`, `G-UT-057`, `G-UT-058` (`min-width:0`, `.mobile-cards` `data-label`), `G-UT-062`, `G-UT-073`, `G-UT-074`. |
| **P2-02**<br>Phase 2 (2/7) | **ISO/IEC 9075** | C | **A** | **R** | **R** | I | C | **Thực tế**: `db/migrations/001`..`006`, `internal/repository/postgres_mirror.go`, `bridge/infrastructure/storage/{postgres_store.py,state_store.py}`.<br>`[Dự kiến]`: Kiểm tra phân trang PostgreSQL `LIMIT $1 OFFSET $2` khi nâng cấp DB query. | Rà soát zero nối chuỗi SQL (`$1`/`?`/`%s` binding), `UT-072..075`, `go test -count=1 ./internal/repository/...`. |
| **P2-03**<br>Phase 2 (3/7) | **ISO 8000 Series** | **A** | I | **R** | **R** | **R** | C | **Thực tế**: `db/migrations/001` (`timestamptz`) & `004_seed_metric_catalog_vi.sql`, `bridge/domain/normalizers.py`, `internal/domain/*.go`, `static/js/app.js` (`window.ERPTime`, `getMetricMeta`).<br>`[Dự kiến]`: `docs/db_data_dictionary_iso8000.md`. | `UT-006..UT-011` (UTC ISO 8601, Epoch-1970 sentinel, ISO 80000 units), `UT-034`, `UT-073`, `G-UT-056` (chuẩn hóa nhãn & đơn vị tiếng Việt). |
| **P2-04**<br>Phase 2 (4/7) | **NIST SSDF** | C | **A** | C | **R** | C | **R** | **Thực tế**: `internal/config/config.go`, `internal/api/{handlers,middleware}.go`, `internal/bridgeclient/client.go`, `internal/service/erp_service.go`, `bridge/core/config.py`, `docs/security_assessment_iso_nas_report.md`.<br>`[Dự kiến]`: Vá `APP-03`, `APP-05`, `APP-06`, `APP-08` (fail-closed prod, CSV formula escape, `ListAudit <= 500`, `PathEscape`). | `UT-050` (static secret scan), `UT-051` (path traversal), `G-UT-002` (config validation), plus test fail-closed & CSV `'=...` `[Dự kiến]`. |
| **P2-05**<br>Phase 2 (5/7) | **OpenTelemetry** | C | **A** | I | **R** | I | C | **Thực tế**: `internal/logger/logger.go`, `bridge/core/logging.py`, `/health/{live,ready}` & `/metrics` (`internal/api/handlers.go`, `bridge/interfaces/api/app.py`).<br>`[Dự kiến]`: OTel SDK + OTLP spans (`internal/telemetry/`, `bridge/core/logging.py`) và bổ sung redaction `encryption_key`, `database_url`, `dsn` (`APP-07`). | `UT-003`, `UT-004` (UUIDv4 `correlation_id`), `UT-044`, `UT-047`, `G-UT-004`, `G-UT-005`, `G-UT-006`, `G-UT-028`, plus test redaction `dsn`/`encryption_key` `[Dự kiến]`. |
| **P2-06**<br>Phase 2 (6/7) | **DORA Metrics** | **A** | **R** | I | C | I | **R** | **Thực tế**: Chưa có pipeline đo tự động trong repo (hiện chỉ có `.github/workflows/render-keepalive.yml`).<br>`[Dự kiến]`: `.github/workflows/ci.yml` (release tags/build duration), `docs/dora_metrics_log.md` (Deployment Frequency, Lead Time, CFR, MTTR). | Báo cáo định kỳ 4 chỉ số DORA gắn với tag phát hành & nhật ký sự cố `[Dự kiến]`. |
| **P2-07**<br>Phase 2 (7/7) | **Data Governance** | **A** | C | **R** | **R** | C | C | **Thực tế**: `db/migrations/003_security_rls_and_audit_immutability.sql`, `006_phase2_token_access_and_reports.sql`, `internal/security/token.go`, `internal/service/phase2_governance.go`, `internal/api/phase2_handlers.go`.<br>`[Dự kiến]`: `docs/data_governance_charter.md`, `db/migrations/007_*` (retention). | `G-UT-013`, `G-UT-039` (SHA-256 audit chain), `G-UT-070..074`, `Phase2-PAG-UT`, `test_ut_075_phase2_migration_contract`, `TestPhase2_*`. |
| **P3-01**<br>Phase 3 (1/6) | **ISO 22301** | **A** | **R** | C | **R** | I | C | **Thực tế**: `internal/repository/store.go` (`data/erp_state.json` atomic save), `bridge/infrastructure/storage/state_store.py` (`data/bridge_state.db`), `cmd/erp-server/main.go:100-118` (degrade an toàn khi thiếu `006`), `docs/phase2_org_and_charter.md` (`RISK-P2-05`).<br>`[Dự kiến]`: `docs/bcm_dr_plan_22301.md`, `docs/sla_slo_catalog.md` (RPO/RTO). | `G-UT-014` (atomic persistence), `UT-040` (SQLite restart persistence), `UT-067` (fallback resilience), ký duyệt BCM playbook `[Dự kiến]`. |
| **P3-02**<br>Phase 3 (2/6) | **ISO/IEC 20000-1** | **A** | **R** | C | **R** | I | C | **Thực tế**: `internal/service/erp_service.go` (Incident FSM), `internal/api/handlers.go` (`IncidentAction`), `docs/phase2_org_and_charter.md`, `docs/pm_plan_access_pagination_and_security.md`, `docs/brain/06_OPERATIONS_RUNBOOK_AND_DECISIONS.md`.<br>`[Dự kiến]`: `docs/itsm_change_incident_20000.md` *(quy trình Change/Release & SLA)*. | `G-UT-012`, `G-UT-016` (`OPEN -> ACKNOWLEDGED -> RESOLVED`), `G-UT-024`, phê duyệt Change Register `[Dự kiến]`. |
| **P3-03**<br>Phase 3 (3/6) | **ISO/IEC 27031** | **A** | **R** | C | **R** | I | C | **Thực tế**: `docker-compose.synology.yml`, `deploy/Caddyfile`, `docs/deploy_synology_nas.md`, `docs/deploy_vps_cloudflare.md`, `internal/service/phase2_governance.go` (`DRY_RUN_PREVIEW` vs `SMTP_ACTIVE`), `bridge/interfaces/api/webhooks.py`.<br>`[Dự kiến]`: Vá `TUNNEL_TOKEN` env, Access Bypass, DSM TLS Modern Profile, fail-closed `STARTTLS`, HTTPS webhook + SSRF check. | `UT-018` (TLS/redirect), `UT-048` (fail-open), `G-UT-072` (`DRY_RUN_PREVIEW`), cổng kiểm tra Synology NAS 5 bước (`docs/phase2_org_and_charter.md` Mục 5). |
| **P3-04**<br>Phase 3 (4/6) | **SLSA / SBOM** | C | **A** | I | **R** | I | **R** | **Thực tế**: `services/erp-platform/{go.mod,go.sum,Dockerfile}`, `services/axisstream-bridge/{requirements.txt,Dockerfile}`, `Dockerfile.render`, `docker-compose.synology.yml`.<br>`[Dự kiến]`: `.dockerignore`, `requirements-dev.txt`, hash-pinned `requirements.txt`, `@sha256` image digests, `.github/workflows/security-scan.yml`, `sbom/`. | `pip list` không chứa `pytest`/`respx`, `docker inspect` non-root + `cap_drop` + `read_only`, `govulncheck`, `pip-audit`, `trivy` (0 High/Critical CVE), xuất CycloneDX SBOM `[Dự kiến]`. |
| **P3-05**<br>Phase 3 (5/6) | **SRE / SLO / SLA** | **A** | C | C | **R** | I | **R** | **Thực tế**: `internal/api/{middleware.go,handlers.go}`, `bridge/infrastructure/http/{circuit_breaker.py,rate_limiter.py,client.py}`, `bridge/interfaces/api/app.py` (`/health/live`, `/health/ready`, `/metrics`).<br>`[Dự kiến]`: `docs/sla_slo_catalog.md`, `TRUSTED_PROXY_CIDRS` + eviction TTL cho `ipRateLimiter` + throttle `/api/auth/login` (`APP-05`). | `UT-013..UT-015`, `UT-044`, `G-UT-007..008`, `G-UT-028`, `G-UT-045`, cộng test trusted-proxy rate limit & error budget `[Dự kiến]`. |
| **P3-06**<br>Phase 3 (6/6) | **Disaster Recovery Testing** | C | **A** | **R** | C | I | **R** | **Thực tế**: `docs/phase2_org_and_charter.md` (Mục 5.1 `pg_dump`), `docs/deploy_synology_nas.md` (`Hyper Backup`), `docs/security_assessment_iso_nas_report.md` (`A.8.13` Partial).<br>`[Dự kiến]`: `scripts/dr_restore_drill.sh`, `docs/dr_drill_records/` *(diễn tập khôi phục định kỳ hàng quý + kiểm tra checksum + Hyper Backup AES-256 immutable)*. | Biên bản diễn tập khôi phục có checksum đối soát `synology_pg_data` / `synology_bridge_data` / `synology_erp_data` / `.env.prod` `[Dự kiến]`. |

---

### 3.2 Phân rã Chi tiết RACI — Phase 1: Core Foundation (7 Tiêu chuẩn)

Nhằm triệt tiêu sự chồng chéo khi nhiều agent cùng giữ `R`, bảng dưới đây phân tách từng tiểu hạng mục trong Phase 1:

| Mã con | Tiêu chuẩn gốc | Đầu việc cụ thể & Phạm vi | `po-agent` | `pm-agent` | `dba-agent` | `backend-agent` | `uiux-agent` | `qc-agent` | Kiểm chứng gắn kèm |
|---|---|---|---|---|---|---|---|---|---|
| **P1-01a** | `ISO/IEC 25010:2023` | Định nghĩa mục tiêu SLA/hiệu năng, khả năng tương thích & ký duyệt nghiệm thu | **A** | C | I | C | C | **R** | `docs/traceability_matrix_29119.md` (`UT-052`, `G-UT-015..028`) |
| **P1-01b** | `ISO/IEC 25010:2023` | Đảm bảo độ tin cậy, concurrency, fault-tolerance phía Go & Python Bridge | **A** | I | C | **R** | I | C | `go test -count=1 ./...`, `pytest -q` |
| **P1-02a** | `ISO/IEC 25012:2008` | Chuẩn hóa dữ liệu đầu vào, chống drift schema, cờ `NO_DATA` & dedup | **A** | I | C | **R** | I | **R** | `UT-006..011`, `UT-027`, `UT-030`, `G-UT-010` |
| **P1-03a** | `WCAG 2.2 AA` | Đảm bảo tương phản màu, `focus-visible`, phím tắt, `>=44px`, `reduced-motion` trong `static/` | **A** | I | I | I | **R** | C | `G-UT-057`, `G-UT-058`, `G-UT-062` |
| **P1-04a** | `OWASP ASVS 5.0` | Vá `APP-01..06`: Auth `GET /api/erp/v1/*` + `/modules/catalog`, RBAC Role, Lockout `423`, `Secure` cookie + CSRF, `TRUSTED_PROXY_CIDRS`, fail-closed config | **A** | C | I | **R** | I | C | `G-UT-045`, `G-UT-061` + test `401`/`403`/`423` `[Dự kiến]` |
| **P1-04b** | `OWASP ASVS 5.0` | Sửa `005_users_and_sessions.sql` tránh ghi đè hash admin (`ON CONFLICT DO NOTHING` qua migration `007` `[Dự kiến]`) (`APP-03`) | C | **A** | **R** | C | I | **R** | `UT-074` + migration test `[Dự kiến]` |
| **P1-04c** | `OWASP ASVS 5.0` | Phổ cập `escapeHtml()` trên toàn bộ JS non-Phase-2 (`app.js`, `inspector.js`, `map-engine.js`, `charts.js`, `module-view.js`) & gửi `X-CSRF-Token` (`APP-04`, `APP-09`) | **A** | I | I | C | **R** | C | `G-UT-073`, `G-UT-074` + regex XSS guard `[Dự kiến]` |
| **P1-05a** | `OpenAPI` | Duy trì OpenAPI 3.1 Python Bridge, RFC 9457, phân trang có biên & xuất `docs/api/openapi_erp.yaml` `[Dự kiến]` | **A** | C | I | **R** | C | C | `UT-045`, `UT-053`, `G-UT-026`, `Phase2-PAG-UT` |
| **P1-06a** | `Database Engineering Checklist` | Quản trị `db/migrations/001..006`, partition, BRIN, RLS, `agtech_erp_app` & test hợp đồng DB (`WBS-2.1`) | C | **A** | **R** | C | I | **R** | `UT-072`, `UT-073`, `UT-074`, `test_ut_075_phase2_migration_contract` |
| **P1-07a** | `CI/CD và Automated Testing` | Thiết lập `.github/workflows/ci.yml` `[Dự kiến]` và duy trì bộ test Go/Python không hồi quy (`WBS-2.6`) | C | **A** | I | **R** | C | **R** | `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`, `pytest -q` |

---

### 3.3 Phân rã Chi tiết RACI — Phase 2: Enterprise Engineering (7 Tiêu chuẩn)

| Mã con | Tiêu chuẩn gốc | Đầu việc cụ thể & Phạm vi | `po-agent` | `pm-agent` | `dba-agent` | `backend-agent` | `uiux-agent` | `qc-agent` | Kiểm chứng gắn kèm |
|---|---|---|---|---|---|---|---|---|---|
| **P2-01a** | `ISO 9241 Series` | Tinh chỉnh giao diện HMI/ISA-101, Light/Dark tokens, grid chống tràn (`min-width:0`, `.mobile-cards`) | **A** | C | I | I | **R** | C | `G-UT-037`, `G-UT-057`, `G-UT-058`, `G-UT-073`, `G-UT-074` |
| **P2-02a** | `ISO/IEC 9075` | Chuẩn hóa DDL PostgreSQL 16 & kiểm tra 100% truy vấn tham số hóa (`$1`/`?`/`%s`) ở Go & Python | C | **A** | **R** | **R** | I | C | `go test -count=1 ./internal/repository/...`, `UT-072..075` |
| **P2-03a** | `ISO 8000 Series` | Lưu trữ `timestamptz` UTC + danh mục metric `004_seed_metric_catalog_vi.sql` & hiển thị `UTC+7` (`ERPTime`, `getMetricMeta`) | **A** | I | **R** | **R** | **R** | C | `UT-006..011`, `UT-034`, `UT-073`, `G-UT-056` |
| **P2-04a** | `NIST SSDF` | Vá `APP-06..08`: fail-closed secrets, giới hạn `ListAudit <= 500`, làm sạch `ProblemJSON` 5xx, `PathEscape`, escape CSV (`'=+-@\t\r`), `AESGCM` Python | C | **A** | I | **R** | I | **R** | `UT-050`, `UT-051`, `G-UT-002` + test `APP-07`/`APP-08` `[Dự kiến]` |
| **P2-05a** | `OpenTelemetry` | Bổ sung từ khóa lọc log (`encryption_key`, `database_url`, `dsn`) (`APP-07`) & tích hợp OTel SDK/OTLP `[Dự kiến]` | C | **A** | I | **R** | I | C | `UT-003`, `UT-004`, `G-UT-004`, `G-UT-005`, `G-UT-028` |
| **P2-06a** | `DORA Metrics` | Xây dựng cơ chế thu thập 4 chỉ số DORA (Deploy Freq, Lead Time, CFR, MTTR) qua CI & log sự cố `[Dự kiến]` | **A** | **R** | I | C | I | **R** | `docs/dora_metrics_log.md` + CI workflow metrics `[Dự kiến]` |
| **P2-07a** | `Data Governance` | Ban hành `docs/data_governance_charter.md` `[Dự kiến]`, vận hành token TTL, truy vết truy cập, chuỗi hash audit bất biến & RLS | **A** | C | **R** | **R** | C | C | `G-UT-013`, `G-UT-039`, `G-UT-070..074`, `Phase2-PAG-UT` |

---

### 3.4 Phân rã Chi tiết RACI — Phase 3: Enterprise Governance (6 Tiêu chuẩn)

| Mã con | Tiêu chuẩn gốc | Đầu việc cụ thể & Phạm vi | `po-agent` | `pm-agent` | `dba-agent` | `backend-agent` | `uiux-agent` | `qc-agent` | Kiểm chứng gắn kèm |
|---|---|---|---|---|---|---|---|---|---|
| **P3-01a** | `ISO 22301` | Chốt mục tiêu RPO/RTO (`docs/sla_slo_catalog.md` `[Dự kiến]`), lập `docs/bcm_dr_plan_22301.md` `[Dự kiến]` & kiểm chứng store fallback offline | **A** | **R** | C | **R** | I | C | `G-UT-014`, `UT-040`, `UT-067` + BCM Sign-off `[Dự kiến]` |
| **P3-02a** | `ISO/IEC 20000-1` | Chuẩn hóa quy trình Change/Release/Incident (`docs/itsm_change_incident_20000.md` `[Dự kiến]`) & API sự cố `OPEN -> ACKNOWLEDGED -> RESOLVED` | **A** | **R** | C | **R** | I | C | `G-UT-012`, `G-UT-016`, `G-UT-024` |
| **P3-03a** | `ISO/IEC 27031` | Gia cố mạng biên Synology NAS (`TUNNEL_TOKEN` env, gỡ `/modules/catalog` khỏi Access Bypass, DSM TLS Modern, `STARTTLS` fail-closed, HTTPS webhook + SSRF) | **A** | **R** | C | **R** | I | C | Checklist 5 bước Synology NAS (`phase2_org_and_charter.md` Mục 5) + `UT-018`, `UT-048`, `G-UT-072` |
| **P3-04a** | `SLSA / SBOM` | Khắc phục `APP-10` & NAS Vector 1–3: non-root Bridge Dockerfile, `.dockerignore` `[Dự kiến]`, hash-pinned `requirements.txt`, `@sha256` images, `cap_drop`/`read_only` | C | **A** | I | **R** | I | C | `docker inspect` (non-root, `ReadonlyRootfs`), `pip list` (0 `pytest`/`respx`) |
| **P3-04b** | `SLSA / SBOM` | Thiết lập CI security & SBOM gate (`.github/workflows/security-scan.yml` `[Dự kiến]` với `govulncheck`, `pip-audit`, `trivy`, CycloneDX) | C | **A** | I | C | I | **R** | Báo cáo CI 0 High/Critical CVE & artifact `sbom/` `[Dự kiến]` |
| **P3-05a** | `SRE / SLO / SLA` | Định nghĩa SLO/Error Budget (`docs/sla_slo_catalog.md` `[Dự kiến]`), sửa `clientIP` theo `TRUSTED_PROXY_CIDRS` + TTL eviction + login throttle (`APP-05`) | **A** | C | I | **R** | I | **R** | `UT-013..015`, `UT-044`, `G-UT-007..008`, `G-UT-028`, `G-UT-045` |
| **P3-06a** | `Disaster Recovery Testing` | Thực hiện Hyper Backup AES-256 + bản sao bất biến & diễn tập khôi phục định kỳ hàng quý (`scripts/dr_restore_drill.sh`, `docs/dr_drill_records/` `[Dự kiến]`) | C | **A** | **R** | C | I | **R** | Biên bản kiểm chứng `pg_dump` / `psql` restore & checksum `[Dự kiến]` |

---

## Phần 4 — Kế hoạch Phân công Đầu việc Chi tiết Theo Từng Agent

### 4.1 `po-agent` (Product Owner)

1. **Phạm vi & Giá trị cốt lõi**: Bảo vệ mục tiêu nghiệp vụ, xác lập ranh giới tuân thủ 20 tiêu chuẩn qua 3 Phase và phê duyệt cuối cùng (`A`) cho các tiêu chí chất lượng, dữ liệu, UI/UX, bảo mật ứng dụng, Data Governance và SLA/BCM.
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - Rà soát & tái xác nhận bộ tiêu chí `AC-P2-01`..`AC-P2-06` (`docs/phase2_org_and_charter.md`) phù hợp `ISO/IEC 25010:2023`, `ISO/IEC 25012:2008`, `WCAG 2.2 AA` và `OpenAPI`.
     - Phê duyệt phạm vi xử lý `P0`–`P3` cho `APP-01`..`APP-10` trong các Hardening Sprint, đặc biệt quyết định nghiệp vụ đối với quyền truy cập `/api/tbsgagtech/v1/modules/catalog` (`APP-01`) và phân quyền 3 vai trò `ADMIN` / `OPERATOR` / `VIEWER` (`APP-02`).
   - **Phase 2**:
     - Phê duyệt chuẩn trải nghiệm công nghiệp `ISO 9241 Series` và chuẩn thời gian/đơn vị `ISO 8000 Series` (`UTC` lưu trữ, `UTC+7` hiển thị tiếng Việt).
     - Chỉ đạo phân loại dữ liệu, chủ sở hữu bảng (`core`/`telemetry`/`ops`/`compliance`), thời hạn lưu trữ log & TTL token (`Data Governance`) thông qua `docs/data_governance_charter.md` `[Dự kiến - chưa tồn tại]`.
     - Phê duyệt mục tiêu vận hành cho 4 chỉ số `DORA Metrics`.
   - **Phase 3**:
     - Xác lập và ký duyệt mục tiêu `RPO`, `RTO`, `SLO`/`SLA`, và Error Budget (`ISO 22301`, `ISO/IEC 20000-1`, `SRE / SLO / SLA`) trong `docs/sla_slo_catalog.md` `[Dự kiến - chưa tồn tại]`.
     - Tham gia cổng kiểm định độc lập M4 trước khi phát hành ra môi trường Synology NAS Internet.
3. **Phụ thuộc**: Nhận đầu vào kỹ thuật từ `pm-agent`, `backend-agent`, `dba-agent`, `uiux-agent` và bằng chứng kiểm thử từ `qc-agent`.
4. **Tài sản sở hữu**: Thực tế (`docs/phase2_org_and_charter.md` Mục 3, `docs/brain/04_API_AND_DATA_CONTRACTS.md`, `docs/iso_architecture_42010.md`); Dự kiến (`docs/data_governance_charter.md`, `docs/sla_slo_catalog.md`, `docs/requirements/` `[Dự kiến]`).
5. **Definition of Done (DoD)**: Mọi `AC` và `P0`–`P3` có tiêu chí đo lường rõ ràng, được ánh xạ 100% tới `REQ-*` trong `docs/traceability_matrix_29119.md` và có biên bản sign-off tại cổng M4.

---

### 4.2 `pm-agent` (Project Manager)

1. **Phạm vi & Giá trị cốt lõi**: Điều phối chuỗi chuyển giao 6 agent, nắm quyền `A` tại các cổng kỹ thuật & quy trình (`Database Engineering Checklist`, `CI/CD`, `ISO/IEC 9075`, `NIST SSDF`, `OpenTelemetry`, `SLSA / SBOM`, `Disaster Recovery Testing`), đồng thời trực tiếp thực thi (`R`) các tài liệu quản trị ITSM/BCM/DORA và runbook hạ tầng Synology NAS/VPS.
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - Điều phối tách sprint cho các hạng mục `P0`–`P3` từ `docs/security_assessment_iso_nas_report.md` theo nguyên tắc Sprint Decoupling (`docs/pm_plan_access_pagination_and_security.md` Mục 2.3).
     - Thiết lập cổng CI/CD tối thiểu `.github/workflows/ci.yml` `[Dự kiến - chưa tồn tại]` (chạy `go vet`, `go test`, `go build`, `pytest`) bổ sung cho `.github/workflows/render-keepalive.yml`.
     - Phê duyệt hợp đồng DB Migration (`WBS-2.1`) và cổng nghiệm thu QC (`WBS-2.6`).
   - **Phase 2**:
     - Theo dõi tiến độ xử lý `NIST SSDF` (`APP-05`, `APP-06`, `APP-08`) và tích hợp `OpenTelemetry`.
     - Xây dựng và duy trì `docs/dora_metrics_log.md` `[Dự kiến - chưa tồn tại]` ghi nhận Deployment Frequency, Lead Time, Change Failure Rate, MTTR sau mỗi release.
   - **Phase 3**:
     - Cập nhật `docs/deploy_synology_nas.md` và `docs/deploy_vps_cloudflare.md` để khắc phục các lỗ hổng truyền tải & NAS (`ISO 27033`, `ISO/IEC 27031`, NAS Vector 4 & 6): bắt buộc DSM TLS *Modern Compatibility* (TLS 1.2/1.3) + redirect HTTP→HTTPS, loại bỏ `/api/tbsgagtech/v1/modules/catalog` khỏi Cloudflare Access Bypass, cập nhật checklist DSM Antivirus Essential, DSM Firewall, Auto-Block, Security Advisor và khóa quyền SMB/AFP/NFS trên `/volume1/docker/axistech-erp`.
     - Triển khai cứng hóa `docker-compose.synology.yml` và `docker-compose.yml` trong Hardening Sprint: sửa `cloudflared` dùng biến môi trường `TUNNEL_TOKEN` thay cho `--token` CLI, cố định digest `@sha256`, bổ sung `cap_drop: ["ALL"]`, `no-new-privileges:true`, `read_only: true`, `mem_limit`/`pids_limit`, và ràng buộc `127.0.0.1` cho `docker-compose.yml`.
     - Ban hành `docs/bcm_dr_plan_22301.md` `[Dự kiến]`, `docs/itsm_change_incident_20000.md` `[Dự kiến]`, điều phối lịch diễn tập khôi phục hàng quý (`scripts/dr_restore_drill.sh` `[Dự kiến]`) và nghiệm thu `.github/workflows/security-scan.yml` `[Dự kiến]`.
3. **Phụ thuộc**: Cần `po-agent` chốt mục tiêu `RPO`/`RTO`/`SLA` và ưu tiên `P0`–`P3`; nhận bản vá từ `dba-agent`, `backend-agent`, `uiux-agent` và xác nhận xanh từ `qc-agent`.
4. **Tài sản sở hữu**: Thực tế (`docs/phase2_org_and_charter.md`, `docs/pm_plan_access_pagination_and_security.md`, `docs/security_assessment_iso_nas_report.md`, `docs/enterprise_architecture_raci_and_work_plan.md`, `docs/deploy_synology_nas.md`, `docs/deploy_vps_cloudflare.md`, `docs/brain/06_OPERATIONS_RUNBOOK_AND_DECISIONS.md`, `docker-compose*.yml`, `render.yaml`, `deploy/*`, `.github/workflows/render-keepalive.yml`); Dự kiến (`.github/workflows/{ci,security-scan}.yml`, `docs/{bcm_dr_plan_22301,itsm_change_incident_20000,dora_metrics_log}.md`, `scripts/dr_restore_drill.sh` `[Dự kiến]`).
5. **DoD**: Toàn bộ đường ống CI/Security gate hoạt động, `docker-compose.synology.yml` & runbook NAS đóng các mục `A.8.7`/`A.8.13`/`A.8.20`/`A.8.22`/`A.5.19`, và checklist 5 bước sau triển khai đạt 100%.

---

### 4.3 `dba-agent` (Database Administrator)

1. **Phạm vi & Giá trị cốt lõi**: Chịu trách nhiệm trực tiếp (`R`) về toàn vẹn kiến trúc dữ liệu PostgreSQL 16 (4 schema `core`, `telemetry`, `ops`, `compliance`), chuẩn SQL `ISO/IEC 9075`, bảo mật tầng dữ liệu (`RLS`, immutability trigger, zero plaintext), và phối hợp diễn tập khôi phục `pg_dump`/`psql`.
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - Bảo trì các migration hiện hữu `db/migrations/001_iso_schema.sql`..`006_phase2_token_access_and_reports.sql` và `docs/iso_database_architecture.md`.
     - Chuẩn bị migration mới `db/migrations/007_hardening_admin_seed_and_retention.sql` `[Dự kiến - chưa tồn tại]` trong Hardening Sprint để khắc phục `APP-03` (`005_users_and_sessions.sql:34-42` đang dùng `ON CONFLICT (email) DO UPDATE` làm ghi đè mật khẩu admin đã xoay vòng) bằng cơ chế an toàn (`ON CONFLICT DO NOTHING`) và bổ sung chính sách retention cho `compliance.api_access_logs` / `telemetry.readings`.
   - **Phase 2**:
     - Rà soát tuân thủ `ISO/IEC 9075` toàn bộ DDL và phối hợp với `backend-agent` kiểm định các truy vấn tương lai (như phân trang PostgreSQL `LIMIT $1 OFFSET $2`) tại `postgres_mirror.go` và `postgres_store.py`.
     - Lập `docs/db_data_dictionary_iso8000.md` `[Dự kiến - chưa tồn tại]` đồng bộ với `004_seed_metric_catalog_vi.sql` (`ISO 8000 Series`, `ISO 25012`, `Data Governance`), chuẩn hóa định dạng `timestamptz` UTC và quyền tối thiểu `agtech_erp_app`.
   - **Phase 3**:
     - Thiết lập cấu hình TLS PostgreSQL (`sslmode=require` khi triển khai đa host, `ISO 27033` / `A.8.20`).
     - Xây dựng và thực thi quy trình kiểm thử sao lưu/khôi phục `pg_dump -Fc` & `psql` trên volume `synology_pg_data` (xử lý `RISK-P2-05` và `A.8.13` `Disaster Recovery Testing`), kiểm tra tính toàn vẹn chuỗi hash `compliance.audit_log` và partition hàng tháng sau restore.
3. **Phụ thuộc**: Phải hoàn tất trước `backend-agent` ở mỗi thay đổi schema (`DBA → Backend`); phối hợp với `qc-agent` để viết/chạy test hợp đồng migration (`UT-072..075`).
4. **Tài sản sở hữu**: Thực tế (`db/migrations/001..006`, `docs/iso_database_architecture.md`); Tham vấn (`postgres_mirror.go`, `postgres_store.py`); Dự kiến (`db/migrations/007_*`, `docs/db_data_dictionary_iso8000.md` `[Dự kiến]`).
5. **DoD**: `pytest -q tests/unit/test_postgres_store.py` (`test_ut_072`..`test_ut_075`) & `go test -count=1 ./internal/repository/...` xanh; 0 mật khẩu/secret plaintext trong SQL; kiểm chứng restore `pg_dump` đạt checksum toàn vẹn.

---

### 4.4 `backend-agent` (Backend Engineer)

1. **Phạm vi & Giá trị cốt lõi**: Phụ trách chính (`R`) về mã nguồn dịch vụ Go (`services/erp-platform`) và Python (`services/axisstream-bridge`), bao gồm bảo mật API/Auth/RBAC/Crypto, OpenAPI, OpenTelemetry, resilience/SRE và supply-chain ở cấp ứng dụng/Dockerfile.
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - **Xử lý `OWASP ASVS 5.0` (`P0`/`P1` trong Hardening Sprint)**:
       - `APP-01`: Bắt buộc `axistech_session` hoặc `X-API-Key` trên mọi `GET /api/erp/v1/*` và `GET /api/tbsgagtech/v1/modules/catalog` (`internal/api/middleware.go`, `router.go`), chỉ giữ public cho các route token-gated `/modules/{devices,forecast}/*`.
       - `APP-02`: Nâng cấp `SessionVerifier` (`middleware.go:26`) trả về `(*security.SessionClaims, bool)` và áp dụng RBAC (`VIEWER`, `OPERATOR`, `ADMIN`) trên `handlers.go` và `phase2_handlers.go`.
       - `APP-03`: Thực thi khóa tài khoản theo thời gian (`lockedUntil` / `core.users.locked_until_utc`, trả `423 Locked` ở lần thử sai tiếp theo) trong `internal/security/auth.go` và loại bỏ `defaultAdminHash` cứng ở production.
       - `APP-04`: Bật cờ `Secure: true` trên `axistech_session` khi HTTPS / `X-Forwarded-Proto: https` (`auth_handlers.go`) và kiểm tra `Origin`/`Referer` + `X-CSRF-Token` cho `POST` dùng cookie.
       - `APP-09` (tầng HTTP header): Tách chính sách `X-Frame-Options: DENY` (route quản trị) và `CSP frame-ancestors` hợp lệ cho route `?embed=1` (`middleware.go:115`).
     - **Hoàn thiện `OpenAPI`**: Xuất và đồng bộ đặc tả tĩnh OpenAPI 3.1 `docs/api/openapi_erp.yaml` & `docs/api/openapi_bridge.yaml` `[Dự kiến - chưa tồn tại]` gắn với RFC 9457 `ProblemJSON` và metadata phân trang.
   - **Phase 2**:
     - **Xử lý `NIST SSDF` (`P0`/`P2`)**:
       - `APP-06`: Fail-closed khi `ERP_ENV=production` hoặc `AXISSTREAM_MODE=live` nếu còn fallback `"dev-*"`, `ERP_ENCRYPTION_KEY`/`AXISSTREAM_ENCRYPTION_KEY` rỗng hoặc `ERP_REQUIRE_API_KEY=false` (`internal/config/config.go`, `internal/security/token.go`, `bridge/core/config.py`).
       - `APP-07`: Nâng cấp `FieldEncryptor` (`bridge/infrastructure/security/crypto.py`) sang chuẩn `AESGCM` (`ENC:v2:` kèm tương thích đọc `ENC:v1:`), chuẩn hóa KDF HKDF-SHA256 và bổ sung `"encryption_key"`, `"database_url"`, `"dsn"` vào `sensitiveFragments` (bên cạnh `"authorization"` đã có sẵn tại dòng 18) trong `internal/logger/logger.go:12-22`.
       - `APP-08`: Giới hạn `ListAudit` `limit <= 500` (`handlers.go`), kiểm tra biên `IncidentAction`, che giấu `err.Error()` trong `ProblemJSON` 5xx (giữ `correlation_id`), áp dụng `url.PathEscape(projectID)` trong `bridgeclient/client.go`, và vô hiệu hóa CSV formula injection (`=`, `+`, `-`, `@`, `\t`, `\r` → tiền tố `'`) trong `ExportWeatherCSV` (`erp_service.go:373-391`).
     - **Triển khai `OpenTelemetry`**: Giữ nguyên JSON logging + `X-Correlation-ID` + `/metrics`, bổ sung OTel SDK/OTLP tracing spans `[Dự kiến - chưa tồn tại]` cho Go & Python Bridge.
   - **Phase 3**:
     - **`SRE / SLO / SLA` (`APP-05`)**: Triển khai `TRUSTED_PROXY_CIDRS` trong `clientIP(r)` (`middleware.go`) và `extractRequestIP` (`phase2_governance.go`), thêm TTL eviction cho `ipRateLimiter.windows`, đặt rate limit nghiêm ngặt cho `/api/auth/login` (ví dụ 10 RPM/IP), và đánh dấu độ tin cậy cho `X-Device-MAC` từ header ngoài.
     - **`ISO/IEC 27031`**: Ép fail-closed nếu SMTP không hỗ trợ `STARTTLS` (`phase2_governance.go:873-900` trong `sendSMTPStartTLS`, nhánh `client.Extension("STARTTLS")` tại dòng `895-899`), yêu cầu `https://` + chặn SSRF IP nội bộ cho `webhook_url` (`bridge/core/config.py:97`).
     - **`SLSA / SBOM` (`APP-10` & NAS Vector 1–3)**: Tách `requirements.in` / `requirements-dev.in` + pin SHA-256 (`requirements.txt`), loại `pytest`/`respx` khỏi image production, thêm `USER bridgeuser` (`uid 10002`) trong `services/axisstream-bridge/Dockerfile` & `Dockerfile.render`, và tạo `.dockerignore` `[Dự kiến - chưa tồn tại]` ở gốc repo.
3. **Phụ thuộc**: Chờ `dba-agent` hoàn tất `007_*` khi đụng schema; bàn giao API & header contracts ổn định cho `uiux-agent` và test hooks cho `qc-agent`.
4. **Tài sản sở hữu**: Thực tế (`services/erp-platform/cmd/erp-server/main.go`, `services/erp-platform/internal/{api,bridgeclient,config,domain,logger,realtime,repository,security,service}/*.go`, `go.mod`, `go.sum`, `services/erp-platform/Dockerfile`, `services/axisstream-bridge/{pyproject.toml,requirements.txt,Dockerfile,src/**}`, `Dockerfile.render`, `docs/iso_security_27001.md`, `docs/brain/01..04`); Dự kiến (`docs/api/openapi_{erp,bridge}.yaml`, `.dockerignore`, `requirements-dev.txt`, OTel packages `[Dự kiến]`).
5. **DoD**: `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`, `pytest -q` đạt 100%; các lỗ hổng `APP-01..10` được vá theo đúng sprint; container Bridge chạy non-root không chứa dev dependencies.

---

### 4.5 `uiux-agent` (UI/UX Engineer)

1. **Phạm vi & Giá trị cốt lõi**: Phụ trách chính (`R`) toàn bộ giao diện người dùng nhúng qua `//go:embed static` tại `services/erp-platform/internal/api/static/` *(lưu ý: không có thư mục `frontend/` hay `package.json`)*, đảm bảo `WCAG 2.2 AA`, `ISO 9241 Series` / ISA-101, `ISO 8000` (hiển thị `UTC+7` & đơn vị tiếng Việt), và an toàn XSS/CSP phía trình duyệt.
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - **`WCAG 2.2 AA`**: Kiểm toán và hoàn thiện tỷ lệ tương phản màu trên cả 2 theme Light/Dark (`static/css/tokens.css`), vòng sáng `:focus-visible`, điều hướng bàn phím cho sidebar `.u417` (`sidebar-u417.js`) & card đăng nhập `.u062` (`login-u062.css`), kích thước vùng chạm `>= 44x44px` trên di động, và `@media (prefers-reduced-motion: reduce)`.
     - **`OWASP ASVS 5.0` (`APP-04`, `APP-09`)**:
       - Xuất `window.ERPUtils.escapeHtml` (hoặc tái sử dụng `escapeHtml()` tại `app.js:72-79`) và bọc **100%** biến động trước khi nội suy `.innerHTML` / Leaflet `bindPopup` / `bindTooltip` ở tất cả các file non-Phase-2: `app.js` (`renderCascadingWorkflow`, `renderOverview`, `renderTelemetry`, `renderFieldsAndAssets`, `renderApiModuleDevice`, `renderAlertsOnly`), `inspector.js`, `map-engine.js`, `charts.js`, và `module-view.js`.
       - Gửi `X-CSRF-Token` (và tương thích phiên đăng nhập sau khi `APP-01`/`APP-04` bật xác thực `GET`/`CSRF`) trên mọi `fetch()` trong `app.js` & `module-view.js` mà vẫn giữ 0 inline `onclick=` dưới CSP `script-src 'self'`.
       - Giữ nguyên `<iframe id="dailyReportPreviewFrame" sandbox="">` (`index.html:605`) và giữ `const PAGE_SIZE = 20;` (`app.js:4`) cùng `const ACCESS_PAGE_SIZE = 10;`.
   - **Phase 2**:
     - **`ISO 9241 Series`**: Duy trì nhất quán chuẩn công nghiệp ISA-101, anti-overflow grid (`min-width: 0`, `minmax(0, 1fr)`), thẻ `.mobile-cards` với thuộc tính `data-label` ở các breakpoint `<= 1024px / 768px / 480px`, và bảo toàn trang phân trang Access Monitor khi nhận sự kiện SSE `sync_update`.
     - **`ISO 8000 Series`**: Chuẩn hóa hiển thị thời gian `UTC+7` (`window.ERPTime`) và bảng nhãn/tooltip tiếng Việt (`getMetricMeta`) trên cả dashboard tổng và trang độc lập `module-view.html` / `module-view.js`.
     - Lập tài liệu kiểm tra `docs/ux_accessibility_wcag_iso9241.md` `[Dự kiến - chưa tồn tại]`.
   - **Phase 3**:
     - Phối hợp trạng thái hiển thị khi backend ở chế độ offline/fallback (`ISO 22301`), thông điệp lỗi thân thiện không lộ chi tiết kỹ thuật nhạy cảm (`ProblemJSON`), và hiển thị trạng thái `DRY_RUN_PREVIEW` / `SMTP_ACTIVE` rõ ràng.
3. **Phụ thuộc**: Chờ `backend-agent` chốt hợp đồng API mới (`CSRF` header, `/access/*`, `401`/`403` handling); chuyển giao static bundle cho `qc-agent` kiểm định qua `handlers_test.go`.
4. **Tài sản sở hữu**: Thực tế (`services/erp-platform/internal/api/static/{index.html,login.html,module-view.html,favicon.svg,css/*.css,js/*.js,img/logo.png,vendor/*}`, `docs/brain/05_DASHBOARD_UX_AND_CHARTS.md`); Dự kiến (`docs/ux_accessibility_wcag_iso9241.md` `[Dự kiến]`).
5. **DoD**: Toàn bộ các hàm `TestGUT027`..`TestGUT074` trong `internal/api/handlers_test.go` (đặc biệt `TestGUT057`, `058`, `062`, `073`, `074`) xanh; zero `onclick=` nội tuyến; zero nội suy `.innerHTML` thiếu `escapeHtml()`.

---

### 4.6 `qc-agent` (Quality Control)

1. **Phạm vi & Giá trị cốt lõi**: Thực thi (`R`) kiểm định tự động toàn diện trên Go (`go vet`, `go test`, `go build`) và Python (`pytest`), giữ cổng chất lượng `ISO/IEC/IEEE 29119`, vận hành quét lỗ hổng/SBOM CI, và xác nhận bằng chứng diễn tập khôi phục thảm họa (DR).
2. **Đầu việc cụ thể theo Phase & Liên kết khoảng trống thực tế**:
   - **Phase 1**:
     - Vận hành bộ kiểm thử nền hiện có (86 Go `Test*` + 75 Python `pytest` tests) trước và sau mỗi PR/sprint.
     - Cập nhật `docs/traceability_matrix_29119.md` `[Cập nhật bổ sung dự kiến vào tài liệu hiện hữu]` để bổ sung các test đã có trong mã nguồn nhưng chưa được lập chỉ mục: **`UT-075`** (`test_ut_075_phase2_migration_contract` trong `test_postgres_store.py`) và **`G-UT-063`..`G-UT-073`** (`TestGUT063`..`TestGUT069` trong `handlers_test.go:1067-1328` và `TestGUT070`..`TestGUT073` trong `handlers_test.go:1330-1711`, cùng các `TestPhase2_*`), đồng thời mở rộng vòng kiểm tra của `test_ut_054_iso29119_traceability_matrix_completeness` (`test_p8_iso_compliance.py:211-221`).
     - Viết bộ test hồi quy cho các bản vá `OWASP ASVS 5.0` (`APP-01..04`, `APP-09`): kiểm tra `401` khi gọi `GET /api/erp/v1/*` và `/modules/catalog` không auth, `403` với vai trò `VIEWER` gọi `POST`, `423 Locked` khi thử sai đăng nhập lần thứ 5+, kiểm tra cờ `Secure` + `X-CSRF-Token`, và kiểm tra tĩnh đảm bảo 100% `.innerHTML` dùng `escapeHtml()`.
   - **Phase 2**:
     - Bổ sung unit/integration test cho `NIST SSDF` & `OpenTelemetry`: kiểm tra startup fail-closed khi có `"dev-*"` secret (`APP-06`), `ListAudit` giới hạn `<= 500`, CSV prefix `'` (`APP-08`), `logger.go` lọc `encryption_key`/`database_url`/`dsn` (`APP-07`), và `AESGCM` `ENC:v2:` trên Python Bridge.
     - Phối hợp `pm-agent` thu thập tự động tỷ lệ pass/fail CI và Change Failure Rate cho bảng `DORA Metrics`.
   - **Phase 3**:
     - Kiểm định bộ test `SRE / SLO / SLA`: `clientIP` với `TRUSTED_PROXY_CIDRS`, login rate limit `429`, TTL eviction (`APP-05`), circuit breaker & probes (`/health/live`, `/health/ready`).
     - Vận hành cổng bảo mật chuỗi cung ứng trong `.github/workflows/security-scan.yml` `[Dự kiến - chưa tồn tại]`: `govulncheck ./...`, `pip-audit`, `trivy image --severity HIGH,CRITICAL`, xuất CycloneDX SBOM vào `sbom/` `[Dự kiến]`.
     - Kiểm chứng và lưu trữ biên bản diễn tập khôi phục hàng quý tại `docs/dr_drill_records/` `[Dự kiến - chưa tồn tại]` (`Disaster Recovery Testing`).
3. **Phụ thuộc**: Nhận code/SQL/UI hoàn chỉnh từ `dba-agent`, `backend-agent`, `uiux-agent`; báo cáo kết quả trực tiếp tới `pm-agent` (M3) và `po-agent` (M4).
4. **Tài sản sở hữu**: Thực tế (`services/erp-platform/internal/**/*_test.go`, `services/axisstream-bridge/tests/**/*.py`, `docs/traceability_matrix_29119.md`); Dự kiến (cập nhật `UT-075` & `G-UT-063..073` vào `docs/traceability_matrix_29119.md`, `scripts/verify_all.ps1`, `sbom/`, `docs/dr_drill_records/` `[Dự kiến]`).
5. **DoD**: Exit code `0` cho toàn bộ 4 lệnh kiểm chứng nền (`go vet`, `go test`, `go build`, `pytest`), `0` High/Critical CVE ở Phase 3, ma trận 29119 khớp 100% mã nguồn, và `git status --short` sạch mọi tệp rác/build thừa.

---

## Phần 5 — Liên kết Truy vết ISO/IEC/IEEE 29119 & Cổng Kiểm chứng Thực thi

### 5.1 Hiện trạng Ma trận Truy vết (`docs/traceability_matrix_29119.md`) & Khoảng trống đã Quan sát

Kiểm tra trực tiếp [docs/traceability_matrix_29119.md](traceability_matrix_29119.md) (dòng 1–142) và mã nguồn kiểm thử thực tế cho thấy:
- **Tổng số dòng hiện có trong `docs/traceability_matrix_29119.md`**: **138 dòng**, gồm:
  - **Python Bridge (`74` dòng)**: `UT-001`..`UT-074` (bao quát SSRF/secrets, ISO 8601/80000, Circuit Breaker/Rate Limit, Mappers/Schema Drift, Telemetry/Outbox/SQLite, Gateway/RFC 9457/Webhook HMAC, 15k-row SLA, OpenAPI 3.1, Live AxisStream & Forecast, AEAD `ENC:v1:`, Postgres 4-schema migrations `001..005`).
  - **Go ERP Platform (`64` dòng)**: `G-UT-001`..`G-UT-062` (62 dòng covering Config/Slog/BridgeClient/Store/ERPService/SSE/REST/Security Headers/Forecast/Satellite/AES-256-GCM/SHA-256 Audit/Opaque Tokens/Sidebar `#417`/Mobile/Postgres Isolation/Login `#062`) + 2 dòng Phase 2 pagination (`Phase2-PAG-UT` và `G-UT-074` cho Access Monitor 10/page).
- **Khoảng trống / Độ trễ đồng bộ (Drift) đã được xác minh trên đĩa**:
  1. **`UT-075` đã có trong mã nguồn nhưng chưa có trong bảng**: `test_ut_075_phase2_migration_contract` đã tồn tại và chạy xanh trong `services/axisstream-bridge/tests/unit/test_postgres_store.py:239-275`, nhưng chưa được liệt kê sau `UT-074` trong `docs/traceability_matrix_29119.md`.
  2. **`G-UT-063`..`G-UT-073` đã có trong mã nguồn nhưng bị nhảy cóc trong bảng**: `TestGUT063`..`TestGUT069` (`TestGUT063_UIGuardRightClickAndDevToolsShortcutLock` .. `TestGUT069_AutoCacheBustingVersionEndpointAndAutoReload` tại `services/erp-platform/internal/api/handlers_test.go:1067-1328`) và `TestGUT070`..`TestGUT073` (`TestGUT070_TokenManualResetAndTTLAutoRotation`, `TestGUT071_APIAccessTrackingHybridMACIPAndCounts`, `TestGUT072_DailyEmailReport0700DryRunAndPreview`, `TestGUT073_Phase2UIControlsMobileCardsAndSessionAuth` tại `handlers_test.go:1330-1711`, kèm `TestPhase2_*` ở `phase2_governance_test.go`, `phase2_handlers_test.go`, `token_rotation_test.go`, `config_test.go`) đều đã tồn tại và chạy xanh, nhưng `docs/traceability_matrix_29119.md` nhảy từ `G-UT-062` (dòng 140) sang `Phase2-PAG-UT` / `G-UT-074` (dòng 141–142), thiếu `G-UT-063`..`G-UT-073`. (Đồng thời `docs/phase2_org_and_charter.md:61-62` vẫn ghi trạng thái cũ là `WBS-2.5` & `TestGUT070..073` đang Pending.)
  3. **Giới hạn của `UT-054`**: Hàm `test_ut_054_iso29119_traceability_matrix_completeness` (`services/axisstream-bridge/tests/security/test_p8_iso_compliance.py:211-221`) hiện chỉ kiểm tra sự hiện diện của `UT-001..074` và `G-UT-001..062`, cần được `qc-agent` mở rộng lên `UT-075` và `G-UT-074` ở sprint cập nhật tài liệu QC kế tiếp.

### 5.2 Cổng Kiểm chứng Nền Hiện hữu (Chạy được ngay — Baseline Verification Gates)

Mọi thay đổi mã nguồn ở các sprint thực thi sau này **bắt buộc** vượt qua các lệnh sau tại `d:\Project\2026_SATO\axisstream_erp_platform`:

| Cổng kiểm chứng | Thư mục thực thi | Lệnh chuẩn xác nhận thực tế | Kết quả chuẩn kỳ vọng | Tiêu chuẩn liên kết |
|---|---|---|---|---|
| **Gate 1 — Go Static Analysis** | `services/erp-platform` | `$env:GOCACHE="$PWD\.gocache"; $env:GOPATH="$PWD\.gopath"; go vet ./...` | Exit `0`, `0` cảnh báo | `CI/CD`, `NIST SSDF` |
| **Gate 2 — Go Unit, API & Embedded UI Tests** | `services/erp-platform` | `$env:GOCACHE="$PWD\.gocache"; $env:GOPATH="$PWD\.gopath"; go test -count=1 ./...` | Exit `0`, 8 packages `ok`, 2 `[no test files]` (`cmd/erp-server`, `internal/domain`), **86 hàm `Test*`** xanh | `ISO 25010`, `WCAG 2.2 AA`, `ISO 9241`, `OWASP ASVS`, `Data Governance` |
| **Gate 3 — Go Production Binary Build** | `services/erp-platform` | `go build -o <temp_dir>\erp-server.exe ./cmd/erp-server` *(không để lại binary rác trong repo)* | Exit `0`, biên dịch thành công | `CI/CD`, `SLSA` |
| **Gate 4 — Python Bridge Unit & ISO Security Tests** | `services/axisstream-bridge` | `.\.venv\Scripts\python.exe -m pytest -q` | Exit `0`, **75 passed** (`UT-001`..`UT-075`, gồm `test_p8_iso_compliance.py` & `test_postgres_store.py`) | `ISO 25012`, `ISO 8000`, `OpenAPI`, `DB Engineering`, `ISO 29119` |
| **Gate 5 — Scope & Hygiene Check** | Gốc repo | `git status --short` | Chỉ chứa đúng các tệp thuộc phạm vi sprint đã phê duyệt | `ISO/IEC 20000-1` (Change Control) |

### 5.3 Cổng Kiểm chứng Dự kiến cho Phase 2 & Phase 3 `[Dự kiến - chưa tồn tại]`

Khi triển khai Hardening Sprint và Phase 2/3, `pm-agent`, `backend-agent`, `dba-agent` và `qc-agent` bổ sung các cổng tự động sau:

| Giai đoạn / Tiêu chuẩn | Lệnh / Quy trình Kiểm chứng Dự kiến `[Dự kiến]` | Tiêu chí Đạt (Pass Criteria) | Agent thực thi / phê duyệt |
|---|---|---|---|
| **Phase 2 — `NIST SSDF` & `SLSA / SBOM`** | `govulncheck ./...` (`services/erp-platform`) & `pip-audit` (`services/axisstream-bridge`) `[Dự kiến]` | `0` lỗ hổng mức High/Critical chưa có bản vá hoặc miễn trừ được phê duyệt | `backend-agent` / `qc-agent` (R), `pm-agent` (A) |
| **Phase 3 — Container & Supply-Chain (`SLSA / SBOM`)** | `trivy image --severity HIGH,CRITICAL` + `cyclonedx` SBOM export trong `.github/workflows/security-scan.yml` + kiểm tra `docker inspect` (`User != root`, `ReadonlyRootfs`, `CapDrop: ALL`) `[Dự kiến]` | `0` High/Critical CVE; ảnh production không có `pytest`/`respx`; SBOM lưu vết theo release tag | `qc-agent` (R), `backend-agent` (R), `pm-agent` (A) |
| **Phase 2/3 — `OpenTelemetry` & `DORA Metrics`** | Kiểm tra OTLP trace span propagation (`traceparent` / `X-Correlation-ID`) & tự động ghi nhận 4 chỉ số DORA trong CI release `[Dự kiến]` | 100% request ERP ↔ Bridge giữ nguyên trace context; bảng DORA cập nhật tự động theo từng tag | `backend-agent` (R), `qc-agent` (R), `pm-agent` / `po-agent` (A) |
| **Phase 3 — `Disaster Recovery Testing`** | Thực thi định kỳ `scripts/dr_restore_drill.sh`: giải mã Hyper Backup AES-256 → nạp lại `pg_dump` vào DB kiểm thử → đối soát `compliance.audit_log` hash chain & checksum `[Dự kiến]` | RPO/RTO đạt ngưỡng `docs/sla_slo_catalog.md`; `0` sai lệch checksum hoặc đứt gãy audit chain | `dba-agent` (R), `qc-agent` (R), `pm-agent` (A) |
