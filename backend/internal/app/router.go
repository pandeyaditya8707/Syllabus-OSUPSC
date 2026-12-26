package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/syllabusos/backend/internal/admin"
	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/analytics"
	"github.com/syllabusos/backend/internal/answers"
	"github.com/syllabusos/backend/internal/auth"
	"github.com/syllabusos/backend/internal/chapters"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/goals"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/notes"
	"github.com/syllabusos/backend/internal/notifications"
	"github.com/syllabusos/backend/internal/planner"
	"github.com/syllabusos/backend/internal/practice"
	"github.com/syllabusos/backend/internal/progress"
	"github.com/syllabusos/backend/internal/revision"
	"github.com/syllabusos/backend/internal/study_sessions"
	"github.com/syllabusos/backend/internal/syllabus"
	"github.com/syllabusos/backend/internal/users"
)

type Dependencies struct {
	Config *config.Config
	DB     *database.DB
	AIProv ai.Provider
	AISvc  *ai.Service
}

func NewRouter(deps Dependencies) http.Handler {
	if err := middleware.ConfigureTrustedProxies(deps.Config.TrustProxy, deps.Config.TrustedProxyCIDRS); err != nil {
		slog.Warn("failed to configure trusted proxies", "error", err)
	}

	r := chi.NewRouter()

	r.Use(middleware.RecoverMiddleware)
	r.Use(middleware.SecurityHeadersMiddleware)
	r.Use(middleware.LoggingMiddleware)
	r.Use(middleware.MaxBytesMiddleware(deps.Config.MaxUploadBytes))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   deps.Config.AllowedCORS,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Services
	authSvc := auth.NewService(deps.DB.DB, deps.Config)
	userSvc := users.NewService(deps.DB.DB)
	goalSvc := goals.NewService(deps.DB.DB)
	syllSvc := syllabus.NewService(deps.DB.DB)
	chapSvc := chapters.NewService(deps.DB.DB)
	progSvc := progress.NewService(deps.DB.DB)
	sessSvc := study_sessions.NewService(deps.DB.DB)
	aiSvc := deps.AISvc
	if aiSvc == nil {
		aiSvc = ai.NewService(deps.DB.DB, deps.AIProv)
	}
	planSvc := planner.NewService(deps.DB.DB, aiSvc)
	revSvc := revision.NewService(deps.DB.DB)
	pracSvc := practice.NewService(deps.DB.DB)
	ansSvc := answers.NewService(deps.DB.DB, deps.AIProv)

	// Wire live event-driven background AI profile evaluation
	progSvc.SetProfileEvaluator(aiSvc.EvaluateAndUpdateProfileAsync)
	sessSvc.SetProfileEvaluator(aiSvc.EvaluateAndUpdateProfileAsync)
	revSvc.SetProfileEvaluator(aiSvc.EvaluateAndUpdateProfileAsync)
	pracSvc.SetProfileEvaluator(aiSvc.EvaluateAndUpdateProfileAsync)
	ansSvc.SetProfileEvaluator(aiSvc.EvaluateAndUpdateProfileAsync)

	noteSvc := notes.NewService(deps.DB.DB, deps.Config)
	anaSvc := analytics.NewService(deps.DB.DB, progSvc)
	notifSvc := notifications.NewService(deps.DB.DB)

	// Handlers
	authH := auth.NewHandler(authSvc)
	userH := users.NewHandler(userSvc)
	goalH := goals.NewHandler(goalSvc)
	syllH := syllabus.NewHandler(syllSvc)
	chapH := chapters.NewHandler(chapSvc)
	progH := progress.NewHandler(progSvc)
	sessH := study_sessions.NewHandler(sessSvc)
	planH := planner.NewHandler(planSvc)
	revH := revision.NewHandler(revSvc)
	pracH := practice.NewHandler(pracSvc)
	ansH := answers.NewHandler(ansSvc)
	noteH := notes.NewHandler(noteSvc)
	anaH := analytics.NewHandler(anaSvc)
	aiH := ai.NewHandler(aiSvc)
	notifH := notifications.NewHandler(notifSvc)
	adminH := admin.NewHandler(deps.DB.DB)

	// Rate limiters for auth & AI endpoints
	authRL := middleware.NewRateLimiter(30, time.Minute)
	aiRL := middleware.NewRateLimiter(20, time.Minute)

	// Health & Readiness
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"env":    deps.Config.AppEnv,
			"time":   time.Now().UTC().Format(time.RFC3339),
		})
	})
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			middleware.WriteError(w, middleware.NewAppError(http.StatusServiceUnavailable, "db_unavailable", "Database not ready"))
			return
		}
		middleware.WriteJSON(w, http.StatusOK, map[string]any{
			"status":   "ready",
			"database": deps.Config.DatabaseDriver,
		})
	})

	r.Get("/api/v1/openapi.json", ServeOpenAPI)

	r.Route("/api/v1", func(api chi.Router) {
		// Auth (public with rate limiting)
		api.Route("/auth", func(ar chi.Router) {
			ar.Use(authRL.Middleware)
			ar.Post("/register", authH.Register)
			ar.Post("/login", authH.Login)
			ar.Post("/refresh", authH.Refresh)
			ar.Post("/logout", authH.Logout)
		})

		// Protected endpoints
		api.Group(func(priv chi.Router) {
			priv.Use(middleware.AuthMiddleware(authSvc))

			// Users & Onboarding
			priv.Get("/users/me", userH.GetMe)
			priv.Patch("/users/me", userH.UpdateMe)
			priv.Get("/users/preferences", userH.GetPreferences)
			priv.Patch("/users/preferences", userH.UpdatePreferences)
			priv.Post("/users/onboarding", userH.CompleteOnboarding)

			// Exam Goals
			priv.Post("/goals", goalH.Create)
			priv.Get("/goals/current", goalH.GetCurrent)
			priv.Patch("/goals/{id}", goalH.Update)

			// Syllabus & Chapters
			priv.Get("/syllabus", syllH.GetSyllabus)
			priv.Get("/syllabus/papers", syllH.ListPapers)
			priv.Get("/syllabus/subjects", syllH.ListSubjects)
			priv.Get("/topics", syllH.ListTopics)
			priv.Get("/topics/{id}", syllH.GetTopic)
			priv.Get("/topics/{id}/resources", syllH.GetTopicResources)
			priv.Get("/chapters/{id}", chapH.GetChapter)
			priv.Post("/chapters/{topicId}/sections", chapH.UpdateSectionState)
			priv.Post("/chapters/{topicId}/resources", chapH.AttachResource)

			// Progress
			priv.Get("/progress", progH.List)
			priv.Get("/progress/overview", progH.Overview)
			priv.Get("/progress/history", progH.History)
			priv.Post("/progress", progH.Upsert)
			priv.Patch("/progress/{id}", progH.Update)

			// Study Sessions
			priv.Post("/study-sessions", sessH.Start)
			priv.Get("/study-sessions", sessH.List)
			priv.Get("/study-sessions/active", sessH.Active)
			priv.Patch("/study-sessions/{id}", sessH.Update)

			// Planner
			priv.Post("/plans/generate", planH.Generate)
			priv.Get("/plans/current", planH.GetCurrent)
			priv.Get("/plans/history", planH.History)
			priv.Post("/plans/replan", planH.Replan)
			priv.Get("/plans/{id}", planH.GetByID)
			priv.Post("/plans/{id}/approve", planH.Approve)
			priv.Post("/plan-tasks", planH.CreatePersonalTask)
			priv.Patch("/plan-tasks/{id}", planH.UpdateTask)

			// Revisions
			priv.Get("/revisions/center", revH.GetCenter)
			priv.Get("/revisions/due", revH.GetDue)
			priv.Get("/revisions/upcoming", revH.GetUpcoming)
			priv.Post("/revisions/{id}/complete", revH.Complete)

			// Practice & Mock Tests
			priv.Get("/questions", pracH.ListQuestions)
			priv.Post("/quizzes", pracH.CreateQuiz)
			priv.Get("/quizzes/history", pracH.QuizHistory)
			priv.Get("/quizzes/{id}", pracH.GetQuizResult)
			priv.Post("/quizzes/{id}/submit", pracH.SubmitQuiz)
			priv.Get("/mock-tests", pracH.ListMocks)
			priv.Post("/mock-tests", pracH.CreateMock)
			priv.Get("/mock-tests/history", pracH.MockHistory)
			priv.Post("/mock-tests/{id}/start", pracH.StartMock)
			priv.Post("/mock-tests/{id}/submit", pracH.SubmitMock)

			// Mains Answer Writing
			priv.Get("/answers", ansH.List)
			priv.Post("/answers", ansH.SaveOrSubmit)

			// Notes, Bookmarks & Files
			priv.Get("/notes", noteH.List)
			priv.Post("/notes", noteH.Create)
			priv.Patch("/notes/{id}", noteH.Update)
			priv.Delete("/notes/{id}", noteH.Delete)
			priv.Get("/bookmarks", noteH.ListBookmarks)
			priv.Post("/bookmarks/toggle", noteH.ToggleBookmark)
			priv.Get("/files", noteH.ListFiles)
			priv.Post("/files", noteH.UploadFile)
			priv.Get("/files/{id}/download", noteH.DownloadFile)

			// Analytics
			priv.Get("/analytics/overview", anaH.Overview)
			priv.Get("/analytics/subjects", anaH.Subjects)
			priv.Get("/analytics/activity", anaH.Activity)
			priv.Get("/analytics/performance", anaH.Performance)

			// Notifications
			priv.Get("/notifications", notifH.List)
			priv.Post("/notifications/read-all", notifH.MarkAllRead)
			priv.Patch("/notifications/{id}/read", notifH.MarkRead)

			// AI Engine & Live Profile Evaluator (rate limited)
			priv.Route("/ai", func(air chi.Router) {
				air.Use(aiRL.Middleware)
				air.Get("/status", aiH.Status)
				air.Post("/chat", aiH.Chat)
				air.Post("/plan-recommendation", aiH.PlanRecommendation)
				air.Post("/generate-questions", aiH.GenerateQuestions)
				air.Post("/answer-prompt", aiH.GenerateAnswerPrompt)
				air.Post("/evaluate-profile", aiH.EvaluateProfile)
				air.Get("/profile-evaluation", aiH.GetProfileEvaluation)
				air.Get("/runs", aiH.ListRuns)
			})

			// Admin Content Studio & User Activity
			priv.Route("/admin", func(adm chi.Router) {
				adm.Use(middleware.RequireRole("admin"))
				adm.Get("/users", adminH.ListUsers)
				adm.Get("/activity", adminH.ListActivity)
				adm.Post("/chapters", adminH.UpsertChapter)
				adm.Post("/import/questions/json", adminH.ImportQuestionsJSON)
				adm.Post("/import/questions/csv", adminH.ImportQuestionsCSV)
			})
		})
	})

	return r
}
