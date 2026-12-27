package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/notes"
	"github.com/syllabusos/backend/migrations"
)

func TestChallenger_Area1_ConfigDatabaseAndMigrationEdgeCases(t *testing.T) {
	cases := []struct {
		name       string
		driverEnv  string
		urlEnv     string
		wantDriver string
		wantErr    bool
	}{
		{"uppercase_postgres_scheme", "", "  POSTGRES://user:pass@localhost:5432/db?sslmode=require  ", "postgres", false},
		{"mixedcase_postgresql_scheme", "", "PostgreSQL://user:pass@localhost:5432/db", "postgres", false},
		{"explicit_driver_with_spaces_and_case", "  PoStGrEsQl  ", "postgres://user:pass@localhost:5432/db", "postgres", false},
		{"explicit_sqlite_overrides_postgres_url", "sqlite", "postgres://user:pass@localhost:5432/db", "sqlite", false},
		{"invalid_scheme_auto_falls_back_to_sqlite", "", "mysql://user:pass@localhost:3306/db", "sqlite", false},
		{"postgres_driver_whitespace_url_fails", "postgres", "   \t\n  ", "", true},
		{"unsupported_driver_fails", "cockroachdb", "postgres://localhost/db", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_DRIVER", tc.driverEnv)
			t.Setenv("DATABASE_URL", tc.urlEnv)
			cfg, err := config.Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("config.Load() err=%v, wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr && cfg.DatabaseDriver != tc.wantDriver {
				t.Fatalf("expected driver=%q, got %q", tc.wantDriver, cfg.DatabaseDriver)
			}
		})
	}

	if _, err := database.Connect(nil); err == nil {
		t.Fatalf("expected Connect(nil) to fail")
	}
	if _, err := database.Connect(&config.Config{DatabaseDriver: "postgres", DatabaseURL: "  \t  "}); err == nil {
		t.Fatalf("expected Connect with whitespace DATABASE_URL to fail")
	}
	if _, err := database.Connect(&config.Config{DatabaseDriver: "postgres", DatabaseURL: "http://not-a-postgres-dsn"}); err == nil {
		t.Fatalf("expected Connect with invalid DSN scheme to fail")
	}

	// Verify no '?' bind-placeholder literals exist outside comments in postgres/*.sql
	pgEntries, err := fs.ReadDir(migrations.FS, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	reComment := regexp.MustCompile(`--.*$`)
	for _, e := range pgEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		raw, err := fs.ReadFile(migrations.FS, "postgres/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			noComment := reComment.ReplaceAllString(line, "")
			if strings.Contains(noComment, "?") {
				t.Fatalf("postgres/%s line %d contains '?' outside comment: %s", e.Name(), i+1, line)
			}
		}
	}
}

func TestChallenger_Area2_Concurrency10RefreshAndAuthBoundaries(t *testing.T) {
	srv, db, _ := setupAuthActivityServer(t, false, "")

	// 1. Exact 128-byte ASCII password + email case/whitespace normalization
	pass128ASCII := strings.Repeat("a", 128)
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "  MixedCase.User+1@Example.COM  ",
		"password":  pass128ASCII,
		"full_name": "  Exact 128  ",
	})
	if code != http.StatusCreated || !env.Success {
		t.Fatalf("expected 128-byte ASCII password accepted, got code=%d env=%+v", code, env)
	}

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "  mixedcase.user+1@example.com ",
		"password": pass128ASCII,
	})
	if code != http.StatusOK {
		t.Fatalf("expected normalized email login 200, got %d (%+v)", code, env)
	}
	var loginAuth struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &loginAuth)
	if loginAuth.User.Email != "mixedcase.user+1@example.com" {
		t.Fatalf("expected lowercased trimmed email, got %q", loginAuth.User.Email)
	}

	// 2. Exact 128-byte multi-byte UTF-8 password (64 x "é" = 128 bytes) -> accepted
	pass128UTF8 := strings.Repeat("é", 64)
	if len(pass128UTF8) != 128 {
		t.Fatalf("expected 128 bytes, got %d", len(pass128UTF8))
	}
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "utf8_128@example.com",
		"password":  pass128UTF8,
		"full_name": "UTF8 128",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 128-byte UTF-8 password accepted, got %d", code)
	}

	// 3. 129-byte multi-byte UTF-8 password (43 x "€" = 129 bytes, 43 runes) -> rejected
	pass129UTF8 := strings.Repeat("€", 43)
	if len(pass129UTF8) != 129 {
		t.Fatalf("expected 129 bytes, got %d", len(pass129UTF8))
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "utf8_129@example.com",
		"password":  pass129UTF8,
		"full_name": "UTF8 129",
	})
	if code != http.StatusBadRequest || env.Error == nil || env.Error.Code != "password_too_long" {
		t.Fatalf("expected 400 password_too_long for 129-byte UTF-8 password, got code=%d env=%+v", code, env)
	}

	// 4. Empty / whitespace email & whitespace full_name rejections
	for _, bad := range []map[string]string{
		{"email": "", "password": "ValidPassword123", "full_name": "Test"},
		{"email": "   ", "password": "ValidPassword123", "full_name": "Test"},
		{"email": "no-at-sign.com", "password": "ValidPassword123", "full_name": "Test"},
		{"email": "valid@example.com", "password": "ValidPassword123", "full_name": "   "},
	} {
		code, _ := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", bad)
		if code != http.StatusBadRequest {
			t.Fatalf("expected 400 for bad register payload %+v, got %d", bad, code)
		}
	}

	// 5. 10-goroutine concurrent Refresh race on same token
	var tokRec models.RefreshToken
	if err := db.Where("user_id = ? AND revoked_at IS NULL", loginAuth.User.ID).Order("created_at DESC").First(&tokRec).Error; err != nil {
		t.Fatal(err)
	}
	familyID := tokRec.FamilyID

	const workers = 10
	var wg sync.WaitGroup
	var startGate sync.WaitGroup
	startGate.Add(1)
	codes := make(chan int, workers)
	var mu sync.Mutex
	var winnerRefresh string

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			startGate.Wait()
			c, e := doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
				"refresh_token": loginAuth.RefreshToken,
			})
			codes <- c
			if c == http.StatusOK {
				var r struct {
					RefreshToken string `json:"refresh_token"`
				}
				_ = json.Unmarshal(e.Data, &r)
				mu.Lock()
				winnerRefresh = r.RefreshToken
				mu.Unlock()
			}
		}()
	}
	startGate.Done()
	wg.Wait()
	close(codes)

	okCount, failCount := 0, 0
	for c := range codes {
		if c == http.StatusOK {
			okCount++
		} else if c == http.StatusUnauthorized {
			failCount++
		} else {
			t.Fatalf("unexpected concurrent refresh code: %d", c)
		}
	}
	if okCount != 1 || failCount != workers-1 {
		t.Fatalf("expected 1 OK and %d 401s across 10 racers, got ok=%d fail=%d", workers-1, okCount, failCount)
	}

	var activeInFamily int64
	if err := db.Model(&models.RefreshToken{}).Where("family_id = ? AND revoked_at IS NULL", familyID).Count(&activeInFamily).Error; err != nil {
		t.Fatal(err)
	}
	if activeInFamily != 0 {
		t.Fatalf("expected 0 unrevoked tokens in family %s after concurrent reuse, got %d", familyID, activeInFamily)
	}
	if winnerRefresh != "" {
		code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
			"refresh_token": winnerRefresh,
		})
		if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "token_reuse_detected" {
			t.Fatalf("expected winner rotated token to fail with 401 token_reuse_detected, got code=%d env=%+v", code, env)
		}
	}

	// 6. Logout with revoked, expired, and malformed tokens
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/logout", "", map[string]string{
		"refresh_token": loginAuth.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 on logout with revoked token, got %d", code)
	}
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/logout", "not.a.jwt", map[string]string{
		"refresh_token": "malformed-token-value-123",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 on logout with malformed tokens, got %d", code)
	}

	// Login again, backdate token expiry, then Logout with expired token
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "mixedcase.user+1@example.com",
		"password": pass128ASCII,
	})
	if code != http.StatusOK {
		t.Fatalf("login failed: %d", code)
	}
	var expAuth struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(env.Data, &expAuth)
	if err := db.Model(&models.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", loginAuth.User.ID).
		Update("expires_at", time.Now().UTC().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/logout", "", map[string]string{
		"refresh_token": expAuth.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 on logout with expired refresh token, got %d", code)
	}
}

func TestChallenger_Area3_UploadsDownloadsRateLimiterAndClientIP(t *testing.T) {
	db := openM3TestDB(t)
	uploadDir := t.TempDir()
	cfg := &config.Config{
		UploadDir:      uploadDir,
		MaxUploadBytes: 4096,
	}
	svc := notes.NewService(db, cfg)
	h := notes.NewHandler(svc)

	r := chi.NewRouter()
	r.Use(middleware.AuthMiddleware(stubTokenVerifier{userID: "user-1", role: "aspirant"}))
	r.Post("/files", h.UploadFile)
	r.Get("/files/{id}/download", h.DownloadFile)

	// 1. Path traversal in upload filename (POSIX & Windows) -> stored safely inside UploadDir
	for _, fname := range []string{"../../etc/passwd.txt", `..\..\Windows\System32\evil.txt`, "dir/sub/note.md"} {
		req := makeMultipartReq(t, "/files", "file", fname, "text/plain", []byte("CLEAN UPPERCASE CONTENT"))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %q failed: code=%d body=%s", fname, rec.Code, rec.Body.String())
		}
		var env struct {
			Data models.UploadedFile `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if strings.Contains(env.Data.StoredFilename, "..") || strings.ContainsAny(env.Data.StoredFilename, `/\`) {
			t.Fatalf("stored filename escaped: %q", env.Data.StoredFilename)
		}
		if _, fullPath, err := svc.GetFileForDownload("user-1", env.Data.ID); err != nil {
			t.Fatalf("GetFileForDownload failed for %q: %v", fname, err)
		} else if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(uploadDir)) {
			t.Fatalf("resolved path %q outside uploadDir %q", fullPath, uploadDir)
		}
	}

	// 2. Truncated %PDF-, fake PDF, binary control byte in .txt, 0-byte .txt, 512-byte UTF-8 boundary split
	reqTruncPDF := makeMultipartReq(t, "/files", "file", "trunc.pdf", "application/pdf", []byte("%PDF-"))
	recTruncPDF := httptest.NewRecorder()
	r.ServeHTTP(recTruncPDF, reqTruncPDF)
	if recTruncPDF.Code != http.StatusCreated {
		t.Fatalf("expected truncated %%PDF- accepted, got %d (%s)", recTruncPDF.Code, recTruncPDF.Body.String())
	}

	reqFakePDF := makeMultipartReq(t, "/files", "file", "fake.pdf", "application/pdf", []byte("<html>not a pdf</html>"))
	recFakePDF := httptest.NewRecorder()
	r.ServeHTTP(recFakePDF, reqFakePDF)
	if recFakePDF.Code != http.StatusBadRequest {
		t.Fatalf("expected fake PDF rejected 400, got %d", recFakePDF.Code)
	}

	reqCtrlTXT := makeMultipartReq(t, "/files", "file", "ctrl.txt", "text/plain", []byte("hello\x07world"))
	recCtrlTXT := httptest.NewRecorder()
	r.ServeHTTP(recCtrlTXT, reqCtrlTXT)
	if recCtrlTXT.Code != http.StatusBadRequest {
		t.Fatalf("expected binary control byte in .txt rejected 400, got %d", recCtrlTXT.Code)
	}

	reqEmptyTXT := makeMultipartReq(t, "/files", "file", "empty.txt", "text/plain", []byte{})
	recEmptyTXT := httptest.NewRecorder()
	r.ServeHTTP(recEmptyTXT, reqEmptyTXT)
	if recEmptyTXT.Code != http.StatusCreated {
		t.Fatalf("expected 0-byte .txt accepted, got %d (%s)", recEmptyTXT.Code, recEmptyTXT.Body.String())
	}

	splitUTF8 := append(bytes.Repeat([]byte("a"), 511), []byte("€")...) // 3-byte rune split across byte 512
	reqSplitUTF8 := makeMultipartReq(t, "/files", "file", "split.md", "text/markdown", splitUTF8)
	recSplitUTF8 := httptest.NewRecorder()
	r.ServeHTTP(recSplitUTF8, reqSplitUTF8)
	if recSplitUTF8.Code != http.StatusCreated {
		t.Fatalf("expected valid UTF-8 split at byte 512 accepted, got %d (%s)", recSplitUTF8.Code, recSplitUTF8.Body.String())
	}

	// 3. Content-Disposition header injection check for quotes, newlines, slashes in OriginalFilename
	for _, nastyName := range []string{
		"evil\r\nX-Injected: yes.txt",
		`bad"quote;param=1.pdf`,
		`path/with\slashes.txt`,
	} {
		req := makeMultipartReq(t, "/files", "file", "ok.txt", "text/plain", []byte("hello"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var env struct {
			Data models.UploadedFile `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		if err := db.Model(&models.UploadedFile{}).Where("id = ?", env.Data.ID).Update("original_filename", nastyName).Error; err != nil {
			t.Fatal(err)
		}

		dlReq := httptest.NewRequest(http.MethodGet, "/files/"+env.Data.ID+"/download", nil)
		dlReq.Header.Set("Authorization", "Bearer valid-token")
		dlRec := httptest.NewRecorder()
		r.ServeHTTP(dlRec, dlReq)
		if dlRec.Code != http.StatusOK {
			t.Fatalf("download failed for %q: %d", nastyName, dlRec.Code)
		}
		cd := dlRec.Header().Get("Content-Disposition")
		if strings.ContainsAny(cd, "\r\n") {
			t.Fatalf("Content-Disposition contains raw CR/LF for %q: %q", nastyName, cd)
		}
		if dlRec.Header().Get("X-Injected") != "" {
			t.Fatalf("header injection succeeded for %q", nastyName)
		}
	}

	// 4. Concurrent RateLimiter burst test
	t.Cleanup(func() { _ = middleware.ConfigureTrustedProxies(false, "") })
	_ = middleware.ConfigureTrustedProxies(false, "")
	rl := middleware.NewRateLimiter(5, time.Minute)
	rlH := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	var okCnt, rlCnt atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/burst", nil)
			req.RemoteAddr = "198.51.100.77:9000"
			rec := httptest.NewRecorder()
			rlH.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				okCnt.Add(1)
			} else if rec.Code == http.StatusTooManyRequests {
				rlCnt.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCnt.Load() != 5 || rlCnt.Load() != 15 {
		t.Fatalf("expected 5 OK and 15 429s under concurrent burst, got ok=%d rl=%d", okCnt.Load(), rlCnt.Load())
	}

	// 5. ClientIP multi-hop & IPv6 CIDR matching
	if err := middleware.ConfigureTrustedProxies(false, "10.0.0.0/8, 172.16.0.0/12, fd00::/8"); err != nil {
		t.Fatal(err)
	}
	reqMulti := httptest.NewRequest(http.MethodGet, "/", nil)
	reqMulti.RemoteAddr = "172.16.5.4:8080"
	reqMulti.Header.Set("X-Forwarded-For", "203.0.113.55, 10.0.0.2, 172.16.5.4")
	if got := middleware.ClientIP(reqMulti); got != "203.0.113.55" {
		t.Fatalf("expected 203.0.113.55 for multi-hop XFF, got %q", got)
	}

	reqV6 := httptest.NewRequest(http.MethodGet, "/", nil)
	reqV6.RemoteAddr = "[fd00::1]:8080"
	reqV6.Header.Set("X-Forwarded-For", "2001:db8::42, fd00::1")
	if got := middleware.ClientIP(reqV6); got != "2001:db8::42" {
		t.Fatalf("expected 2001:db8::42 for IPv6 CIDR proxy, got %q", got)
	}

	// 6. ClientIP right-to-left spoofing & malformed-token regression checks (with CIDRs)
	for _, tc := range []struct {
		name string
		xff  string
		want string
	}{
		{"spoofed_leftmost_with_cidr", "1.1.1.1, 203.0.113.5, 10.0.0.2", "203.0.113.5"},
		{"invalid_leftmost_before_client", "not-an-ip, 203.0.113.5, 10.0.0.2", "203.0.113.5"},
		{"invalid_token_stops_traversal", "203.0.113.5, not-an-ip, 10.0.0.2", "10.0.0.2"},
		{"all_trusted_cidrs_fallback_remote", "10.0.0.9, 172.16.0.5", "10.0.0.2"},
	} {
		t.Run("cidr_"+tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "10.0.0.2:8080"
			req.Header.Set("X-Forwarded-For", tc.xff)
			if got := middleware.ClientIP(req); got != tc.want {
				t.Fatalf("ClientIP(xff=%q) = %q, want %q", tc.xff, got, tc.want)
			}
		})
	}

	// 7. ClientIP right-to-left checks when trustAllProxies=true and no CIDRs configured
	if err := middleware.ConfigureTrustedProxies(true, ""); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		xff  string
		want string
	}{
		{"spoofed_leftmost_skips_private_hop", "1.1.1.1, 203.0.113.9, 10.0.0.1", "203.0.113.9"},
		{"malformed_rightmost_falls_back_to_remote", "203.0.113.9, garbage", "198.51.100.10"},
		{"only_private_and_loopback_returns_rightmost_valid", "10.0.0.1, 127.0.0.1", "127.0.0.1"},
	} {
		t.Run("trustall_"+tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "198.51.100.10:8080"
			req.Header.Set("X-Forwarded-For", tc.xff)
			if got := middleware.ClientIP(req); got != tc.want {
				t.Fatalf("ClientIP(xff=%q) = %q, want %q", tc.xff, got, tc.want)
			}
		})
	}

	// 8. RateLimiter bounded active-window capacity (>10,000 non-expired entries)
	_ = middleware.ConfigureTrustedProxies(false, "")
	boundedRL := middleware.NewRateLimiter(2, 10*time.Minute)
	boundedH := boundedRL.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	start := time.Now()
	for i := 0; i < 10500; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/cap/%d", i), nil)
		req.RemoteAddr = "192.0.2.50:1234"
		rec := httptest.NewRecorder()
		boundedH.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for unique key %d, got %d", i, rec.Code)
		}
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("bounded active-window insertion took too long (%v), possible O(N^2) sweep regression", elapsed)
	}
	// Verify rate limiting still works accurately for a repeated IP+path
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/cap/repeat", nil)
		req.RemoteAddr = "192.0.2.51:1234"
		rec := httptest.NewRecorder()
		boundedH.ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusOK {
			t.Fatalf("repeat req %d expected 200, got %d", i, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("repeat req %d expected 429, got %d", i, rec.Code)
		}
	}
}

func TestChallenger_Area4_AdminBoundariesAndAIQueryRunes(t *testing.T) {
	srv, db, _ := setupAuthActivityServer(t, false, "")

	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "admin@syllabusos.in",
		"password": "Admin@2027",
	})
	if code != http.StatusOK {
		t.Fatalf("admin login failed: %d", code)
	}
	var adminAuth struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &adminAuth)
	tok := adminAuth.AccessToken

	// 1. Boundary limit/offset on /admin/users and /admin/activity
	for _, path := range []string{
		"/api/v1/admin/users?limit=0&offset=-5",
		"/api/v1/admin/users?limit=9999&offset=-1",
		"/api/v1/admin/activity?limit=0&offset=-5",
		"/api/v1/admin/activity?limit=9999&offset=-1",
	} {
		c, e := doReq(t, srv, http.MethodGet, path, tok, nil)
		if c != http.StatusOK || !e.Success {
			t.Fatalf("GET %s failed: code=%d env=%+v", path, c, e)
		}
	}
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/users?limit=0&offset=-5", tok, nil)
	var uResp struct {
		Users []any `json:"users"`
		Total int64 `json:"total"`
	}
	_ = json.Unmarshal(env.Data, &uResp)
	if len(uResp.Users) != 1 || uResp.Total < 2 {
		t.Fatalf("expected limit=0 clamped to 1 user, got len=%d total=%d", len(uResp.Users), uResp.Total)
	}

	// 2. UpsertChapter version increment across 3 updates
	var subj models.SyllabusSubject
	if err := db.First(&subj).Error; err != nil {
		t.Fatal(err)
	}
	topic := &models.SyllabusTopic{
		ID:        models.NewUUID(),
		SubjectID: subj.ID,
		Code:      "CHAL_TOPIC_3X",
		Title:     "Challenger 3x Version Topic",
	}
	if err := db.Create(topic).Error; err != nil {
		t.Fatal(err)
	}
	for v := 1; v <= 3; v++ {
		code, _ = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
			"topic_id": topic.ID,
			"slug":     "challenger-3x-slug",
			"title":    "Title v" + string(rune('0'+v)),
		})
		if code != http.StatusOK {
			t.Fatalf("upsert iter %d failed: %d", v, code)
		}
	}
	var ch models.Chapter
	_ = db.Where("topic_id = ?", topic.ID).First(&ch).Error
	var vers []models.ContentVersion
	_ = db.Where("entity_type = ? AND entity_id = ?", "chapter", ch.ID).Order("version_number ASC").Find(&vers).Error
	if len(vers) != 3 || vers[0].VersionNumber != 1 || vers[1].VersionNumber != 2 || vers[2].VersionNumber != 3 {
		t.Fatalf("expected versions [1,2,3], got %+v", vers)
	}

	// 2b. UpsertChapter slug collision across different topics -> 409 chapter_slug_exists
	topic2 := &models.SyllabusTopic{
		ID:        models.NewUUID(),
		SubjectID: subj.ID,
		Code:      "CHAL_TOPIC_COLLIDE",
		Title:     "Challenger Slug Collision Topic",
	}
	if err := db.Create(topic2).Error; err != nil {
		t.Fatal(err)
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": topic2.ID,
		"slug":     "challenger-3x-slug",
		"title":    "Colliding Chapter",
	})
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "chapter_slug_exists" {
		t.Fatalf("expected 409 chapter_slug_exists on create collision, got code=%d env=%+v", code, env)
	}
	// Also test slug collision on UPDATE of an existing chapter
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": topic2.ID,
		"slug":     "unique-topic2-slug",
		"title":    "Topic 2 Chapter",
	})
	if code != http.StatusOK {
		t.Fatalf("failed creating topic2 chapter: %d", code)
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": topic2.ID,
		"slug":     "challenger-3x-slug",
		"title":    "Topic 2 Chapter Collide Update",
	})
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "chapter_slug_exists" {
		t.Fatalf("expected 409 chapter_slug_exists on update collision, got code=%d env=%+v", code, env)
	}

	// 2c. Admin users LIKE wildcard escaping ('%', '_', '\')
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "under_score@example.com",
		"password":  "ValidPassword123",
		"full_name": "Literal Underscore",
	})
	if code != http.StatusCreated {
		t.Fatalf("register underscore user failed: %d", code)
	}
	for _, tc := range []struct {
		query string
		want  int64
	}{
		{"search=%25", 0},
		{"search=_", 1},
		{"search=%5C", 0},
	} {
		c, e := doReq(t, srv, http.MethodGet, "/api/v1/admin/users?"+tc.query, tok, nil)
		if c != http.StatusOK {
			t.Fatalf("GET /admin/users?%s failed: %d", tc.query, c)
		}
		var r struct {
			Total int64 `json:"total"`
		}
		_ = json.Unmarshal(e.Data, &r)
		if r.Total != tc.want {
			t.Fatalf("GET /admin/users?%s total=%d, want %d", tc.query, r.Total, tc.want)
		}
	}

	// 2d. ImportQuestionsJSON with empty correct_indices -> 400
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/import/questions/json", tok, []map[string]any{
		{
			"prompt":          "Question with no correct answer?",
			"options":         []string{"Opt1", "Opt2"},
			"correct_indices": []int{},
		},
	})
	if code != http.StatusBadRequest || env.Error == nil || env.Error.Code != "invalid_question" {
		t.Fatalf("expected 400 invalid_question for empty correct_indices, got code=%d env=%+v", code, env)
	}

	// 3. CSV malformed quote & column count errors -> 400
	for i, badCSV := range []string{
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,\"unclosed,A,B,C,D,0,exp\n",
		"topic_code,prompt,opt_a\nPOL_FR,Short row,A\n",
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,Neg idx,A,B,C,D,-1,exp\n",
	} {
		resp, _ := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/admin/import/questions/csv", tok, map[string]string{
			"Content-Type": "text/csv",
		}, []byte(badCSV))
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("malformed CSV case %d expected 400, got %d", i, resp.StatusCode)
		}
	}

	// 4. AI 429 Retry-After negative & HTTP-date formats
	var negAttempts atomic.Int32
	negSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if negAttempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "-5")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, "rate limited")
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"recovered"}}]}`)
	}))
	defer negSrv.Close()
	negProv := ai.NewOpenAICompatProvider("gemini", negSrv.URL, "key", "gemini-2.5-flash-lite", 2*time.Second, 1, true)
	out, err := negProv.Chat(context.Background(), "sys", "usr", false)
	if err != nil || out != "recovered" || negAttempts.Load() != 2 {
		t.Fatalf("expected negative Retry-After immediate retry to recover, out=%q err=%v attempts=%d", out, err, negAttempts.Load())
	}

	dateSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", time.Now().UTC().Add(30*time.Second).Format(http.TimeFormat))
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "rate limited")
	}))
	defer dateSrv.Close()
	dateProv := ai.NewOpenAICompatProvider("gemini", dateSrv.URL, "key", "gemini-2.5-flash-lite", 2*time.Second, 1, true)
	ctxDate, cancelDate := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelDate()
	_, dateErr := dateProv.Chat(ctxDate, "sys", "usr", false)
	if !errors.Is(dateErr, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded on future HTTP-date Retry-After, got %v", dateErr)
	}

	// 5. AI Chat exact 4000 runes (multi-byte UTF-8) vs 4001 runes
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer aiSrv.Close()
	prov := ai.NewOpenAICompatProvider("gemini", aiSrv.URL, "key", "gemini-2.5-flash-lite", 2*time.Second, 0, true)
	aiSvc := ai.NewService(db.DB, prov)

	var usr models.User
	_ = db.Where("email = ?", "admin@syllabusos.in").First(&usr).Error

	q4000 := strings.Repeat("अ", 4000)
	res4000, err := aiSvc.Chat(context.Background(), usr.ID, ai.ChatInput{Query: "  " + q4000 + "  "})
	if err != nil || res4000 == nil || !res4000.UsedAI {
		t.Fatalf("expected 4000-rune UTF-8 query to succeed, got res=%+v err=%v", res4000, err)
	}

	q4001 := strings.Repeat("अ", 4001)
	_, err4001 := aiSvc.Chat(context.Background(), usr.ID, ai.ChatInput{Query: q4001})
	var appErr *middleware.AppError
	if !errors.As(err4001, &appErr) || appErr.Code != "query_too_long" {
		t.Fatalf("expected query_too_long for 4001 runes, got %v", err4001)
	}
}

func TestChallenger_Bug_LogRunUTF8Truncation(t *testing.T) {
	db := openM3TestDB(t)
	userID := models.NewUUID()
	if err := db.Create(&models.User{
		ID:           userID,
		Email:        "utf8-log@example.com",
		PasswordHash: "hash",
		FullName:     "UTF8 Log",
	}).Error; err != nil {
		t.Fatal(err)
	}

	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer aiSrv.Close()

	prov := ai.NewOpenAICompatProvider("gemini", aiSrv.URL, "key", "gemini-2.5-flash-lite", 2*time.Second, 0, true)
	aiSvc := ai.NewService(db, prov)

	// 4000 multi-byte runes passes Chat's rune check, then logRun byte-slices promptSummary[:500].
	q := strings.Repeat("अ", 4000)
	if _, err := aiSvc.Chat(context.Background(), userID, ai.ChatInput{Query: q}); err != nil {
		t.Fatalf("Chat failed: %v", err)
	}

	var run models.AIRun
	if err := db.Where("user_id = ? AND run_type = 'chat'", userID).Order("created_at DESC").First(&run).Error; err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(run.PromptSummary) {
		t.Fatalf("AIRun.PromptSummary contains invalid UTF-8 bytes after truncation (len=%d bytes); Postgres rejects invalid UTF-8 on INSERT", len(run.PromptSummary))
	}
}
