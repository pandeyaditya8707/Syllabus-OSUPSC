#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <backup_file.db>"
  exit 1
fi

SRC="$1"
DB_PATH="${DATABASE_PATH:-./backend/data/syllabusos.db}"

if [ ! -f "${SRC}" ]; then
  echo "Backup file not found: ${SRC}"
  exit 1
fi

echo "Stop the SyllabusOS backend before restoring to prevent concurrent writes."
mkdir -p "$(dirname "${DB_PATH}")"
rm -f "${DB_PATH}-wal" "${DB_PATH}-shm"
cp "${SRC}" "${DB_PATH}"
echo "Restored ${DB_PATH} from ${SRC}"
