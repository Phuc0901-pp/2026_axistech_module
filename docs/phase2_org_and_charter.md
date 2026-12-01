# Module Axistech — Phase 2 Engineering Organization Charter & Delivery Plan

> **Scope**: Phase 2 Governance, Token Lifecycle Rotation, Hybrid MAC/IP Access Telemetry & Daily Vietnamese Email Reporting for **Module Axistech** (`axisstream_erp_platform/`).
> **Standards**: ISO/IEC/IEEE 42010 · ISO/IEC 27001 · ISO/IEC/IEEE 29119 · ISO 8601 (UTC / UTC+7 VN).
> **Target Environment**: Synology NAS Docker (`docker-compose.synology.yml`) with PostgreSQL 16 (`axistech_postgres`), Python Bridge (`axistech_bridge`), and Go ERP (`axistech_erp`).

---

## 1. Organization Structure (6 Specialized AI Agents)

| Role | Agent ID | Charter & Core Responsibilities | Owned Artifacts & Deliverables |
|---|---|---|---|
| **Product Owner** | `po-agent` | Defines Phase 2 business outcomes, compliance boundaries, and Acceptance Criteria (`AC-P2-01`..`AC-P2-06`); prioritizes backlog and signs off on end-to-end behavior. | Phase 2 Requirements Spec & `AC-P2-01`..`AC-P2-06` Acceptance Gates |
| **Project Manager** | `pm-agent` | Owns delivery roadmap, WBS sequencing, cross-agent RACI governance, risk register, and Synology NAS migration & cutover runbooks. | [docs/phase2_org_and_charter.md](phase2_org_and_charter.md) |
| **Database Administrator** | `dba-agent` | Designs PostgreSQL 16 schema extensions in `compliance`, indexing, zero-plaintext constraints, and least-privilege `GRANT` rules for `agtech_erp_app`. | [db/migrations/006_phase2_token_access_and_reports.sql](../db/migrations/006_phase2_token_access_and_reports.sql) |
| **Backend Engineer** | `backend-agent` | Implements Go configuration, generation-based AES-256-GCM token rotation, hybrid MAC/ARP/fingerprint access tracking, STARTTLS daily email reporting, PostgreSQL persistence, and HTTP APIs/middleware. | `services/erp-platform/` (`internal/config/config.go`, `internal/security/token.go`, `internal/domain/governance.go`, `internal/service/phase2_governance.go`, `internal/repository/postgres_mirror.go`, `internal/api/phase2_handlers.go`, `internal/api/handlers.go`, `internal/api/middleware.go`, `internal/api/router.go`, `cmd/erp-server/main.go`) |
| **UI/UX Engineer** | `uiux-agent` | Builds mobile-first Phase 2 governance controls in the Security & Audit view: token TTL/reset controls, device/access telemetry cards, and CSP-safe sandboxed `<iframe>` HTML report preview. | `services/erp-platform/internal/api/static/index.html`, `static/js/app.js`, `static/css/app.css` |
| **Quality Control** | `qc-agent` | Executes automated verification across Python migration contracts and Go unit/integration/UI suites, updates ISO 29119 traceability, and validates production builds. | `TestGUT070`..`TestGUT073`, `test_ut_075_phase2_migration_contract` (`services/axisstream-bridge/tests/unit/test_postgres_store.py`), Phase 2 Go tests, `docs/traceability_matrix_29119.md`, full `go test ./...` / `go build` / `pytest` |

### 1.1 Agent Ownership Details

1. **PO (`po-agent`)**
   - Owns `AC-P2-01` through `AC-P2-06` covering opaque token rotation (`dev_...` / `fcp_...`), hybrid device identification, daily 07:00 UTC+7 reporting to `phphuc0539@gmail.com`, and CSP-compliant UI previewing.
2. **PM (`pm-agent`)**
   - Coordinates dependency sequencing: `DBA (006 SQL)` -> `Backend (Go domain/service/repo/API)` -> `UI/UX (static dashboard controls)` -> `QC (G-UT-070..073 & regression)` -> `Synology NAS Migration`.
3. **DBA (`dba-agent`)**
   - Maintains `db/migrations/006_phase2_token_access_and_reports.sql` defining 5 tables in `compliance` (`token_rotation_policy`, `token_rotation_history`, `api_access_devices`, `api_access_logs`, `email_report_logs`), 4 descending timestamp indexes (`idx_compliance_rot_hist_ts`, `idx_compliance_access_devices_last`, `idx_compliance_access_logs_ts`, `idx_compliance_email_reports_ts`), and conditional `GRANT SELECT, INSERT, UPDATE` to `agtech_erp_app`.
4. **Backend (`backend-agent`)**
   - `internal/config/config.go`: Loads and validates `SMTP_HOST`, `SMTP_PORT` (default `587`), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, `REPORT_RECIPIENT_EMAIL` (default `phphuc0539@gmail.com`), `REPORT_HOUR_VN` (default `7`, `0..23`), and `TOKEN_DEFAULT_TTL_DAYS` (default `7`, `0..365`), redacting `SMTPPassword` in `Config.String()`.
   - `internal/security/token.go`: Extends `ResourceTokenCodec` with `TokenPolicyState`, `TokenRotationEvent`, generation-salted AES-256-GCM key derivation, `UpdatePolicy`, `RotateManual`, `CheckAndAutoRotate`, `LoadState`, and persistence hooks.
   - `internal/domain/governance.go`: Defines `AccessDeviceRecord`, `AccessLogRecord`, `AccessSummary`, and `EmailReportRecord`.
   - `internal/service/phase2_governance.go`: Implements `AccessTracker` (header MAC, `/proc/net/arp`, `FP-...` fingerprint fallback, `StatsSince`, 500-log cap, async DB hooks) and `DailyReportService` (07:00 UTC+7 ticker, `DRY_RUN_PREVIEW` vs `SMTP_ACTIVE`, Vietnamese HTML rendering with `html.EscapeString`, `STARTTLS` TLS 1.2+ dispatch).
   - `internal/repository/postgres_mirror.go`: Implements CRUD/hydration methods for all 5 `compliance.*` Phase 2 tables.
   - `internal/api/phase2_handlers.go`, `internal/api/handlers.go`, `internal/api/middleware.go`, `internal/api/router.go`, `cmd/erp-server/main.go`: Exposes `/api/erp/v1/tokens/policy`, `/api/erp/v1/tokens/rotate`, `/api/erp/v1/access/summary`, `/api/erp/v1/reports/daily`, `/api/erp/v1/reports/send-now`; tracks `API_PAGE` and `API_DATA` hits; allows authenticated `axistech_session` cookies alongside `X-API-Key` for `POST` mutations; starts background schedulers.
5. **UI/UX (`uiux-agent`)**
   - Extends `static/index.html`, `static/js/app.js`, and `static/css/app.css` with mobile-responsive cards/tables (`mobile-cards`, `<= 768px` / `<= 480px` breakpoints) for token lifecycle management, tracked access devices/logs, and sandboxed report preview.
6. **QC (`qc-agent`)**
   - Verifies migration contract (`test_ut_075_phase2_migration_contract`), backend unit/handler tests, and Phase 2 UI/API integration gates (`TestGUT070`..`TestGUT073`), followed by full Go/Python test execution and binary build verification.

---

## 2. Phase 2 WBS Deliverables & RACI Matrix

Legend: **R** = Responsible (Executes) · **A** = Accountable (Approves/Signs Off) · **C** = Consulted · **I** = Informed

| WBS | Phase 2 Deliverable | Primary Artifacts | `po-agent` | `pm-agent` | `dba-agent` | `backend-agent` | `uiux-agent` | `qc-agent` |
|---|---|---|---|---|---|---|---|---|
| **WBS-2.1** | **DB Migration (`006_phase2_token_access_and_reports.sql`)** | `db/migrations/006_phase2_token_access_and_reports.sql`, `services/axisstream-bridge/tests/unit/test_postgres_store.py` (`test_ut_075_phase2_migration_contract`) | C | A | R | C | I | R (contract) |
| **WBS-2.2** | **Token Rotation & TTL Policy** | `internal/security/token.go`, `internal/api/phase2_handlers.go`, `internal/repository/postgres_mirror.go`, `cmd/erp-server/main.go` | A | C | C | R | I | C |
| **WBS-2.3** | **Hybrid MAC/IP Access Tracking** | `internal/domain/governance.go`, `internal/service/phase2_governance.go`, `internal/api/handlers.go`, `internal/api/router.go` | A | C | C | R | C | C |
| **WBS-2.4** | **07:00 UTC+7 Daily Email Report** | `internal/config/config.go`, `internal/service/phase2_governance.go`, `internal/api/phase2_handlers.go`, `cmd/erp-server/main.go` | A | C | C | R | C | C |
| **WBS-2.5** | **Mobile & Security Governance UI** | `static/index.html`, `static/js/app.js`, `static/css/app.css`, `internal/api/middleware.go` | A | C | I | C | R | C |
| **WBS-2.6** | **QC Verification & Release Gate** | `TestGUT070`..`TestGUT073`, `test_ut_075_phase2_migration_contract`, `internal/security/token_rotation_test.go`, `internal/service/phase2_governance_test.go`, `internal/api/phase2_handlers_test.go`, `internal/config/config_test.go` | C | A | C | C | C | R |

### 2.1 Observed Implementation Status Snapshot

| WBS | Current Workspace Status | Evidence Observed |
|---|---|---|
| **WBS-2.1 (DB Migration)** | Implemented & contracted | `db/migrations/006_phase2_token_access_and_reports.sql` created; `test_ut_075_phase2_migration_contract` present in `services/axisstream-bridge/tests/unit/test_postgres_store.py`. |
| **WBS-2.2..2.4 (Go Backend)** | Implemented with unit/handler tests | `config.go`, `token.go`, `governance.go`, `phase2_governance.go`, `postgres_mirror.go`, `phase2_handlers.go`, `handlers.go`, `middleware.go`, `router.go`, `main.go` and Go `TestPhase2_*` suites present. |
| **WBS-2.5 (Mobile/Security UI)** | Pending `uiux-agent` delivery | Phase 2 governance UI panels and sandboxed preview elements are not yet added to `static/index.html`, `static/js/app.js`, or `static/css/app.css`. |
| **WBS-2.6 (QC `TestGUT070`..`073` & Matrix)** | Pending `qc-agent` final gate | `TestGUT070`..`TestGUT073` and Phase 2 rows in `docs/traceability_matrix_29119.md` are scheduled after WBS-2.5 completion. |

---

## 3. Acceptance Criteria Summary (`AC-P2-01`..`AC-P2-06`)

| ID | Requirement Area | Acceptance Criteria | Technical Verification & Contract |
|---|---|---|---|
| **AC-P2-01** | **Default 7-Day TTL & Policy Persistence** | Resource token policy defaults to `generation = 1`, `ttl_days = 7`, `auto_rotate_enabled = true`, and `next_rotation_utc = rotated_at_utc + 7 days`. Administrators can update `ttl_days` (`0..365`) and `auto_rotate_enabled` via `POST /api/erp/v1/tokens/policy` and inspect policy + history via `GET /api/erp/v1/tokens/policy`. State persists in `compliance.token_rotation_policy` and `compliance.token_rotation_history`. | `db/migrations/006_phase2_token_access_and_reports.sql`; `ResourceTokenCodec.UpdatePolicy` & `CheckAndAutoRotate`; `TestPhase2_TokenRotationLifecycleAndRejection`; `TestGUT070` (target). |
| **AC-P2-02** | **Manual Token Reset & Immediate Revocation** | Triggering `POST /api/erp/v1/tokens/rotate` immediately increments `generation`, generates a new random `rotation_salt`, records a `MANUAL` event in `compliance.token_rotation_history` and `TOKEN_ROTATED_MANUAL` in the SHA-256 audit chain, and rejects all prior-generation `dev_...` / `fcp_...` tokens with HTTP `400` (`"resource token expired or rotated"`). Authenticated dashboard sessions (`axistech_session`) can execute governance `POST` endpoints even when `ERP_REQUIRE_API_KEY=true`. | `ResourceTokenCodec.RotateManual`; `RouterSecurityOptions.SessionVerifier` in `middleware.go`/`router.go`; `TestPhase2_TokenGovernanceAccessSummaryDailyReportAndSessionBypass`. |
| **AC-P2-03** | **Hybrid MAC / ARP / Fingerprint & IP Tracking** | Every standalone module page (`API_PAGE` on `/tbsgagtech/v1/modules/...`) and data API (`API_DATA` on `/api/tbsgagtech/v1/modules/...`) resolves client IP (`CF-Connecting-IP` -> `X-Forwarded-For` -> `X-Real-IP` -> `RemoteAddr`), checks `X-Device-MAC`/`X-Client-MAC` (`HEADER_X_DEVICE_MAC`), then `/proc/net/arp` (`LAN_ARP`, ignoring `00:00:00:00:00:00`), and otherwise generates deterministic `FP-<12HEX>` (`INTERNET_FINGERPRINT`) from `SHA-256(ip\|ua)`. Aggregates per-device hit counts (`page_hits`, `api_hits`, `denied_hits`) in `compliance.api_access_devices` and events in `compliance.api_access_logs`, exposed via `GET /api/erp/v1/access/summary`. | `AccessTracker.ResolveClientIdentity`, `RecordAccess`, `GetSummary`; `TestPhase2_AccessTrackerHybridMACFingerprintAndARP`; `TestGUT071` (target). |
| **AC-P2-04** | **07:00 AM UTC+7 Daily Vietnamese Report** | `DailyReportService` schedules once daily at `07:00 UTC+7` (`REPORT_HOUR_VN=7`, `Asia/Ho_Chi_Minh`) targeting `phphuc0539@gmail.com` (`REPORT_RECIPIENT_EMAIL` default). Computes last-24h `total_hits`, `page_hits`, `api_hits`, `denied_hits`, `unique_devices`, and top 10 devices, rendering an escaped Vietnamese HTML report (`renderDailyReportHTML`) stored in `compliance.email_report_logs`. Manual preview/trigger is exposed via `GET /api/erp/v1/reports/daily` and `POST /api/erp/v1/reports/send-now`. | `DailyReportService.StartScheduler`, `GenerateAndDispatch`, `StatsSince`; `TestPhase2_DailyReportDryRunAndVietnameseHTML`. |
| **AC-P2-05** | **Safe Dual Delivery Mode (`DRY_RUN_PREVIEW` vs `SMTP_ACTIVE`)** | When `SMTP_HOST`, `SMTP_USERNAME`, or `SMTP_PASSWORD` is unset, `DailyReportService.Mode()` defaults to `DRY_RUN_PREVIEW`, persisting rendered HTML previews without attempting external SMTP connections. When all three are configured, mode switches automatically to `SMTP_ACTIVE` using `STARTTLS` (`MinVersion: tls.VersionTLS12`) on port `587`, recording `SMTP_SENT` or `SMTP_FAILED` with sanitized headers. | `DailyReportService.Mode()`, `sendSMTPStartTLS`, `Config.Validate()`, `TestPhase2_ConfigSMTPDefaultsValidationAndMasking`; `TestGUT072` (target). |
| **AC-P2-06** | **Strict CSP, Zero-Plaintext & Sandboxed Iframe UI Preview** | Frontend governance controls in `static/index.html`, `static/js/app.js`, and `static/css/app.css` render mobile-first without violating strict CSP (`script-src 'self'`, `X-Frame-Options: DENY`). Daily report HTML previews render inside a sandboxed `<iframe sandbox>` (`srcdoc`) to isolate rendered email HTML from ERP scripts/DOM, and zero plaintext passwords/SMTP secrets exist in migrations, code, or git. | `middleware.go` CSP headers; `test_ut_075_phase2_migration_contract`; UI sandboxed `<iframe>` (`TestGUT073` target). |

---

## 4. Security Risk Register & Mitigations

| Risk ID | Risk Description | Likelihood / Impact | Technical Mitigation Implemented / Planned | Verification Reference |
|---|---|---|---|---|
| **RISK-P2-01** | **Layer-2 MAC Boundary Across Internet / Reverse Proxy**: Ethernet MAC addresses are stripped at the first Layer-3 router hop and never traverse the public Internet, Cloudflare Tunnel, or Synology Reverse Proxy. | High / Medium | `AccessTracker.ResolveClientIdentity` implements a 3-tier fallback: (1) explicit `X-Device-MAC` / `X-Client-MAC` header (`HEADER_X_DEVICE_MAC`), (2) local `/proc/net/arp` lookup for direct LAN clients (`LAN_ARP`, rejecting all-zero `00:00:00:00:00:00` entries), and (3) deterministic `INTERNET_FINGERPRINT` (`FP-<12HEX>` via `SHA-256(client_ip\|user_agent)`) keyed as `fp:FP-...` so remote clients remain uniquely trackable without fake MACs. | `phase2_governance.go` (`ResolveClientIdentity`, `lookupARPMAC`); `TestPhase2_AccessTrackerHybridMACFingerprintAndARP`. |
| **RISK-P2-02** | **Reverse Proxy / Cloudflare Client IP Spoofing or Masking**: Behind `cloudflared` or Synology DSM Reverse Proxy, `r.RemoteAddr` reflects the proxy loopback/bridge IP (`127.0.0.1` or Docker bridge) rather than the caller's IP. | High / Medium | `extractRequestIP` prioritizes `CF-Connecting-IP`, then the first entry of `X-Forwarded-For`, then `X-Real-IP`, before falling back to `RemoteAddr`. Proxy deployments should restrict direct container access (`127.0.0.1:8088:8080` in `docker-compose.synology.yml`) so untrusted callers cannot forge forwarding headers directly against port `8080`. | `phase2_governance.go` (`extractRequestIP`); `docker-compose.synology.yml` (`127.0.0.1:8088:8080`); `deploy/Caddyfile` (`X-Real-IP`). |
| **RISK-P2-03** | **SMTP App Password Leakage**: Hardcoding Gmail App Passwords in `git`, migrations, `docker-compose*.yml`, or structured logs compromises the alerting mailbox. | Medium / Critical | Zero plaintext secrets in `006_phase2_token_access_and_reports.sql` (enforced by `test_ut_075_phase2_migration_contract`). `SMTP_PASSWORD` is supplied solely via `.env.prod` (excluded by `.gitignore`) and masked as `[REDACTED]` in `Config.String()`; `logger.go` redacts `password`/`token` attributes; `sanitizeEmailHeader` strips `\r`/`\n` to prevent SMTP header injection. | `config.go` (`String()`); `.gitignore` (`.env.prod`); `phase2_governance.go` (`sanitizeEmailHeader`); `test_ut_075_phase2_migration_contract`. |
| **RISK-P2-04** | **Stored HTML / XSS Injection in Email Report Previews**: Device names, user-agent strings, or URL paths in `email_report_logs.body_html` could contain malicious markup if previewed in the browser. | Medium / High | `renderDailyReportHTML` escapes all dynamic values (`actor`, `macOrFP`, `MACSource`, `ClientIP`, `DeviceLabel`, `LastResource`, `nextRotText`) using Go `html.EscapeString(...)`. On the frontend (`AC-P2-06`), report HTML previews must use a sandboxed `<iframe sandbox>` (`srcdoc` with no `allow-scripts`/`allow-same-origin`) under strict `script-src 'self'` CSP. | `phase2_governance.go` (`renderDailyReportHTML`); `middleware.go` (CSP); `AC-P2-06` UI gate (`TestGUT073`). |
| **RISK-P2-05** | **Existing Synology Volume Skips `docker-entrypoint-initdb.d`**: PostgreSQL Docker images only auto-execute `/docker-entrypoint-initdb.d/*.sql` on an empty data directory; existing `synology_pg_data` volumes will not auto-apply `006_phase2_token_access_and_reports.sql` on restart. | High / Medium | `cmd/erp-server/main.go` degrades gracefully (logs a warning and keeps serving via in-memory + encrypted JSON store if `006` is absent), while the Synology Migration Checklist (Section 5) mandates a 1-time `psql` application command prior to or immediately after container rebuild. | `cmd/erp-server/main.go` (lines 100–118); `docker-compose.synology.yml`. |

---

## 5. Synology NAS Deployment & Migration Checklist

Target compose file: [docker-compose.synology.yml](../docker-compose.synology.yml) · Environment file: `.env.prod` (gitignored, derived from [deploy/.env.prod.example](../deploy/.env.prod.example)).

### Step 1 — Pre-Flight Backup (Existing `synology_pg_data` Volume)

SSH into the Synology NAS and navigate to the deployment directory (`/volume1/docker/axistech-erp/axisstream_erp_platform`):

```bash
cd /volume1/docker/axistech-erp/axisstream_erp_platform
docker exec axistech_postgres pg_dump -U agtech_admin -Fc TbsgAgtech_db > backup_pre_phase2_$(date +%F).dump
```

> **Database Name Note**: `deploy/.env.prod.example` and `docker-compose.synology.yml` default `POSTGRES_DB` to `TbsgAgtech_db` (case-sensitive in PostgreSQL). Verify your active `.env.prod` `POSTGRES_DB` value before running `psql`.

### Step 2 — Apply 1-Time Phase 2 Migration on Existing `synology_pg_data`

Because `axistech_postgres` mounts `synology_pg_data:/var/lib/postgresql/data`, `/docker-entrypoint-initdb.d` does not re-run on already-initialized volumes. Apply `db/migrations/006_phase2_token_access_and_reports.sql` once via `psql`:

```bash
docker exec -i axistech_postgres psql -U agtech_admin -d tbsgagtech_db < db/migrations/006_phase2_token_access_and_reports.sql
```

*(If your `.env.prod` uses the default `POSTGRES_DB=TbsgAgtech_db`, pass `-d TbsgAgtech_db` instead of `tbsgagtech_db`.)*

Verify all 5 `compliance.*` tables and initial policy row (`id = 1`, `generation = 1`, `ttl_days = 7`):

```bash
docker exec -i axistech_postgres psql -U agtech_admin -d TbsgAgtech_db -c "\dt compliance.*" -c "SELECT id, generation, ttl_days, auto_rotate_enabled, next_rotation_utc FROM compliance.token_rotation_policy;"
```

### Step 3 — Configure Optional Gmail SMTP in `.env.prod`

By default (when `SMTP_HOST` / `SMTP_USERNAME` / `SMTP_PASSWORD` are omitted), `DailyReportService` runs safely in **`DRY_RUN_PREVIEW`** mode and stores daily Vietnamese HTML previews in `compliance.email_report_logs` at `07:00 UTC+7` for `phphuc0539@gmail.com`.

To enable live email delivery (**`SMTP_ACTIVE`**), append the following to `.env.prod` (never commit `.env.prod` to Git):

```env
# Optional Phase 2 Daily Report SMTP (Gmail STARTTLS)
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=your-sender@gmail.com
SMTP_PASSWORD=<Gmail App Password>
SMTP_FROM=your-sender@gmail.com
REPORT_RECIPIENT_EMAIL=phphuc0539@gmail.com
REPORT_HOUR_VN=7
TOKEN_DEFAULT_TTL_DAYS=7
```

### Step 4 — Rebuild & Restart Containers on Synology NAS

```bash
# With Synology DDNS Reverse Proxy:
docker compose -f docker-compose.synology.yml --env-file .env.prod up -d --build

# Or with Cloudflare Tunnel profile:
docker compose -f docker-compose.synology.yml --env-file .env.prod --profile tunnel up -d --build
```

### Step 5 — Post-Deploy Smoke Verification

1. **Readiness & Health**: Verify `https://<PUBLIC_DOMAIN>/health/ready` returns `200 OK`.
2. **Token Policy Hydration**: Verify `GET /api/erp/v1/tokens/policy` returns `generation >= 1` and `ttl_days = 7` (without the `"migration 006 may not be applied yet"` startup warning in `docker logs axistech_erp`).
3. **Access Telemetry**: Open any standalone module URL (`/tbsgagtech/v1/modules/devices/<dev_token>`) from a mobile 4G/Wi-Fi client, then confirm `GET /api/erp/v1/access/summary` increments `page_hits` / `api_hits` and records `INTERNET_FINGERPRINT` (`FP-...`) or `LAN_ARP` / `HEADER_X_DEVICE_MAC`.
4. **Daily Report Preview / Dispatch**: Trigger `POST /api/erp/v1/reports/send-now` (with an authenticated session or `X-API-Key`) and confirm `GET /api/erp/v1/reports/daily` reports `schedule_vn: "07:00 UTC+7"`, `recipient_email: "phphuc0539@gmail.com"`, and `DRY_RUN_PREVIEW` (or `SMTP_SENT` if Gmail App Password is configured).
