# Meeting room booking API

A Go REST service for finding rooms, reserving a single slot or a series, and reclaiming unattended bookings. One process serves HTTP and runs the reminder and release worker. PostgreSQL is the source of truth.

## Live demo

[Open Roomline on Railway](https://roomline-production-ffdfed81.up.railway.app/)

**Demo passwords are provided privately to reviewers.** These accounts are shared, so please use fictional meeting details.

| Role | Email | What to try |
|---|---|---|
| Member | `alex@example.com`, `sam@example.com` | Search for rooms, make a booking and check notifications |
| Admin | `admin@example.com` | Manage rooms, review all bookings and view utilization |

The demo runs on a [Railway trial](https://docs.railway.com/pricing/free-plan#trial). Services stop after 30 days or when the one-time $5 credit runs out, whichever comes first. If the demo is offline, [run the full stack locally](#optional-frontend).

## Deploy the Roomline demo

### Railway

1. Create a Railway project with a [PostgreSQL service](https://docs.railway.com/databases/postgresql) and an application service connected to this GitHub repository.
2. Use the repository root and set [`RAILWAY_DOCKERFILE_PATH`](https://docs.railway.com/builds/dockerfiles) to `Dockerfile.render` on the application service. This image serves React and the Go API on the same domain and listens on Railway's assigned `PORT`.
3. Set `DATABASE_URL` by referencing the PostgreSQL service's `DATABASE_URL`. Set `JWT_SECRET` to a fresh random key of at least 32 bytes. For the first deployment on an empty database, set `SEED_DEV=true` and supply independent random values for `SEED_PASSWORD` and `SEED_ADMIN_PASSWORD` (12–72 bytes each). Keep all secrets in Railway service variables.
4. Set the [health check path](https://docs.railway.com/deployments/healthchecks) to `/healthz` and deploy. The app runs migrations, seeds the demo accounts and rooms, and starts the reminder and release worker. Under **Settings → Networking**, choose [Generate Domain](https://docs.railway.com/networking/public-networking) for the application service.
5. Verify sign-in, then set `SEED_DEV=false`, remove both seed password variables and redeploy. The accounts remain in PostgreSQL.

### Render

Follow the [Render dashboard and verification guide](docs/RENDER.md) for one Docker Web Service and one managed PostgreSQL database. [Dockerfile.render](Dockerfile.render) bundles React with the Go API, listens on `0.0.0.0:$PORT` (default 8080), and serves the browser's same-origin `/api/` requests as well as the original REST paths. Use `/healthz` for readiness. Run `./scripts/render-smoke.sh` to test the deployment image locally against disposable PostgreSQL.

Use fresh demo credentials, keep admin access private and disable seeding after bootstrap. Free instances sleep, which pauses the worker, and the free database expires after 30 days. The local workflows below continue to use their original Dockerfiles.

## Start with Docker

From the repository root, with Docker Compose v2 or later, a POSIX shell and OpenSSL, run

```sh
./dev.sh -d
```

On first use the script creates a private, ignored `.env` from [.env.example](.env.example) with random hex secrets. It runs `docker compose up --build -d`. PostgreSQL must pass its health check before the API runs the embedded Goose migrations and development seed. Check `docker compose logs api` for "API starting". Ports bind to localhost. Change `API_PORT` or `DB_PORT` in `.env` if 8080 or 5432 is taken.

Alternatively copy `.env.example` to `.env`, set the four blank fields to independent random hex strings (use `openssl rand -hex 24` for each), then run `docker compose up --build`. Keep the database password URL-safe. Use `docker compose down` to stop. This preserves the named volume. Changing the database password variable does not rotate an initialized PostgreSQL account.

Use `admin@example.com` with `SEED_ADMIN_PASSWORD` for administration. The regular users `alex@example.com` and `sam@example.com` share `SEED_PASSWORD`. The initial rooms are Atlas (4 seats) and Orion (10). The seed inserts missing users and adds rooms only to an empty rooms table. Set `SEED_DEV=false` to disable seeding. Disabling it leaves existing users intact. Keep these accounts and the Compose database superuser confined to development.

### Upgrade an existing development environment

Keep your existing volume, database password, signing key and original `SEED_PASSWORD`. The script leaves an existing `.env` intact. If it predates the separate admin password and seeding is enabled, run this once from the repository root.

```sh
chmod 600 .env
if ! grep -q '^SEED_ADMIN_PASSWORD=' .env; then
    admin=$(openssl rand -hex 24) && printf '\nSEED_ADMIN_PASSWORD=%s\n' "$admin" >> .env
    unset admin
fi
./dev.sh -d
```

For an existing blank field, fill it with a fresh random value. On startup, the seed updates the admin password only if the existing admin still uses the original shared `SEED_PASSWORD`. A previously changed admin password stays in effect. Verify that the regular password no longer signs in as admin. Previously issued tokens remain valid until expiry. With `SEED_DEV=false` no account changes occur, including this upgrade.

## Optional frontend

Roomline is a React and TypeScript dashboard in [frontend](frontend). The original `./dev.sh -d` and `docker compose up --build` workflows still start just PostgreSQL and the API. After the first run has generated the private root `.env`, start the complete stack from the repository root with

```sh
docker compose -f compose.yaml -f compose.frontend.yaml up --build -d
```

Open [Roomline](http://127.0.0.1:3000) once the API has started. Set `FRONTEND_PORT` in the root `.env` to change port 3000. Use the development accounts described above. Keep all secrets in the backend environment. The browser keeps its bearer token in memory and asks you to sign in after a reload or expiry. Stop the stack with `docker compose -f compose.yaml -f compose.frontend.yaml down`.

- **Find a room** searches by local date, time and minimum seats. An earlier end time means the next day. Select **Book room** to name the meeting and optionally repeat it daily or weekly. The count includes the first meeting. Availability covers the first slot and the server checks every occurrence on submission.
- **My bookings** shows live and upcoming meetings first. Edit or cancel a future occurrence, check in after the start during the server's grace period, or choose **History** for past, cancelled and released bookings. **Notifications** shows your own events and reminders.
- Admins get **All bookings**, **Manage rooms** and **Utilization**. Admin bookings are made under the signed-in admin's identity. The report includes retired rooms. Room artwork is illustrative.

### Run and verify the frontend locally

With Node.js 24 and npm, start the backend as above, then run

```sh
cd frontend
npm install
npm run lint
npm test
npm run build
npm run dev
```

Open the loopback URL printed by Vite. Its development proxy uses port 8080 by default. For a custom API port, run e.g. `API_PORT=8081 npm run dev`. Both Vite and Nginx forward same-origin `/api/` calls to the existing Go routes. The root `.env` is outside the frontend build context. Never put credentials into a Vite variable.

The unit tests use the Node test runner and cover local time conversion, DST, booking states, pagination and HTTP failures. For an isolated integration check, run `./scripts/frontend-smoke.sh` from the repository root with Node.js 24, Docker Compose and OpenSSL. It builds the UI, runs lint and unit tests in the build stage, and exercises the frontend HTTP client through Nginx against a fresh API and PostgreSQL instance. It uses random development secrets and ephemeral ports, then removes only its disposable project and volume. This checks the HTTP flows. To check rendering, sign in at desktop and mobile widths, create a short series, edit one occurrence, cancel another and inspect the inbox. Sign in as admin to verify the additional navigation and report.

## Run Go locally

Use Go 1.27.4 and PostgreSQL 17 with permission to install `btree_gist`. The following uses the database container after the first Docker start and runs the API directly on port 8080.

```sh
docker compose stop api
docker compose up -d --wait db
set -a
. ./.env
set +a
export DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$DB_PORT/meeting?sslmode=disable"
go run ./cmd/api
```

For an existing database set `DATABASE_URL` to its connection string and export the other settings directly. The binary reads the environment. It needs a signing key of at least 32 bytes in `JWT_SECRET`. With development seeding enabled, `SEED_PASSWORD` and `SEED_ADMIN_PASSWORD` must be distinct and each 12–72 bytes. Worker settings take Go durations between 1s and 24h. The default check-in grace period is 10m, reminder lead is 15m, and poll interval is 30s. Choose an interval shorter than both windows. For a quick demo set `GRACE_PERIOD=30s`, `WORKER_INTERVAL=2s` and restart with `docker compose up -d`.

## Try a booking

Run in a second shell with curl and Python 3. This example uses the generated environment, chooses the first seeded room and starts two minutes from now. For repeat runs choose another time or cancel the earlier booking.

```sh
. ./.env
base="http://127.0.0.1:$API_PORT"
token=$(curl -fsS "$base/login" -H 'Content-Type: application/json' \
  -d "{\"email\":\"alex@example.com\",\"password\":\"$SEED_PASSWORD\"}" |
  python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["token"])')
auth="Authorization: Bearer $token"
curl -fsS -H "$auth" "$base/rooms"
body=$(python3 - <<'PY'
import datetime as dt, json
start = dt.datetime.now(dt.timezone.utc).replace(microsecond=0) + dt.timedelta(minutes=2)
print(json.dumps(dict(room_id=1, title="Project review", starts_at=start.isoformat(),
                      ends_at=(start + dt.timedelta(hours=1)).isoformat())))
PY
)
curl -fsS -H "$auth" -H 'Content-Type: application/json' -d "$body" "$base/bookings"
curl -fsS -H "$auth" "$base/bookings"
curl -fsS -H "$auth" "$base/notifications"
```

Use the returned booking ID for `POST /bookings/{id}/check-in` once the meeting starts. Add `"recurrence":{"frequency":"weekly","count":4}` to a new request for four weekly occurrences including the first one.

## API reference

See the [OpenAPI 3 contract](docs/openapi.yaml) for request and response schemas. Send JSON bodies with `Content-Type: application/json`. Login and health are public. Send the one-hour JWT as `Authorization: Bearer <token>` for other endpoints. Successful responses use `{"data":...}`, errors use `{"error":"..."}`. Expect 400 for bad input, 401 for authentication failures, 403 for insufficient permission, 404 for missing resources, 409 for overlap, duplicate name or lifecycle conflict, 429 for throttled demo logins, 500 for internal failures and 504 for request or database timeouts. After a timeout or disconnect, check booking history before retrying. A commit may have succeeded even if the response was lost.

| Method and path | Purpose |
|---|---|
| GET /healthz | Check database connectivity (200 ready, 503 unavailable) |
| POST /login | Exchange email and password for a token |
| GET /me | Inspect the authenticated identity |
| GET /rooms | List active rooms, optionally by minimum capacity |
| GET /rooms/available | Search with required starts_at and ends_at and optional capacity |
| POST /rooms | Create a room as admin |
| PUT /rooms/{id} | Replace a room's name and capacity as admin |
| DELETE /rooms/{id} | Retire an unoccupied room without future bookings as admin |
| GET /bookings | Own history and upcoming bookings, all users for admins |
| POST /bookings | Reserve for the caller, returning an array of occurrences |
| PUT /bookings/{id} | Replace one future reservation as owner or admin |
| DELETE /bookings/{id} | Cancel one future reservation as owner or admin |
| POST /bookings/{id}/check-in | Confirm attendance as owner or admin |
| GET /notifications | List the caller's in-app events and reminders |
| GET /admin/reports/rooms | Review 30-day utilization and no-shows as admin |

List endpoints support `limit` (default 50, max 100) and `offset` (default 0, max 1000000). Use RFC 3339 with up to six fractional digits and an explicit offset, for example `2030-04-02T09:00:00Z`. URL-encode plus signs in query strings. See [design notes](docs/DESIGN.md) for time, recurrence and lifecycle rules.

## Verify

Run from the repository root with the development database running. The race detector needs a supported platform and C compiler. Without `TEST_DATABASE_URL`, the PostgreSQL suite skips explicitly. Point the URL at a maintenance database on a disposable PostgreSQL server. The role needs CREATEDB and permission to install btree_gist. Each fixture creates its own randomly named database from template0 and drops only that database after closing its pool. This isolates the extension and its dependent constraints across simultaneous runs.

```sh
. ./.env
export TEST_DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$DB_PORT/postgres?sslmode=disable"
gofmt -l cmd internal
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
```

The HTTP tests use the real Chi router, bcrypt login, transactions and PostgreSQL constraints. They race competing reservations, edits and workers, hold database locks across booking deadlines, and check ownership, reminder deduplication, timeout rollback and test database isolation. Use `go test -v -count=1 ./...` to see each test and any skips.

The [GitHub Actions workflow](.github/workflows/ci.yml) checks formatting, vet and race-enabled tests on pushes and pull requests using a local PostgreSQL container.

## Product and reliability ideas

### Identify underused rooms

Admins can compare estimated room use and missed reservations with `GET /admin/reports/rooms`. A room that is frequently reserved but rarely checked into may need better reminders or a shorter grace period. The report shows all rooms, including retired ones, over the last 30 days. It divides checked-in reservation time inside the window by 720 hours. It counts released bookings that started during the window. A check-in is evidence of attendance, but early departures and exact arrival times are unknown.

### Keep the inbox reliable

A reminder can be delivered twice if a process restarts after writing it. Each notification has a unique booking, revision and event combination. This makes worker retries safe and allows a rescheduled booking to receive a fresh reminder. The booking mutation and its event commit together so a failed series never produces misleading confirmations.

## Libraries and tools

| Direct Go dependency | Use |
|---|---|
| github.com/go-chi/chi/v5 | HTTP routing |
| github.com/jackc/pgx/v5 | PostgreSQL pool, transactions and database/sql adapter |
| github.com/pressly/goose/v3 | Embedded versioned SQL migrations |
| github.com/golang-jwt/jwt/v5 | HS256 JWT signing and validation |
| golang.org/x/crypto/bcrypt | Password hashing and comparison |

[go.mod](go.mod) pins versions and lists indirect runtime dependencies. These include pgpassfile and pgservicefile for PostgreSQL configuration, puddle for pooling, interpolate and multierr for migration support, and Go x/sync and x/text for concurrency and text handling. [go.sum](go.sum) records checksums. Tests use the Go standard library. Infrastructure uses Docker Compose and PostgreSQL with the bundled btree_gist extension.

The frontend uses React and React DOM for rendering, TypeScript and the React type declarations for static checking, Vite for local serving and bundling, and ESLint with typescript-eslint for linting. It uses browser fetch, Intl, native dialogs, CSS and inline SVG. [package.json](frontend/package.json) lists the dependencies. Nginx serves the built assets and proxies API requests.

## AI assistance

OpenAI Codex was used throughout to interpret the requirements, design the service, write Go and SQL, create Docker configuration and tests, run local checks, and draft the documentation and API specification. Codex also reviewed the implementation, reproduced concurrency and validation defects on disposable PostgreSQL instances, and implemented fixes and regression tests. The concurrency, lifecycle and permission rules are explained in the design notes so they can be reviewed and changed independently.

Codex also read the assessment and API contract, implemented the optional dashboard, wrote its tests, reverse proxy and Compose configuration, and drafted the frontend documentation. The implementation uses the existing Go endpoints and leaves the server responsible for authorization, conflict detection and booking transitions.

For the Render demo, Codex prepared the combined Docker image, same-origin routing, health check, login throttling, deployment guide and tests. Verification used local Docker and disposable PostgreSQL databases.
