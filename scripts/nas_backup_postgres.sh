#!/usr/bin/env bash
set -euo pipefail

# Synology Task Scheduler PostgreSQL backup script.
# Example: 0 3 * * * /volume1/docker/axistech/scripts/nas_backup_postgres.sh

POSTGRES_USER="${POSTGRES_USER:-agtech_admin}"
POSTGRES_DB="${POSTGRES_DB:-tbsgagtech_db}"
CONTAINER="${CONTAINER:-axistech_postgres}"
BACKUP_DIR="${BACKUP_DIR:-/volume1/docker/axistech/backups}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"

case "$RETENTION_DAYS" in
  ''|*[!0-9]*)
    echo "ERROR: RETENTION_DAYS must be a non-negative integer, got '$RETENTION_DAYS'" >&2
    exit 1
    ;;
esac

umask 077
mkdir -p "$BACKUP_DIR"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT="${BACKUP_DIR}/${POSTGRES_DB}_${STAMP}.sql.gz"
TMP="${OUT}.tmp"

cleanup() {
  rm -f "$TMP"
}
trap cleanup EXIT

echo "[$(date -u +%FT%TZ)] Starting backup of ${POSTGRES_DB} from container ${CONTAINER}..."
docker exec "$CONTAINER" pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --no-acl | gzip -9 > "$TMP"

if [ ! -s "$TMP" ]; then
  echo "ERROR: Backup output is empty: $TMP" >&2
  exit 1
fi

gzip -t "$TMP"
mv "$TMP" "$OUT"
sha256sum "$OUT" > "${OUT}.sha256"

if [ ! -s "${OUT}.sha256" ]; then
  echo "ERROR: Checksum file is empty: ${OUT}.sha256" >&2
  exit 1
fi

echo "[$(date -u +%FT%TZ)] Created backup: $OUT ($(wc -c < "$OUT") bytes)"

find "$BACKUP_DIR" -maxdepth 1 -type f \( -name '*.sql.gz' -o -name '*.sql.gz.sha256' \) -mtime +"$RETENTION_DAYS" -delete
echo "[$(date -u +%FT%TZ)] Backup complete (retention: ${RETENTION_DAYS} days)."
