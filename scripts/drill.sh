#!/bin/sh
# TASK B3 — disaster drill.  Run with:  make drill
#
# It proves that your backup works and measures your real RTO. Steps:
#  1. RPO check: find the newest backup in BACKUP_DIR; compare its age with
#     `go run ./cmd/policy rpo_hours`
#  2. take a fresh backup (sh scripts/backup.sh); count the rows of participants and users
#  3. the disaster: wipe the WHOLE database content, not just one table:
#       DROP SCHEMA public CASCADE; CREATE SCHEMA public;
#  4. note the start time, restore the newest backup (sh scripts/restore.sh <file>), note the end time
#  5. count the rows again: they must be equal to step 2
#  6. compare the elapsed seconds with `go run ./cmd/policy rto_minutes`
#  7. make a corrupted copy of the backup (for example cut it in half and copy the
#     checksum file next to it) and check that scripts/restore.sh REFUSES it; delete the copy
#  Print PASS or FAIL for each step and exit with an error if any step failed.
#  Print a short summary at the end (rows before/after, seconds vs RTO, backup age vs RPO):
#  this output goes on slide 9 and into the report appendix.
#  Helper for SQL from the shell (the same one check-backup.sh uses):
#    sql() { docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -t -A -c "$1"' sh "$1"; }
#    sql 'SELECT COUNT(*) FROM participants'
#  File age in seconds: $(date +%s) minus  stat -c %Y FILE  (Linux)  or  stat -f %m FILE  (macOS)
# Check your work with: make check-backup
set -eu
BACKUP_DIR="${BACKUP_DIR:-backups}"

sql() { docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -t -A -c "$1"' sh "$1"; }
counts() { sql "SELECT (SELECT COUNT(*) FROM participants) || '/' || (SELECT COUNT(*) FROM users)"; }
newest() { ls -1t "$BACKUP_DIR"/backup_*.sql.gz 2>/dev/null | head -n 1; }
rpo=$(go run ./cmd/policy rpo_hours); rto=$(go run ./cmd/policy rto_minutes)
fresh=$(newest); if [ -z "$fresh" ]; then echo "FAIL no backup found"; exit 1; fi
mtime=$(stat -c %Y "$fresh" 2>/dev/null || stat -f %m "$fresh"); age=$(( $(date +%s)-mtime )); [ "$age" -le $((rpo*3600)) ] || { echo "FAIL backup age ${age}s exceeds RPO"; exit 1; }
echo "PASS RPO: ${age}s <= $((rpo*3600))s"
sh scripts/backup.sh
backup=$(newest); before=$(counts); start=$(date +%s)
sql 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
sh scripts/restore.sh "$backup"
elapsed=$(( $(date +%s)-start )); after=$(counts)
[ "$before" = "$after" ] || { echo "FAIL row counts: $before -> $after"; exit 1; }; echo "PASS rows restored: $after"
[ "$elapsed" -le $((rto*60)) ] || { echo "FAIL RTO ${elapsed}s"; exit 1; }; echo "PASS RTO: ${elapsed}s <= $((rto*60))s"
bad="$BACKUP_DIR/backup_corrupt_drill.sql.gz"; head -c $(( $(wc -c < "$backup")/2 )) "$backup" > "$bad"; cp "$backup.sha256" "$bad.sha256"
if sh scripts/restore.sh "$bad" >/dev/null 2>&1; then rm -f "$bad" "$bad.sha256"; echo "FAIL corrupted backup accepted"; exit 1; fi
rm -f "$bad" "$bad.sha256"; [ "$before" = "$(counts)" ] || { echo "FAIL corrupt restore modified data"; exit 1; }; echo "PASS corrupted backup refused; data intact"
echo "Drill summary: rows=$after; restore=${elapsed}s; backup_age=${age}s"
