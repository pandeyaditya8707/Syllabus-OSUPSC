package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/answers"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/notes"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type stubTokenVerifier struct {
	userID string
	role   string
}

func (s stubTokenVerifier) VerifyAccessToken(tokenString string) (*middleware.AuthClaims, error) {
	if tokenString != "valid-token" {
		return nil, errors.New("invalid token")
	}
	return &middleware.AuthClaims{UserID: s.userID, Role: s.role, Email: "test@example.com"}, nil
}

func openM3TestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	err = db.AutoMigrate(
		&models.User{},
		&models.UserPreference{},
		&models.ExamGoal{},
		&models.SyllabusPaper{},
		&models.SyllabusTopic{},
		&models.TopicProgress{},
		&models.PlanTask{},
		&models.RevisionSchedule{},
		&models.UserNote{},
		&models.Bookmark{},
		&models.UploadedFile{},
		&models.Notification{},
		&models.UserStreak{},
		&models.AnswerSubmission{},
		&models.AnswerEvaluation{},
		&models.AIRun{},
		&models.AIProfileEvaluation{},
		&models.AuditLog{},
	)
	if err != nil {
		t.Fatalf("automigrate test db: %v", err)
	}
	return db
}

func TestSecurityHardening_MiddlewareSecurityHeaders(t *testing.T) {
	h := middleware.SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("expected Referrer-Policy=strict-origin-when-cross-origin, got %q", got)
	}
}

func TestSecurityHardening_MiddlewareTrailingJSON(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "single_object", body: `{"name":"upsc"}`, wantErr: false},
		{name: "single_object_with_whitespace", body: "  {\"name\":\"upsc\"} \n\t ", wantErr: false},
		{name: "trailing_object", body: `{"name":"upsc"}{"extra":1}`, wantErr: true},
		{name: "trailing_number", body: `{"name":"upsc"} 123`, wantErr: true},
		{name: "trailing_garbage", body: `{"name":"upsc"} bad`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var dst1 payload
			req1 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			err1 := middleware.DecodeJSON(req1, &dst1)
			if (err1 != nil) != tc.wantErr {
				t.Fatalf("DecodeJSON(%q) err=%v, wantErr=%v", tc.body, err1, tc.wantErr)
			}

			var dst2 payload
			req2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			err2 := middleware.DecodeJSONFlexible(req2, &dst2)
			if (err2 != nil) != tc.wantErr {
				t.Fatalf("DecodeJSONFlexible(%q) err=%v, wantErr=%v", tc.body, err2, tc.wantErr)
			}
		})
	}
}

func TestSecurityHardening_MiddlewareRateLimiterEviction(t *testing.T) {
	t.Cleanup(func() { _ = middleware.ConfigureTrustedProxies(false, "") })
	_ = middleware.ConfigureTrustedProxies(false, "")

	rl := middleware.NewRateLimiter(2, 20*time.Millisecond)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Enforce limit within window
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		req.RemoteAddr = "198.51.100.1:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("request %d expected 429, got %d", i, rec.Code)
		}
	}

	// 2. Populate >1000 distinct entries across expiring windows to exercise bounded eviction
	for i := 0; i < 1100; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		req.RemoteAddr = "192.0.2." + string(rune('1'+(i%9))) + ":1234"
		// Use distinct paths so each creates a unique rate key
		req.URL.Path = "/api/test/" + strings.Repeat("x", 1) + string(rune('a'+(i%26))) + "/" + time.Duration(i).String()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}

	time.Sleep(35 * time.Millisecond)

	// Trigger sweep after expiry; previously rate-limited IP should be allowed again
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req.RemoteAddr = "198.51.100.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after window reset and eviction, got %d", rec.Code)
	}
}

func TestSecurityHardening_MiddlewareTrustedProxiesAndClientIP(t *testing.T) {
	t.Cleanup(func() { _ = middleware.ConfigureTrustedProxies(false, "") })

	// Invalid CIDR must fail
	if err := middleware.ConfigureTrustedProxies(false, "not-a-cidr"); err == nil {
		t.Fatalf("expected error on invalid CIDR")
	}

	// Default / trustProxy=false, empty CIDRs -> ignore X-Forwarded-For
	if err := middleware.ConfigureTrustedProxies(false, ""); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.10:4321"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	if got := middleware.ClientIP(req); got != "198.51.100.10" {
		t.Fatalf("expected 198.51.100.10 when untrusted, got %q", got)
	}

	// Trusted CIDR match -> honor right-to-left X-Forwarded-For (skip trusted hops, prevent spoofing)
	if err := middleware.ConfigureTrustedProxies(false, "10.0.0.0/8, 172.16.0.0/12"); err != nil {
		t.Fatal(err)
	}
	reqFromProxy := httptest.NewRequest(http.MethodGet, "/", nil)
	reqFromProxy.RemoteAddr = "10.1.2.3:5000"
	reqFromProxy.Header.Set("X-Forwarded-For", "203.0.113.9, 10.1.2.3")
	if got := middleware.ClientIP(reqFromProxy); got != "203.0.113.9" {
		t.Fatalf("expected 203.0.113.9 from trusted CIDR, got %q", got)
	}

	reqSpoofedLeft := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSpoofedLeft.RemoteAddr = "10.1.2.3:5000"
	reqSpoofedLeft.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5, 10.0.0.2")
	if got := middleware.ClientIP(reqSpoofedLeft); got != "203.0.113.5" {
		t.Fatalf("expected rightmost untrusted 203.0.113.5, got %q", got)
	}

	reqInvalidLeft := httptest.NewRequest(http.MethodGet, "/", nil)
	reqInvalidLeft.RemoteAddr = "10.1.2.3:5000"
	reqInvalidLeft.Header.Set("X-Forwarded-For", "not-an-ip, 203.0.113.5")
	if got := middleware.ClientIP(reqInvalidLeft); got != "203.0.113.5" {
		t.Fatalf("expected 203.0.113.5 despite invalid leftmost token, got %q", got)
	}

	reqInvalidRight := httptest.NewRequest(http.MethodGet, "/", nil)
	reqInvalidRight.RemoteAddr = "10.1.2.3:5000"
	reqInvalidRight.Header.Set("X-Forwarded-For", "203.0.113.5, not-an-ip")
	if got := middleware.ClientIP(reqInvalidRight); got != "10.1.2.3" {
		t.Fatalf("expected fallback to RemoteAddr 10.1.2.3 on invalid rightmost XFF, got %q", got)
	}

	// Untrusted RemoteAddr with CIDR configured -> ignore X-Forwarded-For
	reqSpoofed := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSpoofed.RemoteAddr = "198.51.100.10:5000"
	reqSpoofed.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := middleware.ClientIP(reqSpoofed); got != "198.51.100.10" {
		t.Fatalf("expected 198.51.100.10 for untrusted peer, got %q", got)
	}

	// trustProxy=true -> honor right-to-left public X-Forwarded-For, reject malformed XFF
	if err := middleware.ConfigureTrustedProxies(true, ""); err != nil {
		t.Fatal(err)
	}
	if got := middleware.ClientIP(reqSpoofed); got != "203.0.113.9" {
		t.Fatalf("expected 203.0.113.9 when trustProxy=true, got %q", got)
	}
	reqTrustAllSpoofed := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTrustAllSpoofed.RemoteAddr = "198.51.100.10:5000"
	reqTrustAllSpoofed.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5, 10.0.0.5")
	if got := middleware.ClientIP(reqTrustAllSpoofed); got != "203.0.113.5" {
		t.Fatalf("expected rightmost public 203.0.113.5 when trustProxy=true, got %q", got)
	}
	reqTrustAllPrivateOnly := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTrustAllPrivateOnly.RemoteAddr = "198.51.100.10:5000"
	reqTrustAllPrivateOnly.Header.Set("X-Forwarded-For", "192.168.1.5, 10.0.0.1")
	if got := middleware.ClientIP(reqTrustAllPrivateOnly); got != "10.0.0.1" {
		t.Fatalf("expected rightmost valid private 10.0.0.1 when only private IPs exist, got %q", got)
	}
	reqBadXFF := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBadXFF.RemoteAddr = "198.51.100.10:5000"
	reqBadXFF.Header.Set("X-Forwarded-For", "<script>alert(1)</script>")
	if got := middleware.ClientIP(reqBadXFF); got != "198.51.100.10" {
		t.Fatalf("expected fallback to RemoteAddr on invalid XFF, got %q", got)
	}

	// Race test under concurrent ConfigureTrustedProxies + ClientIP calls
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if idx%2 == 0 {
					_ = middleware.ConfigureTrustedProxies(j%2 == 0, "10.0.0.0/8")
				} else {
					r := httptest.NewRequest(http.MethodGet, "/", nil)
					r.RemoteAddr = "10.0.0.5:8080"
					r.Header.Set("X-Forwarded-For", "203.0.113.42")
					_ = middleware.ClientIP(r)
				}
			}
		}(i)
	}
	wg.Wait()
}

func makeMultipartReq(t *testing.T, url, fieldName, filename, contentType string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	h.Set("Content-Disposition", `form-data; name="`+esc.Replace(fieldName)+`"; filename="`+esc.Replace(filename)+`"`)
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	pw, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, url, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer valid-token")
	return req
}

func TestSecurityHardening_NotesUploadsAndDownloads(t *testing.T) {
	db := openM3TestDB(t)
	uploadDir := t.TempDir()
	cfg := &config.Config{
		UploadDir:      uploadDir,
		MaxUploadBytes: 1024, // 1 KB for testing oversized upload
	}
	svc := notes.NewService(db, cfg)
	h := notes.NewHandler(svc)

	r := chi.NewRouter()
	r.Use(middleware.AuthMiddleware(stubTokenVerifier{userID: "user-1", role: "aspirant"}))
	r.Post("/files", h.UploadFile)
	r.Get("/files/{id}/download", h.DownloadFile)

	// 1. Oversized upload (> MaxUploadBytes + 64KB) -> 413
	huge := bytes.Repeat([]byte("A"), 80*1024)
	reqHuge := makeMultipartReq(t, "/files", "file", "huge.txt", "text/plain", huge)
	recHuge := httptest.NewRecorder()
	r.ServeHTTP(recHuge, reqHuge)
	if recHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized upload, got %d (%s)", recHuge.Code, recHuge.Body.String())
	}

	// 2. Spoofed .pdf without %PDF- magic header -> 400
	reqFakePDF := makeMultipartReq(t, "/files", "file", "evil.pdf", "application/pdf", []byte("\x89PNG\r\n\x1a\nfake"))
	recFakePDF := httptest.NewRecorder()
	r.ServeHTTP(recFakePDF, reqFakePDF)
	if recFakePDF.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for fake PDF, got %d (%s)", recFakePDF.Code, recFakePDF.Body.String())
	}

	// 3. Spoofed .txt with NUL bytes -> 400
	reqNulTXT := makeMultipartReq(t, "/files", "file", "evil.txt", "text/plain", []byte("hello\x00world"))
	recNulTXT := httptest.NewRecorder()
	r.ServeHTTP(recNulTXT, reqNulTXT)
	if recNulTXT.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for binary NUL in txt, got %d", recNulTXT.Code)
	}

	// 4. Spoofed .md with invalid UTF-8 -> 400
	reqBadUTF8 := makeMultipartReq(t, "/files", "file", "evil.md", "text/markdown", []byte{0xff, 0xfe, 0xfd})
	recBadUTF8 := httptest.NewRecorder()
	r.ServeHTTP(recBadUTF8, reqBadUTF8)
	if recBadUTF8.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid UTF-8 md, got %d", recBadUTF8.Code)
	}

	// 5. Valid PDF with spoofed client Content-Type -> 201 and stored detected MIME application/pdf
	reqValidPDF := makeMultipartReq(t, "/files", "file", `my"notes.pdf`, "application/octet-stream", []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n"))
	recValidPDF := httptest.NewRecorder()
	r.ServeHTTP(recValidPDF, reqValidPDF)
	if recValidPDF.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid PDF, got %d (%s)", recValidPDF.Code, recValidPDF.Body.String())
	}
	var uploadEnv struct {
		Success bool                `json:"success"`
		Data    models.UploadedFile `json:"data"`
	}
	if err := json.Unmarshal(recValidPDF.Body.Bytes(), &uploadEnv); err != nil {
		t.Fatal(err)
	}
	if uploadEnv.Data.MimeType != "application/pdf" {
		t.Fatalf("expected detected MimeType application/pdf, got %q", uploadEnv.Data.MimeType)
	}

	// 6. Valid UTF-8 Markdown -> 201 and stored text/plain MIME
	reqValidMD := makeMultipartReq(t, "/files", "file", "polity.md", "application/octet-stream", []byte("# Polity\nArticle 21 — Right to Life"))
	recValidMD := httptest.NewRecorder()
	r.ServeHTTP(recValidMD, reqValidMD)
	if recValidMD.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid MD, got %d (%s)", recValidMD.Code, recValidMD.Body.String())
	}

	// 7. Download sets X-Content-Type-Options: nosniff and safe Content-Disposition
	reqDL := httptest.NewRequest(http.MethodGet, "/files/"+uploadEnv.Data.ID+"/download", nil)
	reqDL.Header.Set("Authorization", "Bearer valid-token")
	recDL := httptest.NewRecorder()
	r.ServeHTTP(recDL, reqDL)
	if recDL.Code != http.StatusOK {
		t.Fatalf("expected 200 on download, got %d", recDL.Code)
	}
	if got := recDL.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff on download, got %q", got)
	}
	cd := recDL.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment;") || strings.Contains(cd, `filename="my"notes.pdf"`) {
		t.Fatalf("expected safe escaped Content-Disposition attachment header, got %q", cd)
	}

	// 8. Path containment check in GetFileForDownload
	traversalFile := &models.UploadedFile{
		ID:               models.NewUUID(),
		UserID:           "user-1",
		OriginalFilename: "secret.txt",
		StoredFilename:   "../../secret.txt",
		MimeType:         "text/plain",
		SizeBytes:        10,
		Category:         "personal_notes",
	}
	if err := db.Create(traversalFile).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.GetFileForDownload("user-1", traversalFile.ID); err == nil {
		t.Fatalf("expected path traversal StoredFilename to be rejected")
	}

	// 9. ToggleBookmark explicit ErrRecordNotFound handling
	res1, err := svc.ToggleBookmark("user-1", notes.ToggleBookmarkInput{
		EntityType: "topic",
		EntityID:   "topic-1",
		Label:      "Polity",
	})
	if err != nil || res1["bookmarked"] != true {
		t.Fatalf("expected first ToggleBookmark to create bookmark, got res=%v err=%v", res1, err)
	}
	res2, err := svc.ToggleBookmark("user-1", notes.ToggleBookmarkInput{
		EntityType: "topic",
		EntityID:   "topic-1",
	})
	if err != nil || res2["bookmarked"] != false {
		t.Fatalf("expected second ToggleBookmark to delete bookmark, got res=%v err=%v", res2, err)
	}
}

func TestSecurityHardening_AIErrorSanitizationAndValidation(t *testing.T) {
	db := openM3TestDB(t)
	userID := models.NewUUID()
	topicID := models.NewUUID()
	if err := db.Create(&models.User{
		ID:           userID,
		Email:        "ai-sec@example.com",
		PasswordHash: "hash",
		FullName:     "AI Sec",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.UserPreference{
		ID:                     models.NewUUID(),
		UserID:                 userID,
		WeeklyAvailabilityJSON: "{}",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SyllabusTopic{
		ID:        topicID,
		SubjectID: "subj-1",
		Code:      "POL_FR",
		Title:     "Fundamental Rights",
	}).Error; err != nil {
		t.Fatal(err)
	}

	// A. Upstream 500 with huge secret payload -> truncated internally, sanitized externally
	secretPayload := "SECRET_UPSTREAM_TOKEN_XYZ " + strings.Repeat("Z", 600)
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"data":[]}`)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, secretPayload)
	}))
	defer errSrv.Close()

	errProv := ai.NewOpenAICompatProvider("gemini", errSrv.URL, "test-key", "gemini-2.5-flash-lite", 2*time.Second, 0, true)
	if !errProv.Health(context.Background()) {
		t.Fatalf("expected Health to return true on 200")
	}

	// Verify provider error truncation <= 300 chars of upstream body
	_, provErr := errProv.Chat(context.Background(), "sys", "usr", false)
	if provErr == nil {
		t.Fatalf("expected error from 500 upstream")
	}
	if strings.Contains(provErr.Error(), strings.Repeat("Z", 350)) {
		t.Fatalf("expected upstream error body truncated to <=300 chars, got len=%d", len(provErr.Error()))
	}

	aiSvc := ai.NewService(db, errProv)

	// Query length > 4000 -> 400 query_too_long
	_, chatLenErr := aiSvc.Chat(context.Background(), userID, ai.ChatInput{Query: strings.Repeat("a", 4001)})
	var appErr *middleware.AppError
	if !errors.As(chatLenErr, &appErr) || appErr.Status != http.StatusBadRequest || appErr.Code != "query_too_long" {
		t.Fatalf("expected 400 query_too_long, got %v", chatLenErr)
	}

	// Chat upstream error -> sanitized 503 message without secret payload, logged in ai_runs
	_, chatErr := aiSvc.Chat(context.Background(), userID, ai.ChatInput{Query: "Explain Article 21"})
	if !errors.As(chatErr, &appErr) || appErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on chat upstream error, got %v", chatErr)
	}
	if strings.Contains(appErr.Message, "SECRET_UPSTREAM_TOKEN_XYZ") {
		t.Fatalf("raw upstream error leaked to chat client: %q", appErr.Message)
	}

	// RecommendPlan fallback -> sanitized FallbackReason
	advice, recErr := aiSvc.RecommendPlan(context.Background(), userID, "missed day")
	if recErr != nil {
		t.Fatalf("expected fallback advice without error, got %v", recErr)
	}
	if strings.Contains(advice.FallbackReason, "SECRET_UPSTREAM_TOKEN_XYZ") {
		t.Fatalf("raw upstream error leaked in RecommendPlan FallbackReason: %q", advice.FallbackReason)
	}

	// EvaluateAndUpdateProfile -> sanitized 503
	_, evalErr := aiSvc.EvaluateAndUpdateProfile(context.Background(), userID, "manual")
	if !errors.As(evalErr, &appErr) || strings.Contains(appErr.Message, "SECRET_UPSTREAM_TOKEN_XYZ") {
		t.Fatalf("raw upstream error leaked in EvaluateAndUpdateProfile: %v", evalErr)
	}

	// answers.Service -> sanitized EvaluationError
	ansSvc := answers.NewService(db, errProv)
	subRes, subErr := ansSvc.SaveOrSubmit(context.Background(), userID, answers.SaveAnswerInput{
		QuestionText: "Discuss Article 21",
		AnswerText:   "Article 21 guarantees protection of life and personal liberty according to procedure established by law.",
		Submit:       true,
		Evaluate:     true,
	})
	if subErr != nil {
		t.Fatalf("unexpected SaveOrSubmit error: %v", subErr)
	}
	if subRes.EvaluationError == "" || strings.Contains(subRes.EvaluationError, "SECRET_UPSTREAM_TOKEN_XYZ") {
		t.Fatalf("expected sanitized EvaluationError, got %q", subRes.EvaluationError)
	}

	// Verify internal AIRun recorded truncated error
	var run models.AIRun
	if err := db.Where("user_id = ? AND status = 'error'", userID).Order("created_at DESC").First(&run).Error; err != nil {
		t.Fatalf("expected AIRun error log: %v", err)
	}
	if !strings.Contains(run.ErrorMessage, "SECRET_UPSTREAM_TOKEN_XYZ") {
		t.Fatalf("expected internal AIRun.ErrorMessage to retain truncated provider error, got %q", run.ErrorMessage)
	}

	// B. HTTP 429 Retry-After honored and capped within context
	var attempts atomic.Int32
	retrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"rate limited"}}`)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"{\"questions\":[{\"prompt\":\"\",\"options\":[\"A\",\"B\"],\"correct_index\":0},{\"prompt\":\"Bad index\",\"options\":[\"A\",\"B\"],\"correct_index\":5},{\"prompt\":\"Valid Q\",\"options\":[\"A\",\"B\"],\"correct_index\":1,\"explanation\":\"Because B\"}]}"}}]}`)
	}))
	defer retrySrv.Close()

	retryProv := ai.NewOpenAICompatProvider("gemini", retrySrv.URL, "test-key", "gemini-2.5-flash-lite", 2*time.Second, 1, true)
	mcqSvc := ai.NewService(db, retryProv)
	mcqRes, mcqErr := mcqSvc.GenerateQuestions(context.Background(), userID, ai.GenerateQuestionsInput{
		TopicID: topicID,
		Count:   3,
	})
	if mcqErr != nil {
		t.Fatalf("expected retry after 429 to succeed, got %v", mcqErr)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts on 429 retry, got %d", attempts.Load())
	}
	if len(mcqRes.Questions) != 1 || mcqRes.Questions[0].Prompt != "Valid Q" {
		t.Fatalf("expected invalid MCQs filtered out, leaving 1 valid MCQ, got %+v", mcqRes.Questions)
	}

	// Context cancellation during capped Retry-After (Retry-After: 30s with 150ms ctx)
	slow429Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `rate limited`)
	}))
	defer slow429Srv.Close()
	slowProv := ai.NewOpenAICompatProvider("gemini", slow429Srv.URL, "test-key", "gemini-2.5-flash-lite", 2*time.Second, 1, true)
	ctxShort, cancelShort := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancelShort()
	start := time.Now()
	_, slowErr := slowProv.Chat(ctxShort, "sys", "usr", false)
	elapsed := time.Since(start)
	if !errors.Is(slowErr, context.DeadlineExceeded) || elapsed > time.Second {
		t.Fatalf("expected prompt context cancellation on large Retry-After, got err=%v elapsed=%v", slowErr, elapsed)
	}

	// C. All generated questions invalid -> 502 ai_invalid_response
	badMCQSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"{\"questions\":[{\"prompt\":\"Only one option\",\"options\":[\"A\"],\"correct_index\":0}]}"}}]}`)
	}))
	defer badMCQSrv.Close()
	badMCQProv := ai.NewOpenAICompatProvider("gemini", badMCQSrv.URL, "test-key", "gemini-2.5-flash-lite", 2*time.Second, 0, true)
	badMCQSvc := ai.NewService(db, badMCQProv)
	_, badMCQErr := badMCQSvc.GenerateQuestions(context.Background(), userID, ai.GenerateQuestionsInput{TopicID: topicID, Count: 1})
	if !errors.As(badMCQErr, &appErr) || appErr.Status != http.StatusBadGateway {
		t.Fatalf("expected 502 when all generated questions are invalid, got %v", badMCQErr)
	}
}
