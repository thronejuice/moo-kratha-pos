#!/usr/bin/env bash
# Load test against a throwaway Docker stack (own project, ports and volumes). Takes about 7 minutes.
#   infra/load/run.sh
# Needs: Docker and the repo's .env. The pass marks are in pos.js; a failed mark gives a non-zero exit.
set -euo pipefail

cd "$(dirname "$0")/../.."
export COMPOSE_PROJECT_NAME=mkp-load HTTP_PORT="${LOAD_HTTP_PORT:-8089}" POSTGRES_PORT="${LOAD_POSTGRES_PORT:-55433}"
[ -f .env ] || { echo "Missing .env (copy .env.example and set JWT_SECRET)." >&2; exit 1; }

trap 'docker compose down -v >/dev/null 2>&1 || true' EXIT
docker compose down -v >/dev/null 2>&1 || true
docker compose up -d --build --wait

# A random owner password, passed to k6 through the environment only.
OWNER_PASSWORD="$(openssl rand -hex 16)"
export OWNER_PASSWORD OWNER_USER=loadowner BASE_URL="http://localhost:${HTTP_PORT}"
printf '%s\n' "${OWNER_PASSWORD}" | docker compose run --rm -T --entrypoint /usr/local/bin/seed-admin api \
  -username "${OWNER_USER}" -display-name "Load Owner" >/dev/null
docker compose run --rm -T -e APP_ENV=development --entrypoint /usr/local/bin/seed-demo api >/dev/null

docker run --rm -i --network host -e BASE_URL -e OWNER_USER -e OWNER_PASSWORD grafana/k6:2.4.0 run - <infra/load/pos.js
