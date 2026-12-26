# SyllabusOS — API Specification

Base URL: `/api/v1` (OpenAPI 3.0 JSON served live at `GET /api/v1/openapi.json`).
All JSON responses follow the envelope:
```json
{
  "success": true,
  "data": { ... },
  "error": { "code": "...", "message": "..." }
}
```

## Endpoints by Domain

### Health
- `GET /health` — Liveness probe
- `GET /ready` — Readiness probe (verifies database ping)

### Authentication
- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/refresh`
- `POST /api/v1/auth/logout`

### Users & Goals
- `GET /api/v1/users/me`, `PATCH /api/v1/users/me`
- `GET /api/v1/users/preferences`, `PATCH /api/v1/users/preferences`
- `POST /api/v1/users/onboarding`
- `POST /api/v1/goals`, `GET /api/v1/goals/current`, `PATCH /api/v1/goals/{id}`

### Syllabus & Chapters
- `GET /api/v1/syllabus` (supports `search`, `stage`, `paper_id`, `subject_id`, `status`, `difficulty`)
- `GET /api/v1/syllabus/papers`, `GET /api/v1/syllabus/subjects`
- `GET /api/v1/topics`, `GET /api/v1/topics/{id}`, `GET /api/v1/topics/{id}/resources`
- `GET /api/v1/chapters/{id}`, `POST /api/v1/chapters/{topicId}/sections`, `POST /api/v1/chapters/{topicId}/resources`

### Progress & Study Sessions
- `GET /api/v1/progress`, `GET /api/v1/progress/overview`, `GET /api/v1/progress/history`
- `POST /api/v1/progress`, `PATCH /api/v1/progress/{id}`
- `POST /api/v1/study-sessions`, `GET /api/v1/study-sessions`, `GET /api/v1/study-sessions/active`, `PATCH /api/v1/study-sessions/{id}`

### Adaptive Planner
- `POST /api/v1/plans/generate`, `GET /api/v1/plans/current`, `GET /api/v1/plans/{id}`
- `POST /api/v1/plans/replan`, `POST /api/v1/plans/{id}/approve`, `GET /api/v1/plans/history`
- `POST /api/v1/plan-tasks`, `PATCH /api/v1/plan-tasks/{id}`

### Revisions, Practice, Mocks & Mains Answers
- `GET /api/v1/revisions/center`, `GET /api/v1/revisions/due`, `GET /api/v1/revisions/upcoming`, `POST /api/v1/revisions/{id}/complete`
- `GET /api/v1/questions`, `POST /api/v1/quizzes`, `POST /api/v1/quizzes/{id}/submit`, `GET /api/v1/quizzes/{id}`, `GET /api/v1/quizzes/history`
- `GET /api/v1/mock-tests`, `POST /api/v1/mock-tests`, `POST /api/v1/mock-tests/{id}/start`, `POST /api/v1/mock-tests/{id}/submit`, `GET /api/v1/mock-tests/history`
- `GET /api/v1/answers`, `POST /api/v1/answers`

### Notes, Files, Analytics, Notifications & AI
- `GET/POST /api/v1/notes`, `PATCH/DELETE /api/v1/notes/{id}`
- `GET /api/v1/bookmarks`, `POST /api/v1/bookmarks/toggle`
- `GET/POST /api/v1/files`, `GET /api/v1/files/{id}/download`
- `GET /api/v1/analytics/overview`, `GET /api/v1/analytics/subjects`, `GET /api/v1/analytics/activity`, `GET /api/v1/analytics/performance`
- `GET /api/v1/notifications`, `PATCH /api/v1/notifications/{id}/read`, `POST /api/v1/notifications/read-all`
- `GET /api/v1/ai/status`, `POST /api/v1/ai/chat`, `POST /api/v1/ai/plan-recommendation`, `POST /api/v1/ai/generate-questions`
- `POST /api/v1/admin/chapters`, `POST /api/v1/admin/import/questions/json`, `POST /api/v1/admin/import/questions/csv`
