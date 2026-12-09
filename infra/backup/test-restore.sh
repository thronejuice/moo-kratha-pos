#!/usr/bin/env bash
# Proves that a backup can be restored: on a throwaway stack it saves data, destroys it and brings it back.
#   infra/backup/test-restore.sh
set -euo pipefail

cd "$(dirname "$0")/../.."
export COMPOSE_PROJECT_NAME=mkp-restore HTTP_PORT="${RESTORE_HTTP_PORT:-8090}" POSTGRES_PORT="${RESTORE_POSTGRES_PORT:-55434}"
BACKUP_DIR="$(mktemp -d)"
export BACKUP_DIR
trap 'docker compose down -v >/dev/null 2>&1 || true; rm -rf "$BACKUP_DIR"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

docker compose down -v >/dev/null 2>&1 || true
docker compose up -d --build --wait

openssl rand -hex 16 | docker compose run --rm -T --entrypoint /usr/local/bin/seed-admin api \
  -username restoreowner -display-name "Restore Owner" >/dev/null
docker compose run --rm -T -e APP_ENV=development --entrypoint /usr/local/bin/seed-demo api >/dev/null

volume="$(docker volume ls -q --filter label=com.docker.compose.project=mkp-restore --filter label=com.docker.compose.volume=uploads)"
in_uploads() { docker run --rm -v "${volume}:/uploads" --entrypoint sh postgres:18-alpine -c "$1"; }
count() { docker compose exec -T postgres sh -c "psql -tA -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -c 'SELECT COUNT(*) FROM $1'"; }

in_uploads 'echo original >/uploads/proof.txt && chown 65532:65532 /uploads/proof.txt'
packages="$(count packages)"
users="$(count users)"
[ "$packages" -gt 0 ] && [ "$users" -gt 0 ] || fail "nothing to back up"

infra/backup/backup.sh
backup="$(find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name '????????-??????')"

docker compose exec -T postgres sh -c 'psql -q -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "DELETE FROM package_items; DELETE FROM packages"'
in_uploads 'rm /uploads/proof.txt && echo later >/uploads/after.txt'
[ "$(count packages)" = 0 ] || fail "data was not destroyed"

# A damaged dump must change nothing.
mkdir "$BACKUP_DIR/damaged"
head -c 2000 "$backup/database.dump" >"$BACKUP_DIR/damaged/database.dump"
cp "$backup/uploads.tar.gz" "$BACKUP_DIR/damaged/"
if RESTORE_YES=1 infra/backup/restore.sh "$BACKUP_DIR/damaged" >/dev/null 2>&1; then fail "a damaged dump was accepted"; fi
[ "$(count users)" = "$users" ] || fail "a damaged dump changed the database"

RESTORE_YES=1 infra/backup/restore.sh "$backup"
[ "$(count packages)" = "$packages" ] || fail "packages not restored"
[ "$(count users)" = "$users" ] || fail "users not restored"
[ "$(in_uploads 'cat /uploads/proof.txt')" = original ] || fail "upload not restored"
in_uploads 'test ! -e /uploads/after.txt' || fail "a later upload survived"
in_uploads '[ "$(stat -c %u /uploads)" = 65532 ]' || fail "the API could no longer write uploads"
curl -fsS "http://localhost:${HTTP_PORT}/api/v1/ready" >/dev/null || fail "API not ready after restore"
echo "PASS: backup and restore"
