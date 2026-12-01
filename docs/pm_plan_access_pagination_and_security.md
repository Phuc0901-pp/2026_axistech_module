# PM Implementation & Coordination Plan — Access Monitoring Pagination, QC & Security/ISO/NAS Assessment

> **Project**: `axisstream_erp_platform` (Module Axistech — Synology NAS Production Deployment)  
> **Charter Alignment**: [docs/phase2_org_and_charter.md](phase2_org_and_charter.md) (`po-agent`, `pm-agent`, `dba-agent`, `backend-agent`, `uiux-agent`, `qc-agent`)  
> **Applicable Standards**: ISO/IEC/IEEE 42010 · ISO/IEC 27001:2022 & 27002:2022 · ISO/IEC 27034 · ISO/IEC 27033 · ISO/IEC 25010:2023 · ISO/IEC/IEEE 29119 · ISO 8601 (UTC / UTC+7)  
> **Assessment Companion**: [docs/security_assessment_iso_nas_report.md](security_assessment_iso_nas_report.md)

---

## 1. Executive Objective & Scope

This plan coordinates the delivery of **R1–R4** for `axisstream_erp_platform` on Synology NAS:

1. **R1 (Dual-AI PM Evaluation & Coordination)**: Joint evaluation across functional/API/UI/QC and security/transmission/ISO/NAS dimensions, specialized agent allocation, risk governance, and continuous progress reporting.
2. **R2 (Access Monitoring 10-Record/Page Pagination — API & UI)**: Server-side and client-side pagination (default `10` records/page) for both tables in the Access Monitoring card (`#accessDevicesBody` and `#accessLogsBody`), preserving global KPIs, mobile-card responsiveness, SSE auto-refresh state, and strict CSP/XSS guardrails.
3. **R3 (QC Unit Tests & Regression)**: Comprehensive Go service, HTTP handler, and embedded static UI contract tests for 10-row pagination (first/middle/partial/out-of-range/empty pages and parameter clamping), alongside full regression of Go (`go test ./...`) and Python (`pytest`) suites.
4. **R4 (Security, Data Transmission, ISO Standards & NAS Malware Assessment)**: Read-only, evidence-backed assessment and prioritized remediation roadmap (`P0`–`P3`) without altering any existing security, authentication, or deployment configuration files during this sprint.

---

## 2. Dual-AI-Agent PM Joint Evaluation

To eliminate blind spots between feature velocity and production security on a Synology NAS, two specialized PM Evaluation Agents independently surveyed the codebase and synthesized a unified execution plan.

### 2.1 PM Evaluation Agent 1 — Feature, API, UI/UX & QC Dimension

#### A. End-to-End Trace of Access Monitoring (`#accessDevicesBody` & `#accessLogsBody`)
- **Frontend DOM (`services/erp-platform/internal/api/static/index.html`)**:
  - Inside `#tab-audit`, the Phase 2 Access Monitor card (`lines 537-582`) renders KPI summary boxes (`#accessTotalHits`, `#accessUniqueDevices`, `#accessMacKnown`, `#accessDeniedHits`) and two `<table class="data-table compact mobile-cards">` tables:
    - Devices & MAC table body: `<tbody id="accessDevicesBody"></tbody>` (`line 570`) — currently has **no** `.table-pagination` container.
    - Recent Access Logs table body: `<tbody id="accessLogsBody"></tbody>` (`line 579`) — currently has **no** `.table-pagination` container.
  - Other paginated tables in `index.html` consistently place `<div id="..." class="table-pagination"></div>` immediately below `<div class="table-wrap">` (`#alertHistoryPagination` at `line 382`, `#apiModulePagination` at `line 464`, `#auditPagination` at `line 617`).
- **Frontend Controller (`services/erp-platform/internal/api/static/js/app.js`)**:
  - `const PAGE_SIZE = 20;` (`line 4`) is explicitly asserted by `TestGUT041_WorkspaceWorkflowAndAssets` (`handlers_test.go:404`).
  - `const API_MODULE_PAGE_SIZE = 10;` (`line 5`) is asserted by `TestGUT046_ApiModuleDeviceModesAnd10RowPagination` (`handlers_test.go:483`).
  - `renderTablePagination(pagerEl, totalItems, currentPage, pageSize, onPageChange)` (`lines 133-168`) renders `.page-controls` with `Prev`, a 5-button sliding page window, `Next`, and `"Showing X-Y of Z records (${pageSize}/page)"` using `btn.addEventListener("click", ...)`. **Observed defect (`line 138`)**: when `totalItems === 0`, it hardcodes `(20 records/page)` instead of `(${pageSize} records/page)`.
  - `renderAccessMonitor()` (`lines 1528-1584`) dumps all `sum.devices` without pagination and slices `(sum.recent_logs || []).slice(0, 30)`, truncating retained history at 30 rows.
  - `/api/erp/v1/access/summary` is fetched in three places: `refreshPhase2Governance()` (`line 1642`), `refreshAll()` (`line 1706`, also invoked by SSE `sync_update` / `incident_update` at `lines 1851-1858`), and `#refreshAccessBtn` click (`line 1946`).
- **Backend API & Service (`services/erp-platform`)**:
  - Route: `mux.HandleFunc("GET /api/erp/v1/access/summary", h.GetAccessSummary)` (`internal/api/router.go:158`).
  - Handler: `GetAccessSummary(w http.ResponseWriter, _ *http.Request)` (`internal/api/phase2_handlers.go:119-121`) ignores `*http.Request` and delegates directly to `h.access.GetSummary()`.
  - Existing pagination convention: `parsePageParams(r *http.Request, defaultSize int)` (`internal/api/handlers.go:340-357`) parses `page` (default `1`, requires `> 0`) and `page_size` (default `defaultSize`, clamps `> 100` to `100`), used with `10` in `GetDeviceModule` (`handlers.go:574`) and `GetForecastModule` (`handlers.go:725`).
  - Service & Domain: `AccessTracker` (`internal/service/phase2_governance.go:46-64`) stores `devices map[string]*AccessDeviceRecord` and `logs []AccessLogRecord` (`maxLogs: 500`, hydrated from PostgreSQL at startup in `cmd/erp-server/main.go:107-112` with `200` devices / `500` logs). `GetSummary()` (`lines 344-388`) returns **all** sorted devices and caps `recent_logs` at `60` without pagination metadata.

#### B. Recommended API Pagination Contract
1. **Primary Endpoint (`GET /api/erp/v1/access/summary`)**:
   - Accept independent query parameters:
     - `devices_page` (int `>= 1`, default `1`) and `devices_page_size` (int `1..100`, default `10`)
     - `logs_page` (int `>= 1`, default `1`) and `logs_page_size` (int `1..100`, default `10`)
     - Fallback aliases: if `page` is provided without `devices_page`/`logs_page`, apply it to the omitted table(s); if `page_size` is provided without `devices_page_size`/`logs_page_size`, apply it (clamped `1..100`, default `10`). Invalid/non-positive values safely fall back to `1` / `10`.
   - Preserve all top-level KPIs across **all** tracked records (`total_hits`, `page_hits`, `api_hits`, `denied_hits`, `unique_devices`, `mac_known_devices`), keep `devices` and `recent_logs` as non-nil JSON arrays (`[]`, never `null`) sliced to the requested page, unlock all retained `t.logs` (`<= 500`) instead of capping at 60, and add:
     - `devices_pagination`: `{ "page", "page_size", "total_count", "total_pages" }`
     - `logs_pagination`: `{ "page", "page_size", "total_count", "total_pages" }`
     - Where `total_pages = (total_count + page_size - 1) / page_size` (`0` when `total_count == 0`). Out-of-range `page > total_pages` returns `[]` with accurate `total_count` and `total_pages`.
2. **Dedicated Resource Endpoints**:
   - Also expose `GET /api/erp/v1/access/devices?page=1&page_size=10` (`{ "devices": [...], "pagination": ... }`) and `GET /api/erp/v1/access/logs?page=1&page_size=10` (`{ "logs": [...], "pagination": ... }`) backed by the same `AccessTracker` pagination methods (`GetPaginatedDevices`, `GetPaginatedLogs`).
3. **Backward Compatibility**:
   - Keep `AccessTracker.GetSummary()` zero-arg signature intact for internal callers and `TestPhase2_AccessTrackerHybridMACFingerprintAndARP` (`phase2_governance_test.go:66`).
   - Existing `TestGUT071` (`handlers_test.go:1480`) and `TestPhase2_TokenGovernanceAccessSummaryDailyReportAndSessionBypass` (`phase2_handlers_test.go:95`) unmarshal `GET /api/erp/v1/access/summary` into `AccessSummary`; because test data has `< 10` items and additive `devices_pagination`/`logs_pagination` fields are backwards-compatible, all existing tests remain green.

#### C. UI/UX & QC Testability Evaluation
- **UI/UX**: Add `<div id="accessDevicesPagination" class="table-pagination"></div>` and `<div id="accessLogsPagination" class="table-pagination"></div>` in `index.html`; add `ACCESS_PAGE_SIZE = 10` alongside `state.accessDevicesPage = 1` and `state.accessLogsPage = 1` in `app.js`. Use a shared `buildAccessSummaryUrl()` helper across `refreshPhase2Governance()`, `refreshAll()`, `#refreshAccessBtn`, and pager click handlers so active pages survive SSE `sync_update` / `incident_update` refreshes. **Critical bug avoidance**: `renderAccessMonitor()` must render the server-returned 10-row slices directly (defensively `.slice(0, ACCESS_PAGE_SIZE)`) rather than re-slicing by `(page - 1) * 10` on already-paginated arrays.
- **QC Tooling Reality**: `node` and `npm` are not installed on the build host, and the repository uses no `package.json`. Per `handlers_test.go` conventions (`TestGUT023`..`TestGUT073`), frontend pagination contracts are verified hermetically inside `go test ./...` against the `embed.FS` static bundle, paired with comprehensive Go service (`phase2_governance_test.go`) and handler (`phase2_handlers_test.go`) unit tests plus Python `pytest` regression.

---

### 2.2 PM Evaluation Agent 2 — Security, Data Transmission, ISO Standards & NAS Malware Dimension

#### A. Mandatory Guardrails for This Implementation Sprint
1. **Strict Non-Modification Boundary**: Workers implementing R2/R3 MUST NOT touch `.env*`, `docker-compose*.yml`, `Dockerfile*`, `deploy/*`, `db/migrations/*`, `internal/security/*`, `internal/api/middleware.go`, `internal/api/auth_handlers.go`, or `internal/config/*`.
2. **Bounded Pagination Inputs & Parameterized Queries**:
   - Enforce `page >= 1` and `1 <= page_size <= 100` (default `10`), rejecting or normalizing negative, zero, non-numeric, or oversized values before computing slice indices—preventing memory/CPU exhaustion.
   - Any future PostgreSQL pagination queries must use strict `$1, $2` parameter binding (`LIMIT $1 OFFSET $2`).
   - Do not expose new unauthenticated PII fields or alter `ResolveClientIdentity` trust behavior in this sprint.
3. **XSS & Strict CSP Guardrails (`index.html`, `app.js`)**:
   - Preserve `escapeHtml(...)` (`app.js:69-76`) on every dynamic field inside `#accessDevicesBody` and `#accessLogsBody` (`mac_address`, `mac_source`, `device_fingerprint`, `device_key`, `client_ip`, `device_label`, `user_agent`, `resource_type`, `resource_name`, `resource_path`).
   - Maintain strict `Content-Security-Policy: script-src 'self'` (`middleware.go:119`): zero inline `onclick=` attributes; attach pagination handlers exclusively via `addEventListener` on `button.page-btn[data-page]` and validate `Number(btn.dataset.page)` against `[1, totalPages]`.
   - Leave `<iframe id="dailyReportPreviewFrame" sandbox="">` (`index.html:603`) untouched.

#### B. R4 Assessment & ISO Selection Scope
- Evaluated all 4 required R4 pillars in [docs/security_assessment_iso_nas_report.md](security_assessment_iso_nas_report.md):
  1. **Application & API Security Quality** (`services/erp-platform`, `services/axisstream-bridge`, static JS/HTML).
  2. **Data Transmission Security** (`docker-compose.synology.yml` `127.0.0.1:8088` + `agtech_internal`, Synology DSM Reverse Proxy, Cloudflare Tunnel + Access Bypass, internal Bridge/Postgres transit, upstream AxisStream & SMTP STARTTLS).
  3. **ISO Standards Control-by-Control Assessment**: Selected **ISO/IEC 27001:2022 + ISO/IEC 27002:2022**, **ISO/IEC 27034**, **ISO/IEC 27033**, and **ISO/IEC 25010:2023** (complementing existing ISO 42010 / 29119 / 8601 / 80000).
  4. **Synology NAS Virus & Malware Prevention**: Container non-root/capability/read-only hardening, `.dockerignore`, pinned dependency hashes & image digests, Synology DSM Antivirus Essential / Firewall / Security Advisor, SMB/AFP share isolation, CI vulnerability/SBOM gates, CSV formula escaping, and encrypted Hyper Backup.

---

### 2.3 Joint Synthesis & Conflict Resolution

| Topic / Tension | Agent 1 Position (Feature / QC) | Agent 2 Position (Security / ISO) | Joint PM Resolution |
|---|---|---|---|
| **Unauthenticated `GET /api/erp/v1/*`** | Existing tests (`TestGUT071`, `TestPhase2_*`) call `GET /api/erp/v1/access/summary` without session cookies or `X-API-Key`; breaking this now stalls R2/R3. | Unauthenticated `GET /api/erp/v1/*` and `/modules/catalog` is a P0 ISO 27001 A.5.15/A.8.3 non-compliance. | **Decoupled by Sprint**: Keep `middleware.go` untouched in R2/R3 so baseline tests remain green; classify `GET` auth + RBAC + catalog lockdown as **P0** in R4's remediation roadmap for the dedicated Security Hardening sprint. |
| **`PAGE_SIZE = 20` vs `10` records/page** | `TestGUT041` (`handlers_test.go:404`) explicitly asserts `PAGE_SIZE = 20` in `app.js`; Access Monitoring requires 10/page (R2). | Changing `PAGE_SIZE` globally risks regressions in Audit/Alert History tables and fails `TestGUT041`. | **Scoped Constant**: Preserve `const PAGE_SIZE = 20;` untouched; introduce `const ACCESS_PAGE_SIZE = 10;` specifically for Access Monitoring, and fix `renderTablePagination` line 138 to interpolate `${pageSize}` dynamically. |
| **Single `/access/summary` vs Split Endpoints** | Keeping `/access/summary` paginated avoids extra concurrent requests in `refreshAll()` and keeps `TestGUT071` green; separate `/access/devices` & `/access/logs` provide clean REST granularity. | Both summary and resource endpoints must enforce bounded `page` (`>=1`) and `page_size` (`1..100`) and return consistent KPIs/slices. | **Dual Support**: Implement paginated `/api/erp/v1/access/summary` (used by `app.js` `refreshAll()`) **and** register `/api/erp/v1/access/devices` and `/api/erp/v1/access/logs` sharing the same bounded `AccessTracker` service methods. |
| **Frontend JS Testing without Node.js** | `node`/`npm` are absent on the host; installing Node toolchain changes host/build assumptions. | Adding external npm toolchains introduces unpinned supply-chain risk (ISO 27001 A.5.19). | **Zero-Dependency Contract Verification**: Verify DOM IDs, JS pagination constants/query builders, `escapeHtml`, and zero `onclick=` via Go `httptest` in `handlers_test.go`, matching existing `TestGUT041`–`TestGUT073` conventions. |

---

## 3. Specialized AI Agent Task Allocation & Ownership Matrix

Aligned with the 6-role charter in [docs/phase2_org_and_charter.md](phase2_org_and_charter.md), execution is divided across specialized AI agents with strict file ownership and non-overlap boundaries:

| Agent Role & ID | Charter Mapping | Concrete Scope & Responsibilities | Exclusive Owned Files | Dependencies | Exit Criteria |
|---|---|---|---|---|---|
| **PM Evaluation Explorers (2 AI Agents)** (`teamwork_explorer_survey_1`, `teamwork_explorer_survey_2`) | `pm-agent` (Survey) | Read-only dual-dimension discovery: (1) Access Monitoring end-to-end trace, API/UI pagination & QC baseline; (2) App/API security, data transmission, ISO standards & Synology NAS malware surface. | State handoffs only (read-only on repo) | None | Baseline Go (`78` tests) & Python (`75` tests) verified; complete evidence chains delivered. |
| **PM Documentation & Security/ISO/NAS Agent** (`teamwork_worker_sec_pm`) | `pm-agent` + Security Architect | Synthesize Dual-AI PM Plan (R1) and author full R4 Security, Transmission, ISO 27001/27002/27034/27033/25010 & NAS Malware-Prevention Report. | `docs/pm_plan_access_pagination_and_security.md`<br>`docs/security_assessment_iso_nas_report.md` | M1 Surveys | Both docs verified line-by-line against repo; `git status` shows zero code/security/deploy edits. |
| **Backend + UI/UX Pagination Agent** (`teamwork_worker_impl`) | `backend-agent` + `uiux-agent` | Implement `PaginationMeta` & `AccessSummary` extensions; `AccessTracker.GetPaginatedSummary/Devices/Logs`; `/access/summary`, `/access/devices`, `/access/logs` handlers; `#accessDevicesPagination` & `#accessLogsPagination` HTML; `ACCESS_PAGE_SIZE=10`, `buildAccessSummaryUrl()`, `renderTablePagination` fix, SSE page preservation, `escapeHtml` & `addEventListener`. | `services/erp-platform/internal/domain/governance.go`<br>`services/erp-platform/internal/service/phase2_governance.go`<br>`services/erp-platform/internal/api/phase2_handlers.go`<br>`services/erp-platform/internal/api/router.go`<br>`services/erp-platform/internal/api/static/index.html`<br>`services/erp-platform/internal/api/static/js/app.js` | M1 Surveys | `go build ./cmd/erp-server` succeeds; all 10/page API & UI behaviors match `PROJECT.md` contract; zero edits to forbidden security/deploy files. |
| **QC Test & Regression Agent** (`teamwork_worker_qc`) | `qc-agent` | Add service unit tests (10/page, >25 devices/logs, partial last page, out-of-range/empty, >60 logs reachability, independent cursors), HTTP handler tests (defaults, fallbacks, clamping `>100`, invalid params, `/access/devices` & `/access/logs`), and UI static contract tests (`TestGUT074_*`); run full Go & Python suites. | `services/erp-platform/internal/service/phase2_governance_test.go`<br>`services/erp-platform/internal/api/phase2_handlers_test.go`<br>`services/erp-platform/internal/api/handlers_test.go` | M2a Impl | `go test -v -cover ./...` (all packages PASS), `go build ./cmd/erp-server` PASS, `.venv\Scripts\python.exe -m pytest -q` (75+ PASS). |
| **Independent Verification Gate** (Reviewer + Challenger + Forensic Auditor) | Release Gate (`po-agent` + Audit) | Concurrent independent verification: code/diff review, adversarial edge-case testing, integrity audit verifying zero cheating/hardcoding and strict non-modification of security/deploy files. | State verification reports only | M2a, M2b, M3 | All 3 verification roles PASS; clean `git diff` boundary confirmed. |

---

## 4. Milestone Schedule, Risk Register & Continuous Progress Reporting Protocol

### 4.1 Milestone Schedule

| Milestone | Name | Scope | Dependencies | Target Gate |
|---|---|---|---|---|
| **M1** | Dual-AI PM Survey | Parallel read-only feature/QC & security/ISO/NAS reconnaissance + baseline test run | None | Both explorer handoffs complete; baseline `78` Go + `75` Python tests green |
| **M2a** | Backend API & UI/UX Pagination | Implement 10/page pagination in `governance.go`, `phase2_governance.go`, `phase2_handlers.go`, `router.go`, `index.html`, `app.js` | M1 | `go build` & existing tests green; UI pagers wired CSP-safely |
| **M2b** | PM Plan & Security/ISO/NAS Report | Author `docs/pm_plan_access_pagination_and_security.md` and `docs/security_assessment_iso_nas_report.md` | M1 | Both docs complete, evidence-verified, zero config edits |
| **M3** | QC Unit Tests & Regression | Author service, handler, and static UI contract tests; execute full Go + Python regression | M2a | All new + existing Go & Python tests pass (`0` failures) |
| **M4** | Independent Verification & Release Gate | Concurrent Reviewer, Challenger, and Forensic Auditor checks | M2a, M2b, M3 | Unanimous gate pass; final progress summary delivered to User |

### 4.2 Delivery & Operational Risk Register

| Risk ID | Risk Description | Likelihood / Impact | Mitigation & Owner |
|---|---|---|---|
| **RISK-PM-01** | **Client-side double-slicing bug**: `app.js` slices server-paginated 10-item arrays by `(page - 1) * 10`, rendering blank tables on page `>= 2`. | Medium / High | Backend returns `devices_pagination` / `logs_pagination`; `renderAccessMonitor()` passes full `total_count` to `renderTablePagination` and renders server slice directly (`teamwork_worker_impl`, verified in M3/M4). |
| **RISK-PM-02** | **Breaking `TestGUT041` or `TestGUT071` / `TestPhase2_*`**: Altering `PAGE_SIZE = 20` or `AccessTracker.GetSummary()` signature breaks existing assertions. | Medium / High | Keep `PAGE_SIZE = 20` and `GetSummary()` intact; add `ACCESS_PAGE_SIZE = 10` and `GetPaginatedSummary(...)` (`teamwork_worker_impl` + `teamwork_worker_qc`). |
| **RISK-PM-03** | **SSE refresh resets pagination cursor**: `refreshAll()` or `#refreshAccessBtn` resets `accessDevicesPage`/`accessLogsPage` to `1` on 10s sync ticks. | High / Medium | Centralize URL building in `buildAccessSummaryUrl()` reading `state.accessDevicesPage` & `state.accessLogsPage` (`teamwork_worker_impl`). |
| **RISK-PM-04** | **Accidental modification of security/deploy configs**: Sprint worker modifies `middleware.go`, `.env*`, or `docker-compose*.yml` while addressing R4 items. | Low / Critical | Explicit non-modification lock enforced in dispatch + verified via `git status`/`git diff` by `teamwork_worker_sec_pm` and M4 Forensic Auditor. |
| **RISK-PM-05** | **Unbounded query params or CSP violation**: Missing `page_size` upper cap or inline `onclick=` breaks security/CSP (`TestGUT073`). | Low / High | Clamp `page_size` to `[1, 100]` in Go; use `addEventListener` and `escapeHtml()` in `app.js` (`teamwork_worker_impl` + `teamwork_worker_qc`). |

### 4.3 Continuous Progress Reporting Protocol

To satisfy the user requirement for **continuous progress updates**, the PM/Orchestrator maintains a 3-tier reporting loop:

1. **Agent-Level Liveness (`progress.md` & `BRIEFING.md`)**: Every worker updates `progress.md` (`Last visited: <UTC>`) at each state transition, blocker, and pre/post test execution.
2. **Inter-Agent Coordination (`send_message`)**: Upon completing any milestone (`M1`, `M2a`, `M2b`, `M3`, `M4`), each worker writes a self-contained 5-component `handoff.md` and notifies the parent orchestrator (`Sentinel`) via `send_message` with changed files, test counts, and blockers.
3. **User-Facing Milestone Updates**: The orchestrator delivers concise, factual progress updates to the user at every milestone gate (`M1 Survey Done -> M2 Parallel Impl & Docs Started -> M2a/M2b Complete -> M3 QC Green -> M4 Final Verified Delivery`), reporting exact test counts (`go test ./...`, `pytest`) and artifact paths without waiting solely for final completion.

---

## 5. Acceptance Criteria Checklist (R1–R4)

- [ ] **R1 (PM Plan & Dual-AI Evaluation)**: `docs/pm_plan_access_pagination_and_security.md` documents joint evaluation by 2 AI Agents, specialized task allocation, risk register, and continuous reporting protocol.
- [ ] **R2 (Backend Pagination)**: `GET /api/erp/v1/access/summary` (plus `/access/devices` and `/access/logs`) returns max `10` devices and `10` logs per page by default with accurate `devices_pagination` / `logs_pagination` (`page`, `page_size`, `total_count`, `total_pages`), bounded params (`1..100`), non-nil empty slices `[]`, and all `<= 500` retained logs reachable.
- [ ] **R2 (Frontend Pagination)**: `#accessDevicesBody` and `#accessLogsBody` render at most `10` rows per page with `#accessDevicesPagination` and `#accessLogsPagination` controls, mobile-card `data-label` layout, SSE/refresh page preservation, `escapeHtml()`, and CSP-compliant `addEventListener` bindings (`PAGE_SIZE = 20` preserved).
- [ ] **R3 (QC Unit Tests & Regression)**: New Go unit/handler/contract tests cover 10/page pagination, boundary/partial/empty/out-of-range/invalid params, and full `go test ./...` + `pytest` suites pass with zero failures.
- [ ] **R4 (Security, Transmission, ISO & NAS Malware Assessment)**: `docs/security_assessment_iso_nas_report.md` covers all 4 pillars with exact workspace file/line citations and `P0`–`P3` remediation roadmap, with zero modifications to existing security, auth, or deployment configurations.
