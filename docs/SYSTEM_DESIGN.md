# SyllabusOS — System Design

## 1. Architecture Overview
SyllabusOS uses a **modular monolithic backend** written in Go (`net/http` + `chi`) paired with a **Next.js (TypeScript + Tailwind CSS)** frontend and **SQLite** (configured for future PostgreSQL migration).

### Layers (Backend)
1. **HTTP Handlers** (`handler.go`): Request parsing, validation, HTTP status mapping. Zero business logic.
2. **Business Services** (`service.go`): Domain rules, transactions, progress/revision coupling, deterministic scheduling.
3. **Data Layer & Models** (`internal/database`, `internal/models`): GORM models with UUID primary keys, explicit SQL migrations (`migrations/001_init.sql`), no SQLite-specific assumptions in business services.
4. **AI Orchestration** (`internal/ai`): `Provider` interface + `OllamaProvider` with configurable endpoint/model/timeout/retries and deterministic fallback.
5. **Background Scheduler** (`internal/scheduler`): In-process Go ticker running idempotent daily maintenance (overdue revisions, missed tasks, notifications).

## 2. Security & Isolation
- Passwords hashed with **Argon2id** (`m=65536, t=1, p=4`).
- Short-lived HS256 JWT access tokens + rotated, SHA-256 hashed refresh tokens with reuse-detection family revocation.
- Strict `user_id` scoping on every user-owned resource (`topic_progress`, `study_plans`, `user_notes`, `uploaded_files`, `quiz_attempts`, `answer_submissions`).
- Rate limiting on `/api/v1/auth/*` and `/api/v1/ai/*`.
- Private file uploads stored outside public static directories and streamed only to the owning user.

## 3. SQLite Configuration & PostgreSQL Portability
- `PRAGMA foreign_keys = ON`
- `PRAGMA journal_mode = WAL`
- `PRAGMA busy_timeout = 5000`
- Explicit SQL migrations in `migrations/`
- UUID string primary keys and standard relational foreign keys so swapping to PostgreSQL only requires changing the GORM dialector and migration SQL types.
