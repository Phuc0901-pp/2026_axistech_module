#!/usr/bin/env bash
set -euo pipefail

# Synology PostgreSQL restore script with SHA-256 verification and explicit confirmation guard.
# Usage: CONFIRM_RESTORE=YES ./nas_restore_postgres.sh /volume1/docker/axistech/backups/<file>.sql.gz

POSTGRES_USER="${POSTGRES_USER:-agtech_admin}"
POSTGRES_DB="${POSTGRES_DB:-tbsgagtech_db}"
CONTAINER="${CONTAINER:-axistech_postgres}"

if [ $# -lt 1 ] || [ -z "${1:-}" ]; then
  echo "Usage: CONFIRM_RESTORE=YES $0 <backup.sql.gz>" >&2
  exit 1
fi

BACKUP_FILE="$1"
CHECKSUM_FILE="${BACKUP_FILE}.sha256"

if [ ! -f "$BACKUP_FILE" ]; then
  echo "ERROR: Backup file not found: $BACKUP_FILE" >&2
  exit 1
fi

if [ ! -s "$BACKUP_FILE" ]; then
  echo "ERROR: Backup file is empty: $BACKUP_FILE" >&2
  exit 1
fi

if [ ! -f "$CHECKSUM_FILE" ]; then
  echo "ERROR: Checksum file not found: $CHECKSUM_FILE" >&2
  exit 1
fi

echo "[$(date -u +%FT%TZ)] Verifying SHA-256 checksum via $CHECKSUM_FILE..."
sha256sum -c "$CHECKSUM_FILE"

if [ "${CONFIRM_RESTORE:-}" != "YES" ]; then
  echo "ERROR: Refusing to restore without CONFIRM_RESTORE=YES" >&2
  exit 1
fi

echo "[$(date -u +%FT%TZ)] Restoring $BACKUP_FILE into ${POSTGRES_DB} (container ${CONTAINER})..."
gunzip -c "$BACKUP_FILE" | docker exec -i "$CONTAINER" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1
echo "[$(date -u +%FT%TZ)] Restore complete."
