#!/usr/bin/env bash
# Replaces the database and uploaded images of the stack with those of one backup folder.
#   infra/backup/restore.sh backups/20260101-041500
# Everything entered after that backup is lost. The API is stopped while it runs.
set -euo pipefail

src="$(realpath "${1:?usage: restore.sh <backup folder>}")"
cd "$(dirname "$0")/../.."
[ -f "$src/database.dump" ] && [ -f "$src/uploads.tar.gz" ] || { echo "$src is not a backup folder." >&2; exit 1; }
tar -tzf "$src/uploads.tar.gz" >/dev/null

if [ "${RESTORE_YES:-0}" != "1" ]; then
  read -r -p "Replace ALL current data with ${src}? Type restore to continue: " answer
  [ "$answer" = "restore" ] || { echo "Nothing changed."; exit 1; }
fi

project="${COMPOSE_PROJECT_NAME:-moo-kratha-pos}"
uploads="$(docker volume ls -q --filter "label=com.docker.compose.project=${project}" --filter label=com.docker.compose.volume=uploads)"
[ -n "$uploads" ] || { echo "No uploads volume for project ${project}; start the stack once first." >&2; exit 1; }

docker compose up -d --wait postgres
pg() { docker compose exec -T postgres sh -c "$1"; }

# Load into a spare database first, so a damaged dump leaves the current data untouched.
pg 'dropdb --if-exists --force -U "$POSTGRES_USER" restore_tmp && createdb -U "$POSTGRES_USER" restore_tmp'
pg 'pg_restore --exit-on-error --single-transaction --no-owner -U "$POSTGRES_USER" -d restore_tmp' <"$src/database.dump"

docker compose stop api
pg 'dropdb --force -U "$POSTGRES_USER" "$POSTGRES_DB" &&
  psql -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres -c "ALTER DATABASE restore_tmp RENAME TO \"$POSTGRES_DB\""'
docker run --rm -i -v "${uploads}:/uploads" --entrypoint sh postgres:18-alpine \
  -c 'find /uploads -mindepth 1 -delete && tar -C /uploads -xzf -' <"$src/uploads.tar.gz"

# Starting again also applies any migrations newer than the backup.
docker compose up -d --wait
echo "Restored ${src}"
