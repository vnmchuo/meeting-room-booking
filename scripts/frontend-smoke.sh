#!/bin/sh
# Exercise real writes only on a fresh, disposable Compose project.
set -eu
cd "$(dirname "$0")/.."
suffix=$(openssl rand -hex 8)
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
export JWT_SECRET=$(openssl rand -hex 32)
export SEED_PASSWORD=$(openssl rand -hex 16)
export SEED_ADMIN_PASSWORD=$(openssl rand -hex 16)
export SEED_DEV=true GRACE_PERIOD=5m WORKER_INTERVAL=2s
export DB_PORT=0 API_PORT=0 FRONTEND_PORT=0
compose() {
    docker compose --env-file /dev/null -p "roomline-smoke-$suffix" \
        -f compose.yaml -f compose.frontend.yaml "$@"
}
trap 'compose down -v' EXIT
compose up --build -d
origin="http://$(compose port frontend 80)"
# Compose needs both variables again when the EXIT trap loads the project.
(
    unset POSTGRES_PASSWORD JWT_SECRET
    node frontend/test/smoke.mjs "$origin"
)
