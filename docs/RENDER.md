# Deploy Roomline on Render Free

Use one Docker Web Service and one Render Postgres database. This is a temporary demo with synthetic data. Keep the local Compose project and its credentials separate.

## Verify before publishing

From the repository root with Docker Compose v2+, Node.js 24, curl and OpenSSL, run

```sh
./scripts/render-smoke.sh
./scripts/frontend-smoke.sh
```

The first script builds [Dockerfile.render](../Dockerfile.render), runs it on container port 10000 against disposable PostgreSQL 17, and checks readiness, assets, SPA fallback, sign-in, authorization and bookings. It restarts without seed settings, verifies release and reminder events, then stops PostgreSQL to check for HTTP 503. The second checks the existing Nginx Compose stack. Each uses fresh secrets, loopback ports and a separate project, then removes its containers and volume. These are local HTTP checks. Render networking, TLS and cold starts require a live deploy.

## Configure the dashboard

1. Once publishing is authorized, make the reviewed commit available to Render in the GitHub branch `deploy/render-demo`. Confirm the branch and commit in GitHub. A local commit alone is invisible to Render.
2. In the [Render Dashboard](https://dashboard.render.com/), select **New → Postgres**. Choose a unique name, PostgreSQL **17**, **Free**, and a region that also offers the web service. Let Render generate the credentials. Wait for **Available**. Under **Info → Networking**, remove the public allow rule and save an empty IP allow list to disable external connections. Copy the **Internal Database URL** privately. [Render connection settings](https://render.com/docs/postgresql-creating-connecting)
3. Select **New → Web Service** and connect the GitHub repository. Use the same workspace and region as Postgres. Configure the following [Docker settings](https://render.com/docs/docker) and [HTTP health check](https://render.com/docs/health-checks).

| Dashboard field | Value |
|---|---|
| Name | A unique name such as `roomline-demo` |
| Branch | `deploy/render-demo` |
| Language / runtime | Docker |
| Instance type | Free |
| Root Directory | Leave blank |
| Dockerfile Path | `./Dockerfile.render` |
| Docker Build Context Directory | `.` (repository root) |
| Docker Command and pre-deploy command | Leave blank |
| Health Check Path | `/healthz` |
| Auto-Deploy | Off for manual review |

4. Add the following environment variables **before** creating the service. Generate three independent values in a password manager or run `openssl rand -hex 32` separately for each. Keep the passwords privately for sign-in. Never paste the local `.env`, put secrets in `VITE_*`, or add secret build arguments. Render passes service variables to Docker as potential build arguments. This Dockerfile declares none.

| Variable | First deployment on a new database |
|---|---|
| `DATABASE_URL` | Internal URL with `?sslmode=require` appended. If it has query parameters, use `&sslmode=require` or replace an existing SSL mode. Render internal TLS uses self-signed certificates. |
| `JWT_SECRET` | Fresh signing key, at least 32 bytes. Keep it stable across deploys. |
| `SEED_DEV` | `true` for the initial demo bootstrap only |
| `SEED_PASSWORD` | Fresh member password for both `alex@example.com` and `sam@example.com` |
| `SEED_ADMIN_PASSWORD` | Separate private password for `admin@example.com` |

Leave [Render's PORT](https://render.com/docs/web-services) automatic (normally 10000). The server binds to `0.0.0.0`. Leave `GRACE_PERIOD`, `REMINDER_LEAD` and `WORKER_INTERVAL` unset for 10m, 15m and 30s respectively. No Compose, Nginx, external worker, static site or additional build command is needed.

5. Select **Deploy Web Service**. The image runs the API with `-web`. Startup applies embedded Goose migrations, including [btree_gist](https://render.com/docs/postgresql-extensions) for the overlap constraint, then seeds accounts and rooms if enabled. Look for **API starting** in Logs. On failure check the internal URL, region, extension permissions and distinct secrets. Avoid concurrent initial deploys against one database.
6. Open the assigned HTTPS URL. After the service wakes, check `/healthz` for HTTP 200 and `{"data":"ok"}`, `/api/me` without a token for 401, and `/api/unknown` for a JSON 404. Open `/`, sign in as a member, find a room, book and cancel a test slot. Verify privately that admin sign-in opens room management.
7. Under **Environment**, set `SEED_DEV=false`, remove both seed password variables and choose [Save and deploy](https://render.com/docs/configure-environment-variables). Keep the database URL and signing key. After restart, recheck health, member login and booking history. For later releases use **Manual Deploy → Deploy latest commit** on the reviewed branch.

## Demo access and limitations

- Give trusted reviewers only the member password via a private channel. Both member identities share it. Anyone with it can read and change those accounts' data. Keep admin credentials private because admins can manage all rooms and bookings. No public registration or password reset is provided. Use fictitious meeting titles.
- Disabling seeding preserves accounts. Editing seed variables does not normally rotate stored hashes. If a password leaks, suspend access and replace the disposable database and credentials or reset the affected bcrypt hash securely. Rotate `JWT_SECRET` and redeploy to invalidate all issued tokens. Otherwise tokens can remain valid for an hour after logout or a role change.
- The demo accepts ten login requests per rolling 30 seconds across both paths and all visitors. Excess attempts get 429 with `Retry-After: 30`. This caps bcrypt work without trusting forwarding headers. A noisy client can temporarily deny others sign-in and the counter resets on restart. The limit does not protect authenticated writes or prevent account timing differences. For longer exposure, use managed edge controls and [account-aware throttling](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html#login-throttling).
- [Render Free limits](https://render.com/docs/free) include 750 running web service hours per workspace per month, bandwidth and build quotas, ephemeral disk and no service shell. After 15 idle minutes the service sleeps. Wake-up can take about a minute, longer than the browser client's 22-second timeout. Open the home page first. Check history before retrying a timed-out write.
- The in-process worker pauses during sleep. On restart it catches up overdue releases and sends reminders still in their window. Meetings that started during downtime can miss reminders. Use always-on compute for timing guarantees.
- One free database per workspace has 1 GB storage, no managed backups and expires after 30 days. Access stops at expiry. Render deletes it after a further 14 days unless upgraded. Export any needed data before expiry or upgrade in advance. Remove the demo services when the review ends.
