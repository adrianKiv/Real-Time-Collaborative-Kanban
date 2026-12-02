# Real-Time Collaborative Kanban

[![Architecture diagram of adriankiv/real-time-collaborative-kanban](https://gitdiagram.com/adriankiv/real-time-collaborative-kanban/diagram.png)](https://gitdiagram.com/adriankiv/real-time-collaborative-kanban?utm_source=readme&utm_medium=picture)

[![Architecture diagram](https://gitdiagram.com/diagram-badge.svg)](https://gitdiagram.com/adriankiv/real-time-collaborative-kanban?utm_source=readme&utm_medium=badge)

A full-stack Kanban workspace for creating boards, organizing work into columns, and collaborating with teammates. Task changes are persisted through a REST API and broadcast to connected board members over WebSockets.

## Highlights

- JWT-based registration, login, and authenticated API requests.
- Boards with admin/member roles, member invitations, and default workflow columns.
- Tasks with priority, assignee, due date, and fractional ordering.
- Drag-and-drop between and within columns with optimistic updates and rollback on failure.
- Board-scoped real-time updates for tasks, columns, and membership.
- Responsive React interface and a Docker Compose setup for the complete stack.

## Architecture

```mermaid
flowchart LR
    Browser[React + Vite client]
    API[Go REST API]
    Hub[Board WebSocket hub]
    DB[(PostgreSQL)]

    Browser -->|HTTP + JWT| API
    Browser <-->|WebSocket + JWT| Hub
    API -->|GORM| DB
    API -->|Broadcast board events| Hub
```

The Go service is organized into HTTP handlers, services, repositories, and GORM models. Services enforce membership and role checks before repository changes. The same service methods broadcast a board event after a successful mutation. PostgreSQL is migrated from the Go model definitions at startup.

### Real-time and concurrency flow

1. The browser requests `GET /ws/boards/:id?token=<JWT>`. The server validates the JWT and board membership before upgrading the connection.
2. The WebSocket handler registers the client in a room keyed by board ID. Each client has a buffered outbound queue; its read and write pumps run independently.
3. REST mutations (for example task move or column creation) persist first, then publish an event envelope: `{ "event": "TASK_MOVED", "payload": {...}, "sender_id": 12 }`.
4. The hub marshals each event once and queues it for all clients in that board room. A slow client is disconnected rather than blocking broadcasts to the rest of the room. A write pump serializes event and heartbeat writes.
5. The frontend reconnects with exponential backoff and applies events idempotently by record ID. It reconciles the sender's own events with optimistic/API updates, and refreshes board data after a reconnect to recover missed events.

Supported events: `BOARD_UPDATED`, `BOARD_DELETED`, `TASK_CREATED`, `TASK_UPDATED`, `TASK_DELETED`, `TASK_MOVED`, `COLUMN_CREATED`, `COLUMN_UPDATED`, `COLUMN_MOVED`, `COLUMN_DELETED`, and `MEMBER_ADDED`.

## Tech stack

| Layer | Technologies |
| --- | --- |
| Frontend | React, Vite, Tailwind CSS, React Router |
| Interaction | dnd-kit, Lucide icons |
| API client | Axios with JWT bearer-token interceptor |
| Backend | Go, Gin, GORM, Gorilla WebSocket |
| Authentication | JWT |
| Database | PostgreSQL |
| Containerization | Docker, Docker Compose, Nginx |

## Data model

| Entity | Important fields and relationships |
| --- | --- |
| `users` | Name, unique email, password hash (never serialized), optional avatar URL |
| `boards` | Title, description, owner; has members and ordered columns |
| `board_members` | Composite board/user membership, role (`admin` or `member`) |
| `columns` | Board, title, numeric position; deleting a column cascades to its tasks |
| `tasks` | Column, title, description, priority, numeric position, optional assignee and due date |

Every new board receives `To Do`, `In Progress`, and `Done` columns and its creator is added as an admin. Task and column positions use numeric gaps to allow insertion between neighboring items without reordering every row.

## Run the complete stack with Docker

Prerequisites: Docker Engine/Desktop with the Docker Compose plugin.

From the repository root:

```sh
docker compose up --build
```

Then open:

- Frontend: <http://localhost:5173>
- API health check: <http://localhost:8080/health>
- PostgreSQL: `localhost:5432` (development credentials default to `postgres` / `postgres`)

Register an account in the UI to create a board. The backend waits for PostgreSQL health and applies migrations on startup. Database data persists in the `postgres_data` volume.

For local development, create a root `.env` file to override Compose defaults. At minimum, set a private `JWT_SECRET` and a database password before exposing the services:

```dotenv
JWT_SECRET=replace-with-a-long-random-secret
DB_PASSWORD=replace-with-a-strong-password
```

Compose supports `FRONTEND_PORT`, `API_PORT`, and `POSTGRES_PORT` for host port changes. `VITE_API_URL` and `VITE_WS_URL` are build-time browser URLs; for a remote deployment they must point to public API/WebSocket endpoints reachable by the user's browser. Set `ALLOWED_ORIGINS` to the frontend origin. Use `wss://` behind TLS in production.

## Run services locally without containerizing the app

Prerequisites: Go 1.26+, Node.js 22+, npm, and PostgreSQL.

1. Start PostgreSQL and create a database/user for the app. The backend's local defaults expect PostgreSQL at `localhost:5431`; set `DB_PORT` in `backend/.env` if yours uses another port.
2. Copy `backend/.env.example` to `backend/.env`, set `JWT_SECRET`, and update the database values.
3. In a terminal, start the API:

   ```sh
   cd backend
   go run ./cmd/api
   ```

4. In another terminal, install frontend dependencies and start Vite:

   ```sh
   cd frontend
   npm ci
   npm run dev
   ```

5. Open <http://localhost:5173>. The default frontend API and WebSocket URLs target `localhost:8080`.

## Verification

```sh
cd backend
gofmt -l .          # must print nothing
go vet ./...
go build ./cmd/api
go test -race ./...

cd ../frontend
npm ci
npm test
npm run build
```

`.github/workflows/ci.yml` runs exactly these steps on every push to `main` and every pull request.

If `go build` fails with `error obtaining VCS status`, the repository is not a Git
checkout: build with `go build -buildvcs=false ./cmd/api`.

## Security & operations

- **Auth rate limit** — `POST /auth/login` and `POST /auth/register` accept 5 requests per minute per client IP and answer `429` with `Retry-After` afterwards. The key comes from gin's `ClientIP`, so set `TRUSTED_PROXIES` when the API runs behind a proxy; otherwise `X-Forwarded-For` is ignored on purpose.
- **Readiness probe** — `GET /health` pings the database with a 1 second timeout and returns `503 {"error":"database unavailable"}` when it is unreachable, `200 {"data":{"status":"ok"}}` otherwise.
- **Request correlation** — every response carries `X-Request-ID` (client supplied ids are reused only when they are short and alphanumeric) and the same id appears in the access log as `req=...`.
- **Graceful shutdown** — the API runs behind an `http.Server` with read/write/idle timeouts and drains in-flight requests for up to 10 seconds on `SIGTERM`/Ctrl+C before closing the database pool.
- **Secrets** — `backend/.env` is git-ignored; only `.env.example` is tracked. Rotate `JWT_SECRET` and the database password before exposing the stack.
- **Short-lived access token + rotating refresh token** — `POST /auth/login` returns a 30-minute access JWT (override with `JWT_TTL_MINUTES`) plus a 30-day refresh token (override with `REFRESH_TTL_HOURS`). Only the SHA-256 hash of the refresh token is stored in `refresh_tokens`; `POST /auth/refresh` rotates it and revokes the old row, and `POST /auth/logout` revokes it server-side, so a copied token stops working instead of lingering in localStorage forever. Replaying an already-rotated token is treated as theft: every session of that user is revoked and the request answers `401`. Every access token carries a random `jti`, so a login followed by an immediate refresh never yields byte-identical JWTs.
- **Schema migrations** — production boots through `internal/migrations` (a `schema_migrations` table records the applied version) and never runs `AutoMigrate`; that convenience only survives in `APP_ENV=development`. Any schema change is a reviewable migration file instead of an implicit diff against the models.
- **Keyset pagination** — `GET /boards?limit=50&cursor=…` walks boards ordered by `(created_at, id)` and returns `next_cursor` only when the page was full, so new boards arriving during paging cannot shift the window the way `OFFSET` does. `limit` is capped at 100 and an unparsable cursor answers `400`.

## API overview

The API is rooted at `/api`. Authentication endpoints are `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh` (rotate the refresh token), `POST /auth/logout` (revoke it) and `GET /auth/me`; register/login/refresh answer `{user, token, refresh_token, expires_in}`. Protected board endpoints cover paginated board listing (`GET /boards?limit=50&cursor=…` → `{boards, next_cursor}`), creation, detail, update and deletion, member invitations (`POST /boards/:id/members`), role changes (`PUT /boards/:id/members/:userId`), removal or leaving (`DELETE /boards/:id/members/:userId`), and the audit trail (`GET /boards/:id/activities?limit=50`). Columns support title update, deletion, creation and position changes through `PATCH /columns/:id/move` with `new_position`. Task create/update/delete and move operations are exposed under `/columns/:id/tasks` and `/tasks/:id`; moving uses `PATCH /tasks/:id/move` with `to_column_id` and `new_position`.

The full contract lives in `backend/internal/docs/openapi.yaml` and is served by the binary:

- `GET /docs` — Swagger UI (spec loaded from a CDN)
- `GET /docs/openapi.yaml` — raw OpenAPI 3.0 document

WebSocket rooms (`GET /ws/boards/:id?token=<jwt>`) push `{event, payload, sender_id}` frames: `BOARD_UPDATED`, `BOARD_DELETED`, `COLUMN_*`, `TASK_*`, `MEMBER_ADDED|UPDATED|REMOVED`, `PRESENCE` (`{board_id, user_ids, count}`) and `ACTIVITY_CREATED`.

## Demo data and load test

```sh
cd backend

# 3 users, one board, 3 columns, 12 tasks (idempotent; password: password123)
go run -buildvcs=false ./cmd/seed

# realtime fan-out measurement: 50 sockets watch one board while a single
# actor moves a task over REST
go run -buildvcs=false ./cmd/loadtest \
  -token "$TOKEN" -board 1 -task 1 -from 1 -to 2 -clients 50 -duration 15s
```

Recorded on this machine (API and Postgres on the same laptop, release mode):
50 clients, 96 moves, 4 800 `TASK_MOVED` frames (exactly 50 per move),
p50 6.7 ms, p95 13.6 ms, max 19.6 ms from request send to frame received.

## Position rebalancing

Task and column order uses fractional indexing: a drag only writes one row
(`new_position` is the midpoint of its neighbours). When a gap falls below
`1e-6`, the affected column (or the board's columns) is renumbered to
1000, 2000, 3000, … inside the same transaction — 100 consecutive midpoint
inserts therefore stay strictly ordered and unique (`internal/repository/position_test.go`).


## Repository layout

```text
backend/    Go API, WebSocket hub, database models and migrations
frontend/   React application and Nginx production image
docker-compose.yml
```
