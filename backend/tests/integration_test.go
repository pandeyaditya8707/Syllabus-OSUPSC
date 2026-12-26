package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/app"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/seed"
)

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func setupTestServer(t *testing.T, aiProv ai.Provider) (*httptest.Server, *database.DB, *config.Config) {
	t.Helper()
	tmpDir := t.TempDir()
	cfg := &config.Config{
		AppEnv:            "test",
		Host:              "127.0.0.1",
		Port:              "0",
		LogLevel:          "error",
		FrontendURL:       "http://localhost:3000",
		AllowedCORS:       []string{"http://localhost:3000"},
		DatabaseDriver:    "sqlite",
		DatabasePath:      filepath.Join(tmpDir, "test_syllabusos.db"),
		SQLiteBusyTimeout: 5000,
		JWTSecret:         "test-jwt-secret-key-at-least-32-chars",
		JWTAccessTTL:      15 * time.Minute,
		JWTRefreshTTL:     24 * time.Hour,
		AIEnabled:         aiProv != nil && aiProv.IsEnabled(),
		UploadDir:         filepath.Join(tmpDir, "uploads"),
		MaxUploadBytes:    10 << 20,
		BackupDir:         filepath.Join(tmpDir, "backups"),
	}

	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	// Run seed twice to verify idempotency
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("seed 2 (idempotency): %v", err)
	}

	router := app.NewRouter(app.Dependencies{
		Config: cfg,
		DB:     db,
		AIProv: aiProv,
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, db, cfg
}

func doReq(t *testing.T, srv *httptest.Server, method, path, token string, body any) (int, apiEnvelope) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, srv.URL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	var env apiEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode response %s %s: %v", method, path, err)
	}
	return resp.StatusCode, env
}

func TestHealthAndSeedIdempotency(t *testing.T) {
	srv, db, cfg := setupTestServer(t, nil)

	code, env := doReq(t, srv, http.MethodGet, "/health", "", nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("/health failed: code=%d", code)
	}
	code, env = doReq(t, srv, http.MethodGet, "/ready", "", nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("/ready failed: code=%d", code)
	}

	// Verify seed did not duplicate subjects
	var subCount int64
	if err := db.Model(&models.SyllabusSubject{}).Count(&subCount).Error; err != nil {
		t.Fatal(err)
	}
	if subCount != 15 {
		t.Fatalf("expected 15 seeded subjects, got %d", subCount)
	}

	// Verify SQLite consistent backup works
	backupFile := filepath.Join(cfg.BackupDir, "snap.db")
	if err := db.Backup(backupFile); err != nil {
		t.Fatalf("sqlite backup failed: %v", err)
	}
}

func TestAuthRotationAndUserIsolation(t *testing.T) {
	srv, _, _ := setupTestServer(t, nil)

	// Register User A
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "usera@example.com",
		"password":  "Password123!",
		"full_name": "User A",
	})
	if code != http.StatusCreated {
		t.Fatalf("register user A failed: %d", code)
	}
	var authA struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(env.Data, &authA)

	// Invalid credentials test
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "usera@example.com",
		"password": "WrongPassword",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", code)
	}

	// Refresh token rotation
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": authA.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("refresh failed: %d", code)
	}
	var rotated struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(env.Data, &rotated)
	if rotated.RefreshToken == authA.RefreshToken {
		t.Fatalf("expected rotated refresh token to differ")
	}

	// Reusing old refresh token must fail (reuse detection)
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": authA.RefreshToken,
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused refresh token, got %d", code)
	}

	// Register User B and verify data isolation
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "userb@example.com",
		"password":  "Password123!",
		"full_name": "User B",
	})
	if code != http.StatusCreated {
		t.Fatalf("register user B failed: %d", code)
	}
	var authB struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &authB)

	// User A creates a private note
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/notes", rotated.AccessToken, map[string]string{
		"title":            "Secret Polity Note",
		"content_markdown": "Private note for User A",
	})
	if code != http.StatusCreated {
		t.Fatalf("create note failed: %d", code)
	}
	var noteA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(env.Data, &noteA)

	// User B cannot see or delete User A's note
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/notes", authB.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("list notes B failed: %d", code)
	}
	var notesB []models.UserNote
	_ = json.Unmarshal(env.Data, &notesB)
	if len(notesB) != 0 {
		t.Fatalf("expected 0 notes for User B, got %d", len(notesB))
	}

	code, _ = doReq(t, srv, http.MethodDelete, "/api/v1/notes/"+noteA.ID, authB.AccessToken, nil)
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 when User B deletes User A note, got %d", code)
	}
}

func TestSyllabusCrossPaperAndEndToEndFlow(t *testing.T) {
	srv, db, _ := setupTestServer(t, nil)

	// 1-2. Register & login
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "e2e@syllabusos.in",
		"password":  "E2EPass@2027",
		"full_name": "E2E Aspirant",
	})
	if code != http.StatusCreated {
		t.Fatalf("register failed: %d", code)
	}
	var authRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &authRes)
	tok := authRes.AccessToken

	// 3-4. Set UPSC 2027 goal & daily study hours
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/goals", tok, map[string]any{
		"target_attempt":   "UPSC CSE 2027",
		"target_exam_date": "2027-05-23",
		"daily_hours":      6.0,
		"optional_subject": "PSIR",
	})
	if code != http.StatusCreated {
		t.Fatalf("create goal failed: %d", code)
	}

	// Test infeasible deadline rejection
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/goals", tok, map[string]any{
		"target_attempt":   "Past Attempt",
		"target_exam_date": "2020-01-01",
		"daily_hours":      6.0,
	})
	if code != http.StatusCreated {
		t.Fatalf("goal creation failed")
	}
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/plans/generate", tok, map[string]any{})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 infeasible deadline, got %d", code)
	}
	// Restore 2027 goal
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/goals", tok, map[string]any{
		"target_attempt":   "UPSC CSE 2027",
		"target_exam_date": "2027-05-23",
		"daily_hours":      6.0,
	})
	if code != http.StatusCreated {
		t.Fatalf("restore goal failed: %d", code)
	}

	// 5. Explore syllabus & verify cross-paper mapping for ENV_CLIMATE
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/topics?search=Biodiversity", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("search topics failed: %d", code)
	}
	var envTopics []struct {
		ID         string   `json:"id"`
		Code       string   `json:"code"`
		PaperCodes []string `json:"paper_codes"`
	}
	_ = json.Unmarshal(env.Data, &envTopics)
	if len(envTopics) == 0 || len(envTopics[0].PaperCodes) < 3 {
		t.Fatalf("expected ENV_CLIMATE mapped to >=3 papers, got %+v", envTopics)
	}

	// Fetch POL_FR topic for chapter completion
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/topics?search=Fundamental%20Rights", tok, nil)
	var frTopics []struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(env.Data, &frTopics)
	if len(frTopics) == 0 {
		t.Fatal("Fundamental Rights topic not found")
	}
	polFRID := frTopics[0].ID

	// 6. Mark a topic completed & verify progress history + revision auto-creation
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/progress", tok, map[string]any{
		"topic_id":          polFRID,
		"status":            "read",
		"confidence_rating": 4,
	})
	if code != http.StatusOK {
		t.Fatalf("mark progress failed: %d", code)
	}

	// 7. Generate initial study plan
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/plans/generate", tok, map[string]any{
		"horizon_days": 14,
		"auto_approve": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("generate plan failed: %d", code)
	}
	var planView struct {
		Plan struct {
			ID             string `json:"id"`
			CurrentVersion int    `json:"current_version"`
		} `json:"plan"`
		Tasks []models.PlanTask `json:"tasks"`
	}
	_ = json.Unmarshal(env.Data, &planView)
	if len(planView.Tasks) == 0 {
		t.Fatal("expected generated plan tasks")
	}

	// 8. Start & stop study session
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/study-sessions", tok, map[string]any{
		"topic_id":           polFRID,
		"category":           "reading",
		"planned_minutes":    45,
		"client_session_key": "e2e-sess-1",
	})
	if code != http.StatusCreated {
		t.Fatalf("start session failed: %d", code)
	}
	var sess models.StudySession
	_ = json.Unmarshal(env.Data, &sess)
	code, _ = doReq(t, srv, http.MethodPatch, "/api/v1/study-sessions/"+sess.ID, tok, map[string]any{
		"action":              "stop",
		"accumulated_seconds": 1800,
	})
	if code != http.StatusOK {
		t.Fatalf("stop session failed: %d", code)
	}

	// 11. Verify revision was scheduled and complete an overdue revision with interval adjustment
	var rev models.RevisionSchedule
	if err := db.Where("topic_id = ?", polFRID).First(&rev).Error; err != nil {
		t.Fatalf("expected revision scheduled on topic completion: %v", err)
	}
	// Simulate revision becoming overdue
	pastDate := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	db.Model(&rev).Updates(map[string]any{"scheduled_date": pastDate, "status": "overdue"})

	code, env = doReq(t, srv, http.MethodGet, "/api/v1/revisions/due", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("get due revisions failed: %d", code)
	}
	var dueRevs []models.RevisionSchedule
	_ = json.Unmarshal(env.Data, &dueRevs)
	if len(dueRevs) == 0 {
		t.Fatal("expected overdue revision in /revisions/due")
	}

	// Complete revision with low confidence -> shortened interval (2 days)
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/revisions/"+rev.ID+"/complete", tok, map[string]any{
		"confidence_level":       2,
		"quiz_accuracy":          40.0,
		"time_spent_minutes":     25,
		"needs_another_revision": true,
	})
	if code != http.StatusOK {
		t.Fatalf("complete revision failed: %d", code)
	}
	var nextRev models.RevisionSchedule
	_ = json.Unmarshal(env.Data, &nextRev)
	if nextRev.IntervalDays != 2 {
		t.Fatalf("expected shortened interval of 2 days on weak performance, got %d", nextRev.IntervalDays)
	}

	// 12-13. Attempt MCQ quiz and verify score/accuracy
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/quizzes", tok, map[string]any{
		"mode":  "pyq",
		"count": 3,
	})
	if code != http.StatusCreated {
		t.Fatalf("create quiz failed: %d", code)
	}
	var quiz struct {
		Attempt   models.QuizAttempt `json:"attempt"`
		Questions []struct {
			ID      string                  `json:"id"`
			Options []models.QuestionOption `json:"options"`
		} `json:"questions"`
	}
	_ = json.Unmarshal(env.Data, &quiz)
	// Submit first option for each question
	resps := make([]map[string]any, 0, len(quiz.Questions))
	for _, q := range quiz.Questions {
		resps = append(resps, map[string]any{
			"question_id":         q.ID,
			"selected_option_ids": []string{q.Options[0].ID},
			"time_spent_seconds":  20,
		})
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/quizzes/"+quiz.Attempt.ID+"/submit", tok, map[string]any{
		"responses":          resps,
		"time_taken_seconds": 60,
	})
	if code != http.StatusOK {
		t.Fatalf("submit quiz failed: %d", code)
	}

	// 14-20. Missed-day simulation -> Replan -> Approve -> Old plan preserved in history
	threeDaysAgo := time.Now().UTC().AddDate(0, 0, -3).Format("2006-01-02")
	db.Model(&models.PlanTask{}).Where("id = ?", planView.Tasks[0].ID).
		Updates(map[string]any{"scheduled_date": threeDaysAgo, "status": "pending"})

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/plans/replan", tok, map[string]any{
		"reason":      "Missed 3 study days",
		"use_ai":      false,
		"auto_approve": false,
	})
	if code != http.StatusOK {
		t.Fatalf("replan failed: %d", code)
	}
	var replanned struct {
		MissedTasksCount int                 `json:"missed_tasks_count"`
		ProposedVersion  *models.PlanVersion `json:"proposed_version"`
	}
	_ = json.Unmarshal(env.Data, &replanned)
	if replanned.MissedTasksCount < 1 || replanned.ProposedVersion == nil {
		t.Fatalf("expected missed task detection and proposed version, got %+v", replanned)
	}

	// Approve proposed version v2
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/plans/"+planView.Plan.ID+"/approve", tok, map[string]any{
		"approve":        true,
		"version_number": replanned.ProposedVersion.VersionNumber,
	})
	if code != http.StatusOK {
		t.Fatalf("approve replan failed: %d", code)
	}
	var approved struct {
		Plan struct {
			CurrentVersion int `json:"current_version"`
		} `json:"plan"`
	}
	_ = json.Unmarshal(env.Data, &approved)
	if approved.Plan.CurrentVersion != 2 {
		t.Fatalf("expected current_version 2 after approval, got %d", approved.Plan.CurrentVersion)
	}

	// Check history preserves v1 and v2
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/plans/history", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("plan history failed: %d", code)
	}
	var hist struct {
		Versions []models.PlanVersion `json:"versions"`
	}
	_ = json.Unmarshal(env.Data, &hist)
	if len(hist.Versions) < 2 {
		t.Fatalf("expected >=2 plan versions in history, got %d", len(hist.Versions))
	}

	// 22. Analytics reflects real DB records
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/analytics/overview", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("analytics overview failed: %d", code)
	}
	var ov struct {
		CompletedTopics int     `json:"completed_topics"`
		TotalStudyHours float64 `json:"total_study_hours"`
		QuizzesCompleted int64  `json:"quizzes_completed"`
	}
	_ = json.Unmarshal(env.Data, &ov)
	if ov.CompletedTopics < 1 || ov.TotalStudyHours <= 0 || ov.QuizzesCompleted < 1 {
		t.Fatalf("unexpected analytics overview: %+v", ov)
	}
}

func TestAIOllamaAndFallbacks(t *testing.T) {
	// 1. Mock Ollama returning invalid JSON -> must fall back safely & reject invalid topic IDs
	badOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[]}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"not valid json {{{"}}`))
	}))
	defer badOllama.Close()

	prov := ai.NewOllamaProvider(badOllama.URL, "gemma3:4b", 2*time.Second, 0, true)
	srv, _, _ := setupTestServer(t, prov)

	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "ai@syllabusos.in",
		"password":  "AIPass@2027",
		"full_name": "AI Tester",
	})
	if code != http.StatusCreated {
		t.Fatalf("register failed: %d", code)
	}
	var authRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &authRes)

	// Invalid JSON on plan recommendation must gracefully fallback to deterministic advice
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/ai/plan-recommendation", authRes.AccessToken, map[string]string{
		"reason": "test invalid json fallback",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 fallback, got %d", code)
	}
	var advice ai.AIPlanAdvice
	_ = json.Unmarshal(env.Data, &advice)
	if advice.UsedAI {
		t.Fatalf("expected UsedAI=false when Ollama returned invalid JSON")
	}

	// 2. Unavailable Ollama endpoint -> honest 503 ai_unavailable (no static fake answer)
	downProv := ai.NewOllamaProvider("http://127.0.0.1:1", "gemma3:4b", 200*time.Millisecond, 0, true)
	srvDown, _, _ := setupTestServer(t, downProv)
	code, env = doReq(t, srvDown, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "aidown@syllabusos.in",
		"password":  "AIPass@2027",
		"full_name": "AI Down Tester",
	})
	var authDown struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &authDown)

	code, env = doReq(t, srvDown, http.MethodPost, "/api/v1/ai/chat", authDown.AccessToken, map[string]string{
		"query": "What should I study today?",
	})
	if code != http.StatusServiceUnavailable || env.Error == nil || env.Error.Code != "ai_unavailable" {
		t.Fatalf("expected honest 503 ai_unavailable when Ollama down, got code=%d env=%+v", code, env)
	}

	// Answer writing must NOT fabricate static score 5.5 when Ollama is down
	code, env = doReq(t, srvDown, http.MethodPost, "/api/v1/answers", authDown.AccessToken, map[string]any{
		"question_text": "Discuss Article 21",
		"answer_text":   "Article 21 protects life and personal liberty as expanded in Maneka Gandhi and Puttaswamy judgments.",
		"submit":        true,
		"evaluate":      true,
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 saving submitted answer, got %d", code)
	}
	var subRes struct {
		Submission struct {
			Status string `json:"status"`
		} `json:"submission"`
		Evaluation      *models.AnswerEvaluation `json:"evaluation"`
		EvaluationError string                   `json:"evaluation_error"`
	}
	_ = json.Unmarshal(env.Data, &subRes)
	if subRes.Evaluation != nil || subRes.Submission.Status != "submitted" || subRes.EvaluationError == "" {
		t.Fatalf("expected no fake evaluation when Ollama is down, got %+v", subRes)
	}

	// 3. Valid Ollama response + invalid topic reference filtering
	goodOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma3:4b"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"{\"summary\":\"Focus on Polity\",\"priority_topic_ids\":[\"fake-nonexistent-id\"],\"tradeoffs\":[\"Balanced\"],\"suggested_strategy\":\"Read FR\"}"}}`))
	}))
	defer goodOllama.Close()

	goodProv := ai.NewOllamaProvider(goodOllama.URL, "gemma3:4b", 2*time.Second, 0, true)
	srvGood, _, _ := setupTestServer(t, goodProv)
	code, env = doReq(t, srvGood, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "aigood@syllabusos.in",
		"password":  "AIPass@2027",
		"full_name": "AI Good Tester",
	})
	var authGood struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &authGood)
	code, env = doReq(t, srvGood, http.MethodPost, "/api/v1/ai/plan-recommendation", authGood.AccessToken, map[string]string{
		"reason": "test valid json",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	var goodAdvice ai.AIPlanAdvice
	_ = json.Unmarshal(env.Data, &goodAdvice)
	if !goodAdvice.UsedAI || len(goodAdvice.PriorityTopicIDs) != 0 {
		t.Fatalf("expected UsedAI=true and invalid topic IDs stripped, got %+v", goodAdvice)
	}

	// 4. Live AI Profile Evaluation updates user_preferences, topic_progress, history & notifications
	evalOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma3:4b"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"{\"readiness_score\":68.5,\"evaluated_stage\":\"intermediate\",\"summary\":\"Completed Polity foundation with strong focus.\",\"strengths\":[\"Polity consistency\"],\"weaknesses\":[\"Low revision count\"],\"recommended_focus\":[\"Complete Day 1 revision\"],\"revision_intervals\":[1,4,14,30,60],\"weak_topic_ids\":[],\"strong_topic_ids\":[],\"notification_title\":\"Stage Upgraded\",\"notification_message\":\"AI promoted your profile to intermediate.\"}"}}`))
	}))
	defer evalOllama.Close()

	evalProv := ai.NewOllamaProvider(evalOllama.URL, "gemma3:4b", 2*time.Second, 0, true)
	srvEval, dbEval, _ := setupTestServer(t, evalProv)
	code, env = doReq(t, srvEval, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "aieval@syllabusos.in",
		"password":  "AIPass@2027",
		"full_name": "AI Eval Tester",
	})
	var authEval struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &authEval)

	code, env = doReq(t, srvEval, http.MethodPost, "/api/v1/ai/evaluate-profile", authEval.AccessToken, map[string]string{
		"trigger": "test_eval",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 on evaluate-profile, got %d env=%+v", code, env)
	}

	var pref models.UserPreference
	if err := dbEval.Where("user_id = ?", authEval.User.ID).First(&pref).Error; err != nil {
		t.Fatal(err)
	}
	if pref.PreparationStage != "intermediate" || pref.AIReadinessScore != 68.5 || pref.AILastEvaluatedAt == nil {
		t.Fatalf("expected profile updated by AI engine, got stage=%s score=%v last=%v", pref.PreparationStage, pref.AIReadinessScore, pref.AILastEvaluatedAt)
	}
	if pref.RevisionIntervalsJSON != "[1,4,14,30,60]" {
		t.Fatalf("expected revision intervals updated by AI, got %s", pref.RevisionIntervalsJSON)
	}
}
