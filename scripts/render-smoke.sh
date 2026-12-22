#!/bin/sh
# Only the database comes from Compose. Run the actual Render image on PORT.
set -eu
cd "$(dirname "$0")/.."
project="roomline-render-$(openssl rand -hex 8)"
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
export JWT_SECRET=$(openssl rand -hex 32)
export SEED_PASSWORD=$(openssl rand -hex 16)
export SEED_ADMIN_PASSWORD=$(openssl rand -hex 16)
export DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@db:5432/meeting?sslmode=disable"
export DB_PORT=0 API_PORT=0 PORT=10000
compose() {
    docker compose --env-file /dev/null -p "$project" -f compose.yaml "$@"
}
cleanup() {
    docker stop "$project" >/dev/null 2>&1 || true
    compose down -v
    docker image rm "$project" >/dev/null
}
start() {
    docker run --rm -d --name "$project" --network "${project}_default" \
        -p "127.0.0.1::$PORT" -e PORT -e DATABASE_URL -e JWT_SECRET \
        -e WORKER_INTERVAL=1s "$@" "$project" >/dev/null
    origin="http://$(docker port "$project" "$PORT/tcp")"
    for attempt in 1 2 3 4 5 6 7 8 9 10; do
        if curl -fs --max-time 3 "$origin/healthz" | grep -q '"data":"ok"'; then return; fi
        sleep 1
    done
    echo 'Render image did not become ready' >&2
    return 1
}
sql() {
    compose exec -T db psql -X -v ON_ERROR_STOP=1 -At -U postgres -d meeting "$@"
}

docker build -f Dockerfile.render -t "$project" .
trap cleanup EXIT
compose up -d --wait db
start -e SEED_DEV=true -e SEED_PASSWORD -e SEED_ADMIN_PASSWORD
(
    unset DATABASE_URL POSTGRES_PASSWORD JWT_SECRET
    node frontend/test/smoke.mjs "$origin"
)

# Simulate missed work during sleep. Restart without seed variables.
docker stop "$project" >/dev/null
sql <<'SQL'
INSERT INTO bookings (room_id, user_id, title, starts_at, ends_at)
SELECT r.id, u.id, 'Missed', now()-interval '1 hour', now()-interval '30 minutes'
FROM rooms r, users u WHERE r.name='Atlas' AND u.email='alex@example.com';
INSERT INTO bookings (room_id, user_id, title, starts_at, ends_at)
SELECT r.id, u.id, 'Upcoming', now()+interval '5 minutes', now()+interval '10 minutes'
FROM rooms r, users u WHERE r.name='Atlas' AND u.email='alex@example.com';
SQL
start
for attempt in 1 2 3 4 5; do
    events=$(sql -c "SELECT string_agg(event, ',' ORDER BY event) FROM notifications n
        JOIN bookings b ON b.id=n.booking_id WHERE b.title IN ('Missed','Upcoming')")
    if [ "$events" = "released,reminder" ]; then break; fi
    sleep 1
done
test "$events" = "released,reminder"
test "$(sql -c "SELECT count(*) FROM users")" = 3
compose stop db
test "$(curl -sS -o /dev/null -w '%{http_code}' "$origin/healthz")" = 503
echo 'Render image, restart, worker and database health checks passed.'
