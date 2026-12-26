# SyllabusOS — Local Setup, Docker & Render Deployment

## 1. Local Development Setup

### Prerequisites
- Go 1.24+ (tested on Go 1.27)
- Node.js 22+ & npm
- Optional: Local [Ollama](https://ollama.com) (`ollama pull gemma3:4b`)

### Backend
```bash
cd backend
cp ../.env.example .env
go run ./cmd/server
```
- Runs database migrations automatically on startup (`001_init.sql`).
- Runs idempotent seeding (`SEED_ON_STARTUP=true`).
- Listens on `http://localhost:8080`.
- Demo accounts:
  - Aspirant: `aspirant@syllabusos.in` / `Aspirant@2027`
  - Admin: `admin@syllabusos.in` / `Admin@2027`

### Frontend
```bash
cd frontend
npm install
NEXT_PUBLIC_API_URL=http://localhost:8080 npm run dev
```
- Open `http://localhost:3000`.

### CLI Commands (Migrations, Seeding, Backups, Tests)
```bash
# Migrate only
cd backend && go run ./cmd/server --migrate

# Seed only (idempotent)
cd backend && go run ./cmd/server --seed

# Safe online SQLite backup (VACUUM INTO)
cd backend && go run ./cmd/server --backup ../backups/syllabusos.db
# or via script:
./infra/scripts/backup.sh

# Run automated integration & E2E tests
cd backend && go test -v ./...

# Build frontend
cd frontend && npm run build
```

## 2. Docker Compose
```bash
docker compose -f infra/docker/docker-compose.yml up --build
```

## 3. Render Deployment (`render.yaml`)

SyllabusOS deploys as two Render Web Services:
1. **`syllabusos-backend`** (Go Docker service)
2. **`syllabusos-frontend`** (Next.js Docker service)

### CRITICAL: SQLite Persistent Disk Limitations on Render
- **Render Free web services do NOT support persistent disks.** Files written on a Free service are ephemeral and will be wiped on redeploy or restart.
- **Persistent SQLite storage requires an eligible paid Render plan (e.g., `starter`) with a Persistent Disk mounted at `/var/data`.**
- **Single Instance Only:** Because SQLite is a single-writer embedded database on a local disk mount, `numInstances` for `syllabusos-backend` **must remain `1`**. Do not scale to multiple replicas sharing SQLite.

### Backend Environment Variables on Render
- `APP_ENV=production`
- `PORT=10000`
- `HOST=0.0.0.0`
- `DATABASE_DRIVER=sqlite`
- `DATABASE_PATH=/var/data/syllabusos.db`
- `UPLOAD_DIR=/var/data/uploads`
- `BACKUP_DIR=/var/data/backups`
- `JWT_SECRET=<strong-random-secret>`
- `FRONTEND_URL=https://<your-frontend-service>.onrender.com`
- `AI_ENABLED=false` (set `true` only if `OLLAMA_BASE_URL` points to an externally reachable Ollama-compatible endpoint; never use `localhost` on Render)
- `OLLAMA_BASE_URL=<optional-remote-endpoint>`
- `OLLAMA_MODEL=gemma3:4b`

### Frontend Environment Variables on Render
- `PORT=3000`
- `NEXT_PUBLIC_API_URL=https://<your-backend-service>.onrender.com`
