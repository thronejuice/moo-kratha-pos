#!/usr/bin/env bash
# Runs the browser e2e suite against a throwaway Docker stack (own project, own ports, own volumes).
#   ./run.sh              build + start the stack, seed it, run the suite, tear everything down
#   E2E_KEEP=1 ./run.sh   leave the stack running afterwards (http://localhost:8088)
# Needs: Docker, pnpm, Google Chrome, and the repo's .env (copy .env.example and set JWT_SECRET).
set -euo pipefail

cd "$(dirname "$0")/../.."
export COMPOSE_PROJECT_NAME=mkp-e2e HTTP_PORT="${E2E_HTTP_PORT:-8088}" POSTGRES_PORT="${E2E_POSTGRES_PORT:-55432}"
BASE_URL="http://localhost:${HTTP_PORT}"

[ -f .env ] || { echo "Missing .env (copy .env.example and set JWT_SECRET)." >&2; exit 1; }

teardown() {
  if [ "${E2E_KEEP:-0}" = "1" ]; then
    echo "Leaving the stack running at ${BASE_URL} (docker compose -p mkp-e2e down -v to remove)."
  else
    docker compose down -v >/dev/null 2>&1 || true
  fi
}
trap teardown EXIT

# Start from a clean database so the run is repeatable.
docker compose down -v >/dev/null 2>&1 || true
# Throwaway VAPID keys so the guest page offers notifications. No spec lets a warning come due for a subscribed
# browser, so nothing is sent to a real push service.
read -r VAPID_PUBLIC_KEY VAPID_PRIVATE_KEY < <(node -e '
  const k = require("crypto").createECDH("prime256v1"); k.generateKeys();
  console.log(k.getPublicKey("base64url"), k.getPrivateKey("base64url"))')
export VAPID_PUBLIC_KEY VAPID_PRIVATE_KEY VAPID_SUBJECT=mailto:e2e@example.com

# --wait blocks until every service with a healthcheck is healthy (the API only starts after migrations).
docker compose up -d --build --wait

# A random owner password, handed to the tests through the environment only (never printed or stored).
E2E_OWNER_PASSWORD="$(openssl rand -hex 16)"
export E2E_OWNER_PASSWORD E2E_OWNER_USER=e2eowner E2E_BASE_URL="${BASE_URL}"
printf '%s\n' "${E2E_OWNER_PASSWORD}" | docker compose run --rm -T --entrypoint /usr/local/bin/seed-admin api \
  -username "${E2E_OWNER_USER}" -display-name "E2E Owner" >/dev/null
docker compose run --rm -T -e APP_ENV=development --entrypoint /usr/local/bin/seed-demo api >/dev/null

cd apps/e2e
pnpm exec playwright test "$@"
