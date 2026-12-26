#!/usr/bin/env bash
set -euo pipefail

# Consistent SQLite online backup using VACUUM INTO via the SyllabusOS server CLI
# or sqlite3 .backup command. Never copy an active WAL database file with `cp`.

DB_PATH="${DATABASE_PATH:-./backend/data/syllabusos.db}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
TIMESTAMP="$(date -u +%Y%m%d_%H%M%S)"
DEST="${BACKUP_DIR}/syllabusos_${TIMESTAMP}.db"

mkdir -p "${BACKUP_DIR}"

if command -v sqlite3 >/dev/null 2>&1; then
  sqlite3 "${DB_PATH}" ".backup '${DEST}'"
else
  (cd backend && go run ./cmd/server --backup "../${DEST}")
fi

echo "Backup written safely to ${DEST}"
