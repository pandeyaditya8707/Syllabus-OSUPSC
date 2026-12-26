package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/syllabusos/backend/internal/app"
	"github.com/syllabusos/backend/internal/auth"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/seed"
)

func setupAuthActivityServer(t *testing.T, trustProxy bool, cidrs string) (*httptest.Server, *database.DB, *config.Config) {
	t.Helper()
	t.Cleanup(func() { _ = middleware.ConfigureTrustedProxies(false, "") })

	tmpDir := t.TempDir()
	cfg := &config.Config{
		AppEnv:            "test",
		Host:              "127.0.0.1",
		Port:              "0",
		LogLevel:          "error",
		FrontendURL:       "http://localhost:3000",
		AllowedCORS:       []string{"http://localhost:3000"},
		DatabaseDriver:    "sqlite",
		DatabasePath:      filepath.Join(tmpDir, "auth_activity.db"),
		SQLiteBusyTimeout: 5000,
		TrustProxy:        trustProxy,
		TrustedProxyCIDRS: cidrs,
		JWTSecret:         "test-jwt-secret-key-at-least-32-chars",
		JWTAccessTTL:      15 * time.Minute,
		JWTRefreshTTL:     24 * time.Hour,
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
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("seed test db: %v", err)
	}

	router := app.NewRouter(app.Dependencies{
		Config: cfg,
		DB:     db,
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, db, cfg
}

func doReqWithHeaders(t *testing.T, srv *httptest.Server, method, path, token string, headers map[string]string, rawBody []byte) (*http.Response, apiEnvelope) {
	t.Helper()
	var bodyReader *bytes.Reader
	if rawBody != nil {
		bodyReader = bytes.NewReader(rawBody)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, srv.URL+path, bodyReader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if _, ok := headers["Content-Type"]; !ok {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	var env apiEnvelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	return resp, env
}

func TestPhase1AuthActivityTrackingAndAdminEndpoints(t *testing.T) {
	srv, db, _ := setupAuthActivityServer(t, true, "")

	// 1. Register user with X-Forwarded-For -> user_registered audit log + LastLoginAt set
	regBody, _ := json.Marshal(map[string]string{
		"email":     "aspirant1@example.com",
		"password":  "StrongPass@2027",
		"full_name": "Aspirant One",
	})
	resp, env := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"X-Forwarded-For": "203.0.113.10, 10.0.0.1",
	}, regBody)
	if resp.StatusCode != http.StatusCreated || !env.Success {
		t.Fatalf("register failed: status=%d env=%+v", resp.StatusCode, env)
	}

	var regAuth struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	if err := json.Unmarshal(env.Data, &regAuth); err != nil {
		t.Fatal(err)
	}
	if regAuth.User == nil || regAuth.User.LastLoginAt == nil {
		t.Fatalf("expected LastLoginAt populated on register")
	}

	var regLog models.AuditLog
	if err := db.Where("user_id = ? AND action = ?", regAuth.User.ID, "user_registered").First(&regLog).Error; err != nil {
		t.Fatalf("expected user_registered audit log: %v", err)
	}
	if regLog.EntityType != "user" || regLog.EntityID != regAuth.User.ID || regLog.IPAddress != "203.0.113.10" {
		t.Fatalf("unexpected user_registered audit log: %+v", regLog)
	}
	if !strings.Contains(regLog.MetadataJSON, `"email":"aspirant1@example.com"`) {
		t.Fatalf("expected metadata_json to include email, got %s", regLog.MetadataJSON)
	}

	// 2. Login twice -> updates LastLoginAt in DB and returned DTO, records user_login logs
	time.Sleep(15 * time.Millisecond)
	loginBody, _ := json.Marshal(map[string]string{
		"email":    "aspirant1@example.com",
		"password": "StrongPass@2027",
	})
	resp, env = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "198.51.100.22",
	}, loginBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login 1 failed: %d", resp.StatusCode)
	}
	var login1 struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &login1)
	if login1.User == nil || login1.User.LastLoginAt == nil {
		t.Fatalf("expected LastLoginAt set on login DTO")
	}
	if !login1.User.LastLoginAt.After(*regAuth.User.LastLoginAt) {
		t.Fatalf("expected login LastLoginAt (%v) > register LastLoginAt (%v)", login1.User.LastLoginAt, regAuth.User.LastLoginAt)
	}

	// 3. Logout with refresh_token -> revokes token and records user_logout (refresh_token_revoked: true)
	logoutBody, _ := json.Marshal(map[string]string{
		"refresh_token": login1.RefreshToken,
	})
	resp, _ = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/logout", "", map[string]string{
		"X-Forwarded-For": "198.51.100.22",
	}, logoutBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout 1 failed: %d", resp.StatusCode)
	}

	var logoutLog1 models.AuditLog
	if err := db.Where("user_id = ? AND action = ?", regAuth.User.ID, "user_logout").Order("created_at DESC").First(&logoutLog1).Error; err != nil {
		t.Fatalf("expected user_logout audit log: %v", err)
	}
	if !strings.Contains(logoutLog1.MetadataJSON, `"refresh_token_revoked":true`) {
		t.Fatalf("expected refresh_token_revoked:true, got %s", logoutLog1.MetadataJSON)
	}

	// 4. Logout with Bearer token only (no refresh_token body) -> best-effort VerifyAccessToken records user_logout
	time.Sleep(15 * time.Millisecond)
	resp, _ = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/logout", regAuth.AccessToken, map[string]string{
		"X-Forwarded-For": "198.51.100.23",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bearer-only logout failed: %d", resp.StatusCode)
	}
	var logoutLog2 models.AuditLog
	if err := db.Where("user_id = ? AND action = ?", regAuth.User.ID, "user_logout").Order("created_at DESC").First(&logoutLog2).Error; err != nil {
		t.Fatalf("expected bearer-only user_logout log: %v", err)
	}
	if !strings.Contains(logoutLog2.MetadataJSON, `"refresh_token_revoked":false`) || logoutLog2.IPAddress != "198.51.100.23" {
		t.Fatalf("unexpected bearer-only logout log: %+v", logoutLog2)
	}

	// 5. RBAC checks on /api/v1/admin/users and /api/v1/admin/activity
	code, _ := doReq(t, srv, http.MethodGet, "/api/v1/admin/users", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated for /admin/users, got %d", code)
	}
	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/users", regAuth.AccessToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 aspirant for /admin/users, got %d", code)
	}
	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity", regAuth.AccessToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 aspirant for /admin/activity, got %d", code)
	}

	// 6. Login as seeded admin & verify /admin/users
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "admin@syllabusos.in",
		"password": "Admin@2027",
	})
	if code != http.StatusOK {
		t.Fatalf("admin login failed: %d", code)
	}
	var adminAuth struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &adminAuth)

	resp, env = doReqWithHeaders(t, srv, http.MethodGet, "/api/v1/admin/users?search=aspirant1", adminAuth.AccessToken, nil, nil)
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("GET /admin/users failed: status=%d env=%+v", resp.StatusCode, env)
	}
	// Ensure password_hash is never exposed
	if strings.Contains(string(env.Data), "password_hash") || strings.Contains(string(env.Data), "$argon2id$") {
		t.Fatalf("admin/users leaked password hash: %s", string(env.Data))
	}

	var usersResp struct {
		Users []struct {
			ID           string     `json:"id"`
			Email        string     `json:"email"`
			FullName     string     `json:"full_name"`
			Role         string     `json:"role"`
			LoginCount   int64      `json:"login_count"`
			LastLoginAt  *time.Time `json:"last_login_at"`
			LastLogoutAt *time.Time `json:"last_logout_at"`
		} `json:"users"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &usersResp); err != nil {
		t.Fatal(err)
	}
	if usersResp.Total != 1 || len(usersResp.Users) != 1 {
		t.Fatalf("expected 1 matching user, got total=%d len=%d", usersResp.Total, len(usersResp.Users))
	}
	u := usersResp.Users[0]
	if u.Email != "aspirant1@example.com" || u.LoginCount != 1 || u.LastLoginAt == nil || u.LastLogoutAt == nil {
		t.Fatalf("unexpected admin user summary: %+v", u)
	}

	// Verify pagination & ordering on /admin/users
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/users?limit=1&offset=0", adminAuth.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /admin/users paginated failed: %d", code)
	}
	_ = json.Unmarshal(env.Data, &usersResp)
	if len(usersResp.Users) != 1 || usersResp.Total < 3 {
		t.Fatalf("expected limit=1 and total>=3, got len=%d total=%d", len(usersResp.Users), usersResp.Total)
	}
	// Admin logged in most recently, so admin should appear first
	if usersResp.Users[0].ID != adminAuth.User.ID {
		t.Fatalf("expected most recently logged-in user (admin) first, got %s", usersResp.Users[0].Email)
	}

	// Verify LIKE wildcards (% and _) in search are escaped literally
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/users?search=%25", adminAuth.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /admin/users wildcard search failed: %d", code)
	}
	_ = json.Unmarshal(env.Data, &usersResp)
	if usersResp.Total != 0 || len(usersResp.Users) != 0 {
		t.Fatalf("expected 0 users for literal %% search, got total=%d len=%d", usersResp.Total, len(usersResp.Users))
	}

	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/users?search=_", adminAuth.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /admin/users underscore search failed: %d", code)
	}
	_ = json.Unmarshal(env.Data, &usersResp)
	if usersResp.Total != 0 || len(usersResp.Users) != 0 {
		t.Fatalf("expected 0 users for literal _ search, got total=%d len=%d", usersResp.Total, len(usersResp.Users))
	}

	// 7. Verify /api/v1/admin/activity filtering & enrichment
	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity?user_id="+regAuth.User.ID+"&action=user_logout&limit=10&offset=0", adminAuth.AccessToken, nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("GET /admin/activity failed: status=%d env=%+v", code, env)
	}
	var actResp struct {
		Logs []struct {
			ID        string `json:"id"`
			UserID    string `json:"user_id"`
			UserEmail string `json:"user_email"`
			UserName  string `json:"user_name"`
			Action    string `json:"action"`
			IPAddress string `json:"ip_address"`
		} `json:"logs"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &actResp); err != nil {
		t.Fatal(err)
	}
	if actResp.Total != 2 || len(actResp.Logs) != 2 {
		t.Fatalf("expected 2 user_logout logs for aspirant1, got total=%d len=%d", actResp.Total, len(actResp.Logs))
	}
	if actResp.Logs[0].UserEmail != "aspirant1@example.com" || actResp.Logs[0].UserName != "Aspirant One" {
		t.Fatalf("expected enriched user_email and user_name, got %+v", actResp.Logs[0])
	}
}

func TestAuthHardening_PasswordsLoginParityJWTAndConcurrentRefreshReuse(t *testing.T) {
	srv, db, cfg := setupAuthActivityServer(t, false, "")

	// 1. >128-byte password rejected on Register and Login
	longPass := strings.Repeat("A", 129)
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "longpass@example.com",
		"password":  longPass,
		"full_name": "Long Pass",
	})
	if code != http.StatusBadRequest || env.Error == nil || env.Error.Code != "password_too_long" {
		t.Fatalf("expected 400 password_too_long on register, got code=%d env=%+v", code, env)
	}

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "longpass@example.com",
		"password": longPass,
	})
	if code != http.StatusBadRequest || env.Error == nil || env.Error.Code != "password_too_long" {
		t.Fatalf("expected 400 password_too_long on login, got code=%d env=%+v", code, env)
	}

	// 2. Duplicate registration returns 409 email_exists
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "dup@example.com",
		"password":  "ValidPass@2027",
		"full_name": "Dup User",
	})
	if code != http.StatusCreated {
		t.Fatalf("register dup user failed: %d", code)
	}
	var dupAuth struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &dupAuth)

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     "DUP@example.com",
		"password":  "ValidPass@2027",
		"full_name": "Dup User 2",
	})
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "email_exists" {
		t.Fatalf("expected 409 email_exists, got code=%d env=%+v", code, env)
	}

	// 3. Missing user & disabled user login parity (password verified BEFORE checking IsActive)
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "doesnotexist@example.com",
		"password": "SomePassword123!",
	})
	if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "invalid_credentials" {
		t.Fatalf("expected 401 invalid_credentials on missing user, got code=%d env=%+v", code, env)
	}

	// Disable user
	if err := db.Model(&models.User{}).Where("id = ?", dupAuth.User.ID).Update("is_active", false).Error; err != nil {
		t.Fatal(err)
	}
	// Disabled user + WRONG password -> 401 invalid_credentials (must not leak disabled status)
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "dup@example.com",
		"password": "WrongPassword!",
	})
	if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "invalid_credentials" {
		t.Fatalf("expected 401 invalid_credentials for disabled user with wrong password, got code=%d env=%+v", code, env)
	}
	// Disabled user + CORRECT password -> 403 account_disabled
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "dup@example.com",
		"password": "ValidPass@2027",
	})
	if code != http.StatusForbidden || env.Error == nil || env.Error.Code != "account_disabled" {
		t.Fatalf("expected 403 account_disabled for disabled user with right password, got code=%d env=%+v", code, env)
	}
	// Re-enable user for refresh tests
	if err := db.Model(&models.User{}).Where("id = ?", dupAuth.User.ID).Update("is_active", true).Error; err != nil {
		t.Fatal(err)
	}

	// 4. VerifyAccessToken rejects HS512 and wrong issuer
	authSvc := auth.NewService(db.DB, cfg)
	wrongAlgToken := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"uid": dupAuth.User.ID,
		"iss": "syllabusos",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	wrongAlgSigned, _ := wrongAlgToken.SignedString([]byte(cfg.JWTSecret))
	if _, err := authSvc.VerifyAccessToken(wrongAlgSigned); err == nil {
		t.Fatalf("expected VerifyAccessToken to reject HS512")
	}
	wrongIssToken := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"uid": dupAuth.User.ID,
		"iss": "other-issuer",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	wrongIssSigned, _ := wrongIssToken.SignedString([]byte(cfg.JWTSecret))
	if _, err := authSvc.VerifyAccessToken(wrongIssSigned); err == nil {
		t.Fatalf("expected VerifyAccessToken to reject wrong issuer")
	}

	// 5. Concurrent refresh reuse detection & family revocation persistence
	var tokens []models.RefreshToken
	if err := db.Where("user_id = ?", dupAuth.User.ID).Find(&tokens).Error; err != nil || len(tokens) != 1 {
		t.Fatalf("expected 1 refresh token, got len=%d err=%v", len(tokens), err)
	}
	familyID := tokens[0].FamilyID

	const workers = 6
	var wg sync.WaitGroup
	results := make(chan int, workers)
	var mu sync.Mutex
	var rotatedToken string

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
				"refresh_token": dupAuth.RefreshToken,
			})
			results <- code
			if code == http.StatusOK {
				var r struct {
					RefreshToken string `json:"refresh_token"`
				}
				_ = json.Unmarshal(env.Data, &r)
				mu.Lock()
				rotatedToken = r.RefreshToken
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(results)

	okCount := 0
	unauthCount := 0
	for c := range results {
		if c == http.StatusOK {
			okCount++
		} else if c == http.StatusUnauthorized {
			unauthCount++
		} else {
			t.Fatalf("unexpected concurrent refresh status: %d", c)
		}
	}
	if okCount != 1 || unauthCount != workers-1 {
		t.Fatalf("expected exactly 1 success and %d 401s, got ok=%d unauth=%d", workers-1, okCount, unauthCount)
	}

	// Because reuse occurred, ALL tokens in the family (including the newly issued one) must be revoked in DB!
	var unrevokedCount int64
	if err := db.Model(&models.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Count(&unrevokedCount).Error; err != nil {
		t.Fatal(err)
	}
	if unrevokedCount != 0 {
		t.Fatalf("expected 0 unrevoked tokens in family after reuse detection, got %d", unrevokedCount)
	}

	// Using the rotated token from the winning request must now also fail with 401 token_reuse_detected
	if rotatedToken != "" {
		code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
			"refresh_token": rotatedToken,
		})
		if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "token_reuse_detected" {
			t.Fatalf("expected 401 token_reuse_detected for rotated token after family revocation, got code=%d env=%+v", code, env)
		}
	}
}

func TestAdminHardening_ImportValidationAndUpsertChapterVersions(t *testing.T) {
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

	// 1. JSON import validation rejections (400)
	invalidJSONPayloads := [][]map[string]any{
		{{"prompt": "", "options": []string{"A", "B"}, "correct_indices": []int{0}}},
		{{"prompt": "Only 1 opt", "options": []string{"A"}, "correct_indices": []int{0}}},
		{{"prompt": "Out of range", "options": []string{"A", "B"}, "correct_indices": []int{2}}},
		{{"prompt": "Empty opt", "options": []string{"A", "  "}, "correct_indices": []int{0}}},
		{{"prompt": "No correct option", "options": []string{"A", "B"}, "correct_indices": []int{}}},
	}
	for i, payload := range invalidJSONPayloads {
		code, _ := doReq(t, srv, http.MethodPost, "/api/v1/admin/import/questions/json", tok, payload)
		if code != http.StatusBadRequest {
			t.Fatalf("case %d: expected 400 on invalid JSON question, got %d", i, code)
		}
	}

	// Valid JSON import with 6 options -> labels A..F
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/import/questions/json", tok, []map[string]any{
		{
			"topic_code":      "POL_FR",
			"prompt":          "Six-option validation check question?",
			"options":         []string{"Opt1", "Opt2", "Opt3", "Opt4", "Opt5", "Opt6"},
			"correct_indices": []int{5},
			"explanation":     "Option F is correct",
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 on 6-option JSON import, got %d (%+v)", code, env)
	}
	var q models.Question
	if err := db.Where("prompt = ?", "Six-option validation check question?").First(&q).Error; err != nil {
		t.Fatal(err)
	}
	var opts []models.QuestionOption
	if err := db.Where("question_id = ?", q.ID).Order("sort_order ASC").Find(&opts).Error; err != nil {
		t.Fatal(err)
	}
	if len(opts) != 6 || opts[5].OptionLabel != "F" || !opts[5].IsCorrect {
		t.Fatalf("expected 6 options labeled A..F with F correct, got %+v", opts)
	}

	// 2. CSV import validation rejections (400)
	invalidCSVs := []string{
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,Bad index,A,B,C,D,notanint,Exp\n",
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,Out of bounds,A,B,C,D,4,Exp\n",
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,,A,B,C,D,1,Exp\n",
		"topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,Missing opt,A,,C,D,1,Exp\n",
	}
	for i, csvBody := range invalidCSVs {
		resp, _ := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/admin/import/questions/csv", tok, map[string]string{
			"Content-Type": "text/csv",
		}, []byte(csvBody))
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("csv case %d: expected 400, got %d", i, resp.StatusCode)
		}
	}

	validCSV := "topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation\nPOL_FR,CSV valid prompt?,Alpha,Beta,Gamma,Delta,2,Gamma is right\n"
	resp, env := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/admin/import/questions/csv", tok, map[string]string{
		"Content-Type": "text/csv",
	}, []byte(validCSV))
	if resp.StatusCode != http.StatusCreated || !env.Success {
		t.Fatalf("valid CSV import failed: status=%d env=%+v", resp.StatusCode, env)
	}

	// 3. UpsertChapter: missing topic -> 404, existing topic -> ContentVersion increments 1, 2, ...
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": "nonexistent-topic-id",
		"slug":     "nonexistent-slug",
		"title":    "Nonexistent",
	})
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 for nonexistent topic_id, got %d", code)
	}

	// Create a new topic without an existing chapter
	newTopic := &models.SyllabusTopic{
		ID:        models.NewUUID(),
		SubjectID: "dummy-subj",
		Code:      "TEST_CH_TOPIC",
		Title:     "Test Chapter Topic",
	}
	// Find an existing subject ID to satisfy FK constraint
	var subj models.SyllabusSubject
	if err := db.First(&subj).Error; err != nil {
		t.Fatal(err)
	}
	newTopic.SubjectID = subj.ID
	if err := db.Create(newTopic).Error; err != nil {
		t.Fatal(err)
	}

	for expectedVer := 1; expectedVer <= 2; expectedVer++ {
		code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
			"topic_id":    newTopic.ID,
			"slug":        "test-chapter-slug",
			"title":       "Test Chapter v" + string(rune('0'+expectedVer)),
			"is_published": true,
		})
		if code != http.StatusOK {
			t.Fatalf("upsert chapter iter %d failed: %d (%+v)", expectedVer, code, env)
		}
	}

	var ch models.Chapter
	if err := db.Where("topic_id = ?", newTopic.ID).First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	var versions []models.ContentVersion
	if err := db.Where("entity_type = ? AND entity_id = ?", "chapter", ch.ID).Order("version_number ASC").Find(&versions).Error; err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].VersionNumber != 1 || versions[1].VersionNumber != 2 {
		t.Fatalf("expected ContentVersion numbers [1, 2], got %+v", versions)
	}

	// Colliding chapter slug on a different topic -> 409 chapter_slug_exists
	secondTopic := &models.SyllabusTopic{
		ID:        models.NewUUID(),
		SubjectID: subj.ID,
		Code:      "TEST_CH_TOPIC_2",
		Title:     "Test Chapter Topic 2",
	}
	if err := db.Create(secondTopic).Error; err != nil {
		t.Fatal(err)
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": secondTopic.ID,
		"slug":     "test-chapter-slug",
		"title":    "Colliding Slug Chapter",
	})
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "chapter_slug_exists" {
		t.Fatalf("expected 409 chapter_slug_exists on colliding slug create, got code=%d env=%+v", code, env)
	}

	// Create with unique slug, then update to collide -> 409 chapter_slug_exists
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": secondTopic.ID,
		"slug":     "test-chapter-slug-2",
		"title":    "Second Chapter",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 creating second chapter, got code=%d env=%+v", code, env)
	}
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/admin/chapters", tok, map[string]any{
		"topic_id": secondTopic.ID,
		"slug":     "test-chapter-slug",
		"title":    "Second Chapter Renamed To Collide",
	})
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != "chapter_slug_exists" {
		t.Fatalf("expected 409 chapter_slug_exists on colliding slug update, got code=%d env=%+v", code, env)
	}
}

func TestRouterSecurityHeadersTrustedProxiesAndOpenAPI(t *testing.T) {
	// 1. SecurityHeadersMiddleware + TrustedProxies (TrustProxy=false ignores X-Forwarded-For)
	srvUntrusted, dbUntrusted, _ := setupAuthActivityServer(t, false, "")
	regBody, _ := json.Marshal(map[string]string{
		"email":     "ipcheck@example.com",
		"password":  "StrongPass@2027",
		"full_name": "IP Check",
	})
	resp, _ := doReqWithHeaders(t, srvUntrusted, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"X-Forwarded-For": "203.0.113.99",
	}, regBody)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register failed: %d", resp.StatusCode)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("expected Referrer-Policy=strict-origin-when-cross-origin, got %q", got)
	}

	var logEntry models.AuditLog
	if err := dbUntrusted.Where("action = ?", "user_registered").Order("created_at DESC").First(&logEntry).Error; err != nil {
		t.Fatal(err)
	}
	if logEntry.IPAddress == "203.0.113.99" {
		t.Fatalf("expected X-Forwarded-For ignored when TrustProxy=false, got %q", logEntry.IPAddress)
	}

	// 2. OpenAPI spec includes new admin endpoints
	rawResp, err := http.Get(srvUntrusted.URL + "/api/v1/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusOK {
		t.Fatalf("openapi status=%d", rawResp.StatusCode)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.NewDecoder(rawResp.Body).Decode(&spec); err != nil {
		t.Fatal(err)
	}
	if _, ok := spec.Paths["/admin/users"]; !ok {
		t.Fatalf("expected /admin/users in OpenAPI paths")
	}
	if _, ok := spec.Paths["/admin/activity"]; !ok {
		t.Fatalf("expected /admin/activity in OpenAPI paths")
	}
}
