# PulseCheck - API Health Monitor

PulseCheck is a self-hosted API availability monitor built with **Go, Gin, React, and SQLite**. Each account has an isolated endpoint collection, automatic HTTP checks, historical measurements, uptime summaries, and optional transition alerts.

## Screenshots

![PulseCheck sign-in and registration](docs/screenshots/auth.png)

![PulseCheck monitoring dashboard](docs/screenshots/dashboard.png)

## Features

- Account registration and login with bcrypt password hashes and 24-hour HMAC-SHA256 JWTs.
- Protected endpoint APIs; endpoint records and check history are scoped to the authenticated user.
- Persistent SQLite storage for users, endpoint settings, and health-check history.
- Automatic checks at each endpoint's configured interval, plus manual single/all checks. A slow endpoint never delays the others.
- The dashboard refreshes itself every 10 seconds while it is visible.
- History is kept for 30 days. An account can monitor up to 100 endpoints.
- Configurable request timeout (1-60 seconds), bounded retry count (0-5), and per-check response-time measurement.
- Recent status history, response-time trend chart, and rolling 24-hour observed uptime in the dashboard.
- Optional webhook and email notifications on DOWN/recovery transitions. Webhooks use the same SSRF defenses as monitored targets; email requires an SMTP server with STARTTLS.
- SSRF controls reject non-HTTP(S), credentials in URLs, localhost, private/reserved IPs, unsafe DNS results, and redirects to unsafe targets. The dialer rechecks the resolved IP to mitigate DNS rebinding.
- Per-client fixed-window rate limits: 10 authentication requests/minute and 120 protected API requests/minute.
- Responsive React dashboard, per-endpoint configuration, clear status/error messages, and confirmation before endpoint deletion.

## Architecture

```text
React + Vite dashboard
        | JSON API + Bearer JWT
        v
Go / Gin API
  |-- authentication, authorization, rate limiting, CORS
  |-- SQLite account/endpoint/check-history store
  |-- SSRF-safe HTTP checker, bounded retries and scheduler
  `-- optional webhook / STARTTLS email alert sender
```

The backend creates the SQLite schema on startup. Endpoint URLs and alert webhook URLs are validated before use; each actual outbound dial independently rejects unsafe IPs, including after DNS resolution and redirects. Account passwords are stored as bcrypt hashes. JWT signing keys are never stored in the repository.

## Requirements

- Go 1.26 or newer
- Node.js 22 or newer and npm

## Local setup

### 1. Start the backend

PowerShell:

```powershell
Set-Location backend
$env:JWT_SECRET = (node -e "process.stdout.write(require('crypto').randomBytes(32).toString('base64url'))")
$env:DB_PATH = "pulsecheck.db"
go run .
```

macOS or Linux:

```bash
cd backend
export JWT_SECRET="$(openssl rand -base64 32)"
go run .
```

The API listens at `http://localhost:8080`. Keep the generated `JWT_SECRET` stable across restarts so active sessions remain valid. For production, provide a securely generated secret through your deployment's secret manager instead of generating it on each start.

### 2. Start the frontend

In another terminal (use `cd frontend` on macOS or Linux):

```powershell
Set-Location frontend
npm ci
npm run dev
```

Open `http://localhost:5173`, create an account, and add an endpoint. Only public HTTP/HTTPS destinations are accepted. Set `VITE_API_BASE_URL` before building if the API is hosted somewhere other than `http://localhost:8080`.

### Production notes

- Set `JWT_SECRET` to at least 32 random bytes and keep it private and stable.
- Use a persistent volume for `DB_PATH`; protect and back up the SQLite file.
- Set `FRONTEND_ORIGINS` to the exact comma-separated frontend origins. The localhost origins are development defaults.
- Terminate HTTPS at a trusted reverse proxy and restrict network access to the API/database host.
- For email alerts, configure `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, and optionally `SMTP_USERNAME`/`SMTP_PASSWORD`. PulseCheck requires STARTTLS and does not send SMTP credentials over a clear-text connection.
- Authentication tokens are held in browser `sessionStorage` and cleared on sign-out.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `JWT_SECRET` | Required | HMAC-SHA256 key; must be at least 32 bytes. |
| `PORT` | `8080` | HTTP listen port. |
| `DB_PATH` | `pulsecheck.db` | SQLite database path. |
| `FRONTEND_ORIGINS` | Localhost Vite/React origins | Comma-separated CORS allowlist, e.g. `https://monitor.example.com`. |
| `GIN_MODE` | `release` | Gin mode (`release`, `debug`, or `test`). |
| `SMTP_HOST` | Unset | SMTP server hostname; required for email delivery. |
| `SMTP_PORT` | `587` | SMTP server port. |
| `SMTP_FROM` | Unset | Sender email address; required for email delivery. |
| `SMTP_USERNAME` | Unset | Optional SMTP username. |
| `SMTP_PASSWORD` | Unset | Optional SMTP password; keep it in a secret manager. |
| `VITE_API_BASE_URL` | `http://localhost:8080` | Frontend API origin, embedded at frontend build time. |

Intervals, request timeouts, retry counts, webhook URLs, and destination email addresses are set per endpoint in the dashboard. Intervals are limited to 15 seconds through 24 hours; checks have a 1-60 second timeout and up to five retries.

## HTTP API

All routes are prefixed with `/api`. JSON errors use `{"error":"..."}`. Except for health, registration, and login, routes require `Authorization: Bearer <JWT>`.

| Method | Route | Auth | Description |
| --- | --- | --- | --- |
| `GET` | `/api/health` | No | Liveness response. |
| `POST` | `/api/auth/register` | No | Create account: `{"email":"...","password":"..."}`. Password length is 10-72 characters. |
| `POST` | `/api/auth/login` | No | Authenticate; returns `{ "token": "...", "user": {...} }`. |
| `GET` | `/api/auth/me` | Yes | Return current account. |
| `GET` | `/api/endpoints` | Yes | List only the caller's endpoints, recent history and 24-hour observed uptime. |
| `POST` | `/api/endpoints` | Yes | Register and immediately check an endpoint. |
| `PUT` | `/api/endpoints/:id` | Yes | Update name, interval, timeout, retries and alert destinations. |
| `POST` | `/api/endpoints/:id/check` | Yes | Run and persist an immediate check. |
| `POST` | `/api/endpoints/check-all` | Yes | Run concurrent checks for the caller's endpoints. |
| `GET` | `/api/endpoints/:id/history?limit=50` | Yes | Get up to 100 newest check records; ownership is enforced. |
| `DELETE` | `/api/endpoints/:id` | Yes | Delete an endpoint and its check history. |

Endpoint registration fields:

```json
{
  "name": "Public service",
  "url": "https://api.example.com/health",
  "intervalSeconds": 60,
  "timeoutSeconds": 5,
  "retries": 1,
  "alertWebhook": "",
  "alertEmail": ""
}
```

`intervalSeconds`, `timeoutSeconds`, and `retries` are optional; defaults are 60, 5, and 0. Webhook payloads contain the transition event (`DOWN` or `RECOVERED`), endpoint name, status code, response time, check timestamp, and failure reason. They intentionally omit the full URL to avoid disclosing query-string credentials.

## Tests and build

From the repository root:

```powershell
Set-Location backend
go test ./...
go build ./...

Set-Location ..\frontend
npm ci
npm run build
```

The Go suite covers JWT validation, password hashing and auth routes, owner isolation, SSRF rejection and redirect handling, retries/timeouts, persistent history, concurrent writes, history cleanup, the endpoint limit, and that slow endpoints or slow alerts block nothing. GitHub Actions runs the Go tests/build and frontend production build on pushes and pull requests.

## License

MIT. See [LICENSE](LICENSE).
