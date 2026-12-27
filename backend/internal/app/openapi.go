package app

import "net/http"

func ServeOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openAPISpec))
}

const openAPISpec = `{
  "openapi": "3.0.3",
  "info": {
    "title": "SyllabusOS API",
    "version": "1.0.0",
    "description": "Adaptive UPSC Civil Services Preparation and Learning Management Platform REST API."
  },
  "servers": [{ "url": "/api/v1" }],
  "paths": {
    "/auth/register": { "post": { "summary": "Register aspirant account" } },
    "/auth/login": { "post": { "summary": "Login and receive JWT access + refresh tokens" } },
    "/auth/refresh": { "post": { "summary": "Rotate refresh token and issue new access token" } },
    "/auth/logout": { "post": { "summary": "Revoke refresh token" } },
    "/users/me": { "get": { "summary": "Get profile, preferences, goal & streak" }, "patch": { "summary": "Update profile" } },
    "/users/preferences": { "get": { "summary": "Get user preferences" }, "patch": { "summary": "Update user preferences" } },
    "/users/onboarding": { "post": { "summary": "Complete guided onboarding" } },
    "/goals": { "post": { "summary": "Create exam goal" } },
    "/goals/current": { "get": { "summary": "Get current exam goal" } },
    "/goals/{id}": { "patch": { "summary": "Update exam goal" } },
    "/syllabus": { "get": { "summary": "Get full hierarchical UPSC syllabus with progress" } },
    "/syllabus/papers": { "get": { "summary": "List examination papers" } },
    "/syllabus/subjects": { "get": { "summary": "List subjects with coverage" } },
    "/topics": { "get": { "summary": "Search/filter syllabus topics" } },
    "/topics/{id}": { "get": { "summary": "Get single topic details" } },
    "/topics/{id}/resources": { "get": { "summary": "Get topic resources" } },
    "/chapters/{id}": { "get": { "summary": "Get detailed chapter learning module" } },
    "/progress": { "get": { "summary": "List progress" }, "post": { "summary": "Upsert topic progress" } },
    "/progress/overview": { "get": { "summary": "Get stage and subject coverage overview" } },
    "/study-sessions": { "post": { "summary": "Start study timer session" }, "get": { "summary": "List sessions" } },
    "/study-sessions/{id}": { "patch": { "summary": "Pause, resume, stop, or annotate session" } },
    "/plans/generate": { "post": { "summary": "Generate initial adaptive study plan" } },
    "/plans/current": { "get": { "summary": "Get current active plan and tasks" } },
    "/plans/replan": { "post": { "summary": "Detect missed days and create revised plan version" } },
    "/plans/{id}/approve": { "post": { "summary": "Approve or reject proposed plan version" } },
    "/plans/history": { "get": { "summary": "Get plan version and change history" } },
    "/revisions/due": { "get": { "summary": "Get due and overdue revisions" } },
    "/revisions/upcoming": { "get": { "summary": "Get upcoming scheduled revisions" } },
    "/revisions/{id}/complete": { "post": { "summary": "Complete revision and compute next interval" } },
    "/questions": { "get": { "summary": "List practice and PYQ questions" } },
    "/quizzes": { "post": { "summary": "Create quiz attempt" } },
    "/quizzes/{id}/submit": { "post": { "summary": "Submit quiz responses and score" } },
    "/quizzes/history": { "get": { "summary": "List quiz attempt history" } },
    "/notes": { "get": { "summary": "List personal notes" }, "post": { "summary": "Create note" } },
    "/notes/{id}": { "patch": { "summary": "Update note" }, "delete": { "summary": "Delete note" } },
    "/analytics/overview": { "get": { "summary": "Get overall analytics and preparation debt" } },
    "/analytics/subjects": { "get": { "summary": "Get subject-wise analytics" } },
    "/analytics/activity": { "get": { "summary": "Get daily heatmap activity data" } },
    "/analytics/performance": { "get": { "summary": "Get assessment accuracy trend" } },
    "/ai/chat": { "post": { "summary": "Context-aware AI study assistant" } },
    "/ai/plan-recommendation": { "post": { "summary": "AI schedule advice with deterministic fallback" } },
    "/ai/generate-questions": { "post": { "summary": "Generate practice MCQs or fallback to question bank" } },
    "/notifications": { "get": { "summary": "List notifications" } },
    "/notifications/{id}/read": { "patch": { "summary": "Mark notification read" } },
    "/admin/users": { "get": { "summary": "List users with login and logout activity summary (admin only)" } },
    "/admin/activity": { "get": { "summary": "List audit activity logs with filtering and pagination (admin only)" } }
  }
}`
