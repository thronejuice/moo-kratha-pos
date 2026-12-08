#!/usr/bin/env bash
# Backs up the database and the uploaded images of the running stack into backups/<time>/.
#   infra/backup/backup.sh
#   BACKUP_DIR=/mnt/usb KEEP_DAYS=30 infra/backup/backup.sh
# The stack keeps running. .env is not included: keep a copy of it somewhere safe, apart from these files.
set -euo pipefail

cd "$(dirname "$0")/../.."
dir="${BACKUP_DIR:-backups}"
keep="${KEEP_DAYS:-14}"
umask 077 # the files hold password hashes and customer data

project="${COMPOSE_PROJECT_NAME:-moo-kratha-pos}"
uploads="$(docker volume ls -q --filter "label=com.docker.compose.project=${project}" --filter label=com.docker.compose.volume=uploads)"
[ -n "$uploads" ] || { echo "No uploads volume for project ${project}; is the stack installed?" >&2; exit 1; }

mkdir -p "$dir"
target="${dir}/$(date +%Y%m%d-%H%M%S)"
work="$(mktemp -d "${dir}/.partial-XXXXXX")"
trap 'rm -rf "$work"' EXIT

docker compose exec -T postgres sh -c 'pg_dump -Fc -U "$POSTGRES_USER" "$POSTGRES_DB"' >"$work/database.dump"
docker run --rm -v "${uploads}:/uploads:ro" --entrypoint tar postgres:18-alpine -C /uploads -czf - . >"$work/uploads.tar.gz"

# A backup that cannot be read back is not a backup.
docker compose exec -T postgres pg_restore --list <"$work/database.dump" >/dev/null
tar -tzf "$work/uploads.tar.gz" >/dev/null

mv "$work" "$target"
echo "Backup written to ${target}"

# Only after a good backup, and only folders this script names.
find "$dir" -mindepth 1 -maxdepth 1 -type d -name '????????-??????' -mtime "+${keep}" -exec rm -rf {} +
