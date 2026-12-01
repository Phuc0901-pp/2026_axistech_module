# AxisTech ISO ERP Platform — Unified Engineering Brain ("Bộ não chung")

> **Single Source of Truth** cho toàn bộ hệ sinh thái **AxisTech Module (`AxisStream HQ`) + Golang ISO ERP Platform + PostgreSQL 16** (`https://github.com/Phuc0901-pp/2026_axistech_module`).  
> Thiết kế theo bộ tiêu chuẩn **ISO/IEC 42010 · ISO/IEC 27001 · ISO/IEC 25010 · ISO/IEC 25012 · ISO/IEC 29119 · OWASP ASVS · WCAG 2.2 AA · ISA-101 / ISO 9241**.

---

## 1. Kiến trúc Tổng thể (End-to-End Topology)

```mermaid
flowchart LR
    subgraph Upstream["AxisTech Cloud APIs (HTTPS Strict .axisstream.co)"]
        AXS["AxisStream HQ<br/>(v2.api · data.api · provider.api)<br/>Projects · Devices · Weather · Water · MET Norway"]
    end

    subgraph Bridge["Service 1: Python AxisTech Bridge (:8001)"]
        AUTH["Dual Auth Layer<br/>Single-Flight Cookie + Exchange X-API-Key"]
        ACL["Anti-Corruption Layer<br/>Epoch-1970 Guard · ISO 80000 Units<br/>CSQ->dBm · 30d History"]
        ENC1["FieldEncryptor<br/>HKDF-SHA256-CTR-HMAC-SHA256 (ENC:v1:)"]
        SQLITE[("SQLite WAL Store<br/>data/bridge_state.db<br/>encrypted outbox · telemetry_history")]
        API1["FastAPI REST + SSE + Security Posture<br/>/api/v1/* + /security/posture + /stream"]
    end

    subgraph PG["PostgreSQL 16 (Private Network agtech_internal)"]
        PG4["4 Schemas: core · telemetry · ops · compliance<br/>Monthly Partitions · BRIN · RLS · Immutable Audit"]
    end

    subgraph ERP["Service 2: Golang ISO ERP & Embedded UI (:8088)"]
        RL["ISO 27001 Middleware<br/>Sliding-Window Rate Limit · PBKDF2 Cookie Auth<br/>X-API-Key · Strict CSP script-src 'self' · ?v=sha256"]
        BC["BridgeClient<br/>Retry + Circuit Breaker"]
        SVC["ERPService & Phase 2 Governance<br/>Incident FSM · Token Reset/TTL · MAC/IP Tracker<br/>17-Col CSV · Gmail SMTP Reports · Hash Audit"]
        STORE[("AES-256-GCM Encrypted JSON Store<br/>data/erp_state.json + Postgres Mirror")]
        UI["Embedded UI (embed.FS) · Pure Lucide<br/>Interactive Charts (Zoom/Range/Min-Avg-Max)<br/>Lucian #062 #417 #098 #070 #008 · Satellite"]
    end

    AXS -->|HTTPS Strict| AUTH --> ACL
    ACL --> ENC1 --> SQLITE
    ACL --> API1
    Bridge <--> PG
    API1 <-->|REST + SSE /api/v1/*| BC
    RL --> SVC --> STORE
    ERP <--> PG
    SVC --> UI
```

---

## 2. Bản đồ Tri thức (Unified Brain Navigation)

| Tài liệu | Phạm vi & Mục đích sử dụng |
|---|---|
| **[01 · System Architecture](docs/brain/01_SYSTEM_ARCHITECTURE.md)** | Kiến trúc Hexagonal (ISO 42010), ranh giới 2 service, luồng đồng bộ gia tăng (incremental cursor), hydrate SQLite, SSE real-time fan-out, Circuit Breaker. |
| **[02 · AxisTech Module (`*.axisstream.co`)](docs/brain/02_MODULE_AXISSTREAM.md)** | Đặc tả tích hợp AxisStream HQ: Auth Cookie + Exchange Token, danh sách thiết bị, `batch -> per-device` fallback, Weather Exchange 17 cột (`tbncorp.weather`), MET Norway & Jane's Weather, Epoch-1970 `NO_DATA` guard, GeoJSON. |
| **[03 · Security, Crypto & ISO 27001](docs/brain/03_SECURITY_AND_ENCRYPTION.md)** | Mã hóa lưu trữ `AES-256-GCM` & `HKDF-SHA256-CTR-HMAC-SHA256`, nhật ký Audit liên kết SHA-256 chống sửa, Rate Limiter per-IP, khóa `X-API-Key`, Strict CSP & zero-secret hygiene. |
| **[04 · API & Data Contracts](docs/brain/04_API_AND_DATA_CONTRACTS.md)** | Danh mục endpoint Python Bridge (`/api/v1/*`) & Go ERP (`/api/erp/v1/*`, `/api/tbsgagtech/v1/*`, `?hours=1..720`), Phase 2 Access Monitor (`10/page`) & Token Governance, ISO 8601/80000, RFC 9457. |
| **[05 · Enterprise ERP UX & Interactive Charts](docs/brain/05_DASHBOARD_UX_AND_CHARTS.md)** | Giao diện ERP nhúng (`embed.FS`), cache busting `?v=<sha256>`, Đồ thị Tương tác (`Zoom/Pan/Time-Range/Min-Avg-Max`), 5 module Lucian (`#062`, `#417`, `#098`, `#070`, `#008`), bản đồ Google Satellite & Mobile `<= 768px`. |
| **[06 · Operations Runbook & ADRs](docs/brain/06_OPERATIONS_RUNBOOK_AND_DECISIONS.md)** | Cài đặt, `init.js` / `.env.prod` (gitignored), Gmail SMTP STARTTLS, triển khai Synology NAS, xử lý sự cố & ADRs. |
| **[Tổng hợp 164 Unit Tests Chi tiết](docs/unit_tests_detailed_summary.md)** | Danh mục đầy đủ 89 Go `Test*` (8 packages) + 75 Python `pytest` (11 files), kèm phạm vi kiểm chứng và lệnh chạy. |
| **[ISO/IEC/IEEE 29119 Traceability](docs/traceability_matrix_29119.md)** | Ma trận truy vết yêu cầu ↔ test tự động (`UT-001`..`UT-075`, `G-UT-001`..`G-UT-077`, `Phase2-*`, `DeviceModuleHours`). |
| **[Kế hoạch RACI 6 Agent (20 Tiêu chuẩn)](docs/enterprise_architecture_raci_and_work_plan.md)** | Ma trận phân công `po/pm/dba/backend/uiux/qc` phủ 20 tiêu chuẩn 3 Phase. |
| **[ISO/IEC/IEEE 42010](docs/iso_architecture_42010.md) · [ISO DB](docs/iso_database_architecture.md) · [ISO 27001](docs/iso_security_27001.md)** | Tài liệu kiến trúc hệ thống, 4-schema PostgreSQL 16 và kiểm soát an toàn thông tin. |
| **[Báo cáo An ninh ISO & Synology NAS](docs/security_assessment_iso_nas_report.md)** | Đánh giá đường truyền, NAS malware vectors và backlog hardening `APP-01..APP-10`. |

---

## 3. Bất biến Hệ thống (Core System Invariants)

1. **AxisTech Single-Module Scope**: Toàn bộ hệ thống chỉ tích hợp duy nhất module **AxisTech (AxisStream HQ)** trên chuẩn dữ liệu ISO 8601 / ISO 80000 / RFC 7946.
2. **Defense-in-Depth & At-Rest Encryption**: Outbox ở SQLite/PostgreSQL mã hóa `HKDF-SHA256-CTR-HMAC-SHA256` (`ENC:v1:`); trạng thái ERP & token governance mã hóa `AES-256-GCM`; mỗi `AuditEntry` mang chuỗi băm `prev_hash -> entry_hash` SHA-256.
3. **ISO 27001 Zero-Secret**: Tuyệt đối không lưu mật khẩu, App Password, API key, encryption key thật trong mã nguồn, test, `.env.example`, `deploy/.env.prod.example`, `init.example.js`, hay `.md`. Cấu hình thật chỉ nằm ở `.env.prod` / `init.js` (gitignored).
4. **UTC ISO 8601 Storage & `UTC+7` Display**: Backend & PostgreSQL lưu `timestamptz` UTC; UI hiển thị `UTC+7` qua `window.ERPTime`; mốc rác `1970-01-01` chuyển thành `NO_DATA`.
5. **Strict CSP (`script-src 'self'`) & Cache Busting**: `0` inline `<script>`, `0` inline `onclick=`, thoát HTML bằng `escapeHtml()`, tài sản tĩnh tự động gắn `?v=<sha256>` tại `router.go`, giữ nguyên `PAGE_SIZE = 20` và `ACCESS_PAGE_SIZE = 10`.
6. **Interactive Charts & Pure Lucide**: Mọi đồ thị chuỗi thời gian chia sẻ qua `window.ERPCharts` hỗ trợ Zoom/Pan, lọc khoảng thời gian `1H/6H/24H/7D/All` và tự tính lại `Min/Avg/Max` trên vùng zoom.
