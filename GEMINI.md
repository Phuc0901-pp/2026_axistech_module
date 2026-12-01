# AxisStream ERP Platform — Engineering Guardrails

1. **Zero Plaintext Secrets**: Never commit real passwords, API keys, SMTP credentials, or tokens in code, SQL migrations, or docs. Use salted PBKDF2/SHA-256 hashes or `CHANGE_ME_*` placeholders.
2. **ISO 8601 Time Discipline**: Persist all backend & PostgreSQL timestamps in UTC (`timestamptz`), and format UI display timestamps in Vietnam time (`UTC+7`) via `window.ERPTime`.
3. **Docker Compose `.env.prod` Integrity**: Never shadow `env_file` variables (`POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `ERP_REQUIRE_API_KEY`) inside `environment:` with `${VAR:-default}` fallbacks. Keep Postgres/Bridge unexposed from host ports (`127.0.0.1` loopback proxy only for ERP).
4. **Mobile-First Layout & Cache Safety**: Apply `min-width: 0` on Grid/Flex tracks (`minmax(0, 1fr)`), `.mobile-cards` (`data-label`) on data tables at `<= 768px`, `escapeHtml()` on dynamic `.innerHTML`, strict `script-src 'self'` (zero inline `onclick=`), and rely on server `?v=<sha256>` cache busting.
5. **Bounded APIs & Verification Gate**: Enforce `page >= 1`, `1 <= page_size <= 100`, integer-overflow guards before slicing, and verify every change with `go vet ./...`, `go test -count=1 ./...`, `go build ./cmd/erp-server`, and Bridge `pytest -q`.
