#!/bin/sh
# TASK B1 — take a backup of the database.  Run with:  make backup
#
# Steps, in this order:
#  1. create the backup folder (BACKUP_DIR, default "backups") with permission 700
#  Tip: put `umask 077` near the top, then every file the script creates is owner-only.
#  2. dump the database:   docker compose exec -T db sh -c 'pg_dump ...' | gzip > <file>
#     file name: backup_YYYYmmdd_HHMMSS.sql.gz
#     use --clean --if-exists --no-owner --no-privileges so a restore replaces the tables
#     and also works on another machine
#  3. make sure the file is a valid, non-empty dump (gzip -t, and it contains "CREATE TABLE");
#     a failed pg_dump still leaves a tiny valid .gz, so a bare exit code is not enough
#     (tip: dump to <file>.part first and rename it only after the check passes)
#  4. write the SHA-256 checksum next to it: <file>.sha256  in the format "<hex>  <file name>"
#     (sha256sum on Linux, shasum -a 256 on macOS)
#  5. set permission 600 on the backup and on the checksum file
#  6. keep only the newest N backups, N = `go run ./cmd/policy retention_count`
# Check your work with: make check-backup
set -eu
BACKUP_DIR="${BACKUP_DIR:-backups}"
umask 077
mkdir -p "$BACKUP_DIR"; chmod 700 "$BACKUP_DIR"
stamp=$(date +%Y%m%d_%H%M%S); file="$BACKUP_DIR/backup_${stamp}.sql.gz"; part="$file.part"
trap 'rm -f "$part"' EXIT HUP INT TERM
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner --no-privileges' | gzip -c > "$part"
gzip -t "$part" || { echo "invalid gzip backup" >&2; exit 1; }
gunzip -c "$part" | grep -q 'CREATE TABLE' || { echo "empty or invalid database dump" >&2; exit 1; }
mv "$part" "$file"
if command -v sha256sum >/dev/null 2>&1; then (cd "$BACKUP_DIR" && sha256sum "${file##*/}" > "${file##*/}.sha256"); else (cd "$BACKUP_DIR" && shasum -a 256 "${file##*/}" > "${file##*/}.sha256"); fi
chmod 600 "$file" "$file.sha256"
keep=$(go run ./cmd/policy retention_count)
ls -1t "$BACKUP_DIR"/backup_*.sql.gz 2>/dev/null | awk -v n="$keep" 'NR>n {print}' | while IFS= read -r old; do rm -f "$old" "$old.sha256"; done
trap - EXIT HUP INT TERM
echo "Backup created: $file"
