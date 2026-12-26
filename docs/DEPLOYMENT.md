# SyllabusOS — Local Setup, Neon Postgres & Render Free Deployment

SyllabusOS runs on a **$0/month free tier** using **Render Free** (Go Docker backend + Next.js standalone Docker frontend) and **Neon Free Postgres** (1 GB storage, 100 CU-hours/month, automatic scale-to-zero after 5 minutes of inactivity), while keeping **SQLite dual-driver support** for zero-setup local development and fast integration tests.

---

## 1. Local Development Setup (SQLite Default)

### Prerequisites
- Go 1.27+
- Node.js 22+ & npm
- Optional: Local [Ollama](https://ollama.com) (`ollama pull gemma3:4b`)

### Backend
```bash
cd backend
cp ../.env.example .env
go run ./cmd/server
```
- When `DATABASE_DRIVER` is unset and `DATABASE_URL` is empty, the backend defaults to SQLite (`./data/syllabusos.db`).
- Runs SQLite migrations (`migrations/sqlite/*.sql`) automatically on startup.
- Runs idempotent seeding (`SEED_ON_STARTUP=true`).
- Listens on `http://localhost:8080`.
- Seeded demo accounts:
  - Aspirant: `aspirant@syllabusos.in` / `Aspirant@2027`
  - Admin: `admin@syllabusos.in` / `Admin@2027`

### Frontend
```bash
cd frontend
npm install
NEXT_PUBLIC_API_URL=http://localhost:8080 npm run dev
```
- Open `http://localhost:3000`.

### CLI & Test Commands
```bash
# Migrate only (works for SQLite or Postgres when DATABASE_URL is set)
cd backend && go run ./cmd/server --migrate

# Seed only (idempotent)
cd backend && go run ./cmd/server --seed

# Safe online SQLite backup (VACUUM INTO; SQLite only)
cd backend && go run ./cmd/server --backup ../backups/syllabusos.db

# Run backend unit & integration tests (SQLite)
cd backend && go test -v ./...

# Run live Postgres tests (optional)
cd backend && TEST_POSTGRES_URL="postgres://..." go test -v ./tests -run TestPostgres

# Backend static check & frontend checks
cd backend && go vet ./...
cd frontend && npm run lint && npm run typecheck && npm run build
```

---

## 2. Production Setup: Render Free + Neon Free Postgres ($0/month)

### Step A — Create a Neon Free Postgres Database
1. Create a project in [Neon](https://neon.tech) on the Free plan.
2. Copy **both** connection strings from the Neon dashboard:
   - **Direct connection string** (no `-pooler` in hostname): used **only** for one-off schema migrations (`--migrate`) and initial seeding (`--seed`).
   - **Pooled connection string** (`ep-...-pooler...neon.tech` with `?sslmode=require`): used as `DATABASE_URL` in Render runtime.

### Step B — Initialize Schema & Seed Data Once
Run the migration and seed commands once from your local machine against Neon's **direct** URL before deploying (or whenever adding migrations):
```bash
cd backend
DATABASE_DRIVER=postgres \
DATABASE_URL="postgres://USER:PASSWORD@ep-xxx.REGION.aws.neon.tech/neondb?sslmode=require" \
go run ./cmd/server --migrate

DATABASE_DRIVER=postgres \
DATABASE_URL="postgres://USER:PASSWORD@ep-xxx.REGION.aws.neon.tech/neondb?sslmode=require" \
go run ./cmd/server --seed
```

### Step C — Deploy with `render.yaml`
`render.yaml` at the repository root is the single Blueprint source of truth defining two Render Free Docker web services:
1. **`syllabusos-backend`** (`backend/Dockerfile`)
2. **`syllabusos-frontend`** (`frontend/Dockerfile`)

There is intentionally **no** Render Postgres database block in `render.yaml` (to avoid Render Free Postgres's 30-day expiration).

Configure the `sync: false` environment variables in Render:
- **`syllabusos-backend`**:
  - `DATABASE_URL`: Neon **pooled** (`-pooler`) URL with `?sslmode=require`
  - `FRONTEND_URL`: `https://<your-frontend-service>.onrender.com`
  - `AI_API_KEY`: Gemini API key (or adjust `AI_PROVIDER` / `AI_BASE_URL` / `AI_MODEL` for another OpenAI-compatible provider)
- **`syllabusos-frontend`**:
  - `NEXT_PUBLIC_API_URL`: `https://<your-backend-service>.onrender.com` (passed as a Docker build arg during Next.js build)

### Neon Idle Cost-Saving & Render Free Best Practices
- **Do NOT set up 24/7 keep-alive pings** (e.g., external cron pingers hitting `/health` or `/api`). Continuous pings burn Neon's 100 CU-hours/month free quota and Render Free's 750 instance hours/month.
- **Scale-to-zero friendly defaults** in `render.yaml`:
  - `SEED_ON_STARTUP=false`: avoids unnecessary startup seed queries on every Render cold start.
  - `SCHEDULER_ENABLED=false`, `SCHEDULER_INTERVAL_MINUTES=0`, `AI_EVAL_INTERVAL_MINUTES=0`: disables background maintenance and AI evaluation tickers so no goroutine wakes Neon when no users are active.
  - `DB_CONN_MAX_IDLE_TIME_SECONDS=120`: closes idle pool connections in 2 minutes (strictly under Neon's 5-minute auto-suspend window).
- **Proxy headers & security**:
  - `TRUST_PROXY=true` trusts `X-Forwarded-For` behind Render's reverse proxy for accurate rate limiting and login/activity audit IP logging.
  - Uploaded files in `/tmp/uploads` are ephemeral on Render Free; use external object storage if durable user file uploads are needed later.

### AI Provider Configuration
`render.yaml` defaults to Gemini's OpenAI-compatible endpoint:
- `AI_PROVIDER=gemini`
- `AI_BASE_URL=https://generativelanguage.googleapis.com/v1beta/openai`
- `AI_MODEL=gemini-2.5-flash-lite`
- `AI_API_KEY=<your-key>`

Other supported `AI_PROVIDER` values: `ollama`, `openai_compat`, `openai`, `groq`, `openrouter`.

### Admin User Login & Activity Audit API
Admins (`role=admin`) can monitor user logins, last-login/logout timestamps, and audit events via:
- `GET /api/v1/admin/users?search=&limit=50&offset=0`
- `GET /api/v1/admin/activity?user_id=&action=&limit=50&offset=0`
- Or via the **User Login & Activity Audit** section on `/admin`.
