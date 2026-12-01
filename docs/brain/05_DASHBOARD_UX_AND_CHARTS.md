# 05 · Enterprise ERP UX, Interactive Charts & Strict-CSP Lucian Modules

## 1. Tài sản Giao diện Nhúng (`services/erp-platform/internal/api/static/`)

Go [router.go](../../services/erp-platform/internal/api/router.go) nhúng toàn bộ giao diện bằng `//go:embed static` vào một file thực thi duy nhất, không cần Node.js hay CDN bên ngoài, đồng thời tự động băm SHA-256 nội dung tĩnh (`computeStaticBuildVersion`) gắn `?v=<hash>` vào mọi `/css/*.css` và `/js/*.js` cùng endpoint `/api/erp/v1/version` hỗ trợ auto-reload:

- `index.html`, `login.html`, `module-view.html`, `favicon.svg`, `img/logo.png`: Bộ 3 giao diện (Dashboard ERP 9 tab, Login `#062`, và trang độc lập không-chrome `module-view.html`).
- `vendor/leaflet.min.css`, `vendor/leaflet.min.js`: Leaflet offline cho bản đồ Google Satellite (`Satellite`, `Hybrid`, `Terrain`, `Roadmap`).
- `vendor/lucide.min.js` + `js/icons.js`: **100% Pure Lucide Icons** toàn giao diện.
- `css/tokens.css`, `css/app.css`: Design tokens Dark/Light (chuẩn ISA-101 HMI & ISO 9241), grid chống tràn `min-width: 0` / `minmax(0, 1fr)`, và `.mobile-cards` (`data-label`) ở `<= 768px`.
- **Đồ thị Tương tác (`js/charts.js` + `css/charts-interactive.css`)** (`window.ERPCharts`):
  - `renderRealtimeSeries(canvas, tooltip, opts)` & `renderComponentChartsGrid(containerEl, specs)`:
    - **Zoom In / Zoom Out / Reset**: nút `+` / `−` / `100%`, cuộn chuột (`wheel`) quanh vị trí con trỏ, kéo ngang (`pointerdown`/`pointermove`/`pointerup` + `ontouchmove` cảm ứng), giữ trạng thái zoom theo `stateKey` qua các nhịp SSE.
    - **Time Range Selector**: phím nhanh `1H` · `6H` · `24H` · `7D` · `Tất cả` + thanh trượt cửa sổ thời gian (`.erp-chart-scrubber`) lọc theo mốc `ts` (phối hợp tham số `?hours=1..720` từ Go/Bridge).
    - **Dynamic `Min` · `Avg` · `Max`**: tự tính lại tức thời cho các điểm nằm trong cửa sổ đang zoom, vẽ đường nét đứt `Avg` và điểm đánh dấu `Min` / `Max` trên Canvas (có nút bật/tắt `Min/Avg/Max`), cập nhật trực tiếp lên `.component-chart-stats` và `#standaloneMetricStats` (qua `onWindowStats`).
  - Các hàm chuyên biệt vẫn được bảo toàn chữ ký: `renderForecastChart`, `renderExchangeChart`, `renderSoilDepthHtml`, `renderSoilNpkChart`.
- **5 Module Lucian UX/UI port chuẩn Strict CSP (`script-src 'self'`, giữ MIT Banner, map `--ux-*` Dark/Light, `prefers-reduced-motion`, `0` inline `onclick=`)**:
  - **Login `#062` (`.u062`)**: `css/login-u062.css`, `js/login-u062.js`
  - **Sidebar `#417` (`.u417`)**: `css/sidebar-u417.css`, `js/sidebar-u417.js`
  - **Live Rolling KPI `#098` (`.u098`)**: `css/kpi-u098.css`, `js/kpi-u098.js` (`window.ERPKpiRolling`) — cuộn từng chữ số cho KPI Overview & Phase 2 Access Monitor.
  - **Stacking Toasts `#070` (`.u070`)**: `css/toasts-u070.css`, `js/toasts-u070.js` (`window.ERPToasts`) — thông báo xếp chồng, bung khi hover, vuốt đóng, loading → success.
  - **Copy Button `#008` (`.u008`)**: `css/copy-u008.css`, `js/copy-u008.js` (`window.ERPCopyButton`) — nút sao chép 1 chạm chuyển icon dấu tích cho Token API, URL API, MAC và tóm tắt thiết bị.
- `js/ui-guard.js`, `js/inspector.js`, `js/map-engine.js`, `js/app.js`, `js/module-view.js`: Kiểm soát phiên, drawer kiểm tra nhanh, `Ctrl+K` quick search, chuẩn hóa thời gian `UTC+7` (`window.ERPTime`), chuẩn hóa nhãn tiếng Việt (`getMetricMeta`), thoát XSS `escapeHtml()`, và gắn kết sự kiện hoàn toàn bằng `addEventListener`.

---

## 2. Quy trình ERP 3 Bước trên Executive Overview (`#tab-overview`)

1. **Step 1 (`#vendorGrid`) — Organization & Workspace Selection**: Liệt kê các Workspace AxisTech (`TANBAOCORP_Demo`, `TBSG`, ...) cùng số lượng thiết bị `LIVE`, tổng bản ghi và trạng thái cảnh báo.
2. **Step 2 (`#productList`) — Device / Sensor Catalog**: Liệt kê thiết bị trong Workspace (`Weather Station`, `Soil Probe`, `Water Level`, `Water Flow`), kèm trạng thái `LIVE` / `NO_DATA`.
3. **Step 3 (`#productDetailPanel`) — Real-Time Telemetry & Split Interactive Graphs**:
   - Lọc theo nhóm (`Thermal & Delta-T`, `Moisture & Rain`, `Wind & Pressure`, `Solar & UV`, `Soil Depth Profile`, `Hydrology & Flow`, `Power & Connectivity`) hoặc từng thành phần.
   - Mỗi thẻ đồ thị trong `#componentChartsGrid` có toolbar zoom, khung thời gian, thống kê `Min/Avg/Max` động và trục Y riêng theo đơn vị.

---

## 3. Phân hệ Nghiệp vụ chính & Giám sát Phase 2

- **Telemetry Streams (`#tab-telemetry`)**: Lưới đồ thị thành phần tương tác + bảng snapshot chuẩn ISO 80000.
- **Weather Forecast (`#tab-forecast`)**: Dải biểu tượng theo giờ `#forecastSymbolStrip`, 7 đồ thị thành phần + Jane's Spray Window.
- **API Module Device (`#tab-api-module`) & Trang độc lập (`module-view.html`)**:
  - Hỗ trợ mode `Devices` và `Forecast`, bản đồ Google Satellite (`WGS84`), **1 Dữ liệu (`10 record/trang`) + 1 Đồ thị tương tác** (zoom/pan/`1H-7D`/Min-Avg-Max động trên `#standaloneMetricStats`), kèm nút sao chép `#008` cho link/token.
- **Compliance & Security (`#tab-audit`)**:
  - **Access Monitor (Phase 2)**: Bảng thiết bị & nhật ký truy cập MAC/IP phân trang **`ACCESS_PAGE_SIZE = 10` record/trang** (`#accessDevicesPagination`, `#accessLogsPagination`), nút Reset Token / TTL Auto-Rotation, cấu hình & xem trước báo cáo email `07:00 UTC+7` (`<iframe sandbox="">`).
  - **Audit Trail**: Bảng phân trang **`PAGE_SIZE = 20` dòng/trang** hiển thị `Chain Hash` (`prev_hash -> entry_hash`) và thẻ `#securityPostureGrid`.
