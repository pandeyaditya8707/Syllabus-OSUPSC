package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syllabusos/backend/internal/app"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/seed"
)

func assertSecurityHeaders(t *testing.T, resp *http.Response) {
	t.Helper()
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got == "" {
		t.Fatalf("expected non-empty Referrer-Policy header")
	}
}

func bootAcceptanceStackFromEnv(t *testing.T) (*httptest.Server, *database.DB, *config.Config) {
	t.Helper()
	t.Cleanup(func() { _ = middleware.ConfigureTrustedProxies(false, "") })

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect(%s) failed: %v", cfg.DatabaseDriver, err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Migrate(); err != nil {
		t.Fatalf("db.Migrate failed: %v", err)
	}
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	router := app.NewRouter(app.Dependencies{
		Config: cfg,
		DB:     db,
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, db, cfg
}

func TestAcceptance_ProductionConfigAndFailFast(t *testing.T) {
	// 1. Production Render + Neon env invariants via config.Load
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "prod-acceptance-jwt-secret-key-32-chars")
	t.Setenv("DATABASE_DRIVER", "")
	t.Setenv("DATABASE_URL", "postgres://user:pass@ep-cool-pooler.us-east-2.aws.neon.tech/neondb?sslmode=require")
	t.Setenv("SCHEDULER_ENABLED", "false")
	t.Setenv("SEED_ON_STARTUP", "false")
	t.Setenv("SCHEDULER_INTERVAL_MINUTES", "0")
	t.Setenv("AI_EVAL_INTERVAL_MINUTES", "0")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	t.Setenv("DB_CONN_MAX_IDLE_TIME_SECONDS", "120")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("production config.Load failed: %v", err)
	}
	if cfg.DatabaseDriver != "postgres" {
		t.Fatalf("expected auto-detected postgres driver, got %q", cfg.DatabaseDriver)
	}
	if cfg.SchedulerEnabled || cfg.SeedOnStartup {
		t.Fatalf("expected SchedulerEnabled=false and SeedOnStartup=false, got sched=%v seed=%v", cfg.SchedulerEnabled, cfg.SeedOnStartup)
	}
	if cfg.SchedulerInterval != 0 || cfg.AIEvalInterval != 0 {
		t.Fatalf("expected 0 scheduler/eval intervals, got %v / %v", cfg.SchedulerInterval, cfg.AIEvalInterval)
	}
	if !cfg.TrustProxy {
		t.Fatalf("expected TrustProxy=true")
	}
	if cfg.DBConnMaxIdleTime != 120*time.Second || cfg.DBConnMaxIdleTime >= 5*time.Minute {
		t.Fatalf("expected DBConnMaxIdleTime=120s (< 5m Neon auto-suspend), got %v", cfg.DBConnMaxIdleTime)
	}

	// 2. Fail-fast invariants
	t.Setenv("DATABASE_DRIVER", "postgres")
	t.Setenv("DATABASE_URL", "")
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected config.Load error when DATABASE_DRIVER=postgres and DATABASE_URL is empty")
	}

	t.Setenv("DATABASE_DRIVER", "postgresql")
	t.Setenv("DATABASE_URL", "postgresql://user:pass@localhost:5432/syllabusos")
	t.Setenv("JWT_SECRET", "")
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected config.Load error when APP_ENV=production and JWT_SECRET is empty")
	}
}

func TestAcceptance_CrossMilestoneUserLifecycleAdminAndSecurity(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("JWT_SECRET", "e2e-acceptance-jwt-secret-key-32-chars")
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DATABASE_PATH", filepath.Join(tmpDir, "acceptance.db"))
	t.Setenv("SCHEDULER_ENABLED", "false")
	t.Setenv("SEED_ON_STARTUP", "false")
	t.Setenv("SCHEDULER_INTERVAL_MINUTES", "0")
	t.Setenv("AI_EVAL_INTERVAL_MINUTES", "0")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	t.Setenv("DB_CONN_MAX_IDLE_TIME_SECONDS", "120")
	t.Setenv("UPLOAD_DIR", filepath.Join(tmpDir, "uploads"))
	t.Setenv("BACKUP_DIR", filepath.Join(tmpDir, "backups"))

	srv, _, _ := bootAcceptanceStackFromEnv(t)

	// Health & readiness + security headers
	resp, env := doReqWithHeaders(t, srv, http.MethodGet, "/health", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("/health failed: status=%d env=%+v", resp.StatusCode, env)
	}
	assertSecurityHeaders(t, resp)

	resp, env = doReqWithHeaders(t, srv, http.MethodGet, "/ready", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("/ready failed: status=%d env=%+v", resp.StatusCode, env)
	}
	assertSecurityHeaders(t, resp)

	email := "e2e_aspirant_" + models.NewUUID()[:8] + "@example.com"
	password := "AcceptPass@2027"

	// 1. Register with X-Forwarded-For (TRUST_PROXY=true)
	regBody, _ := json.Marshal(map[string]string{
		"email":     email,
		"password":  password,
		"full_name": "E2E Acceptance Aspirant",
	})
	resp, env = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"X-Forwarded-For": "203.0.113.77, 10.0.0.5",
	}, regBody)
	if resp.StatusCode != http.StatusCreated || !env.Success {
		t.Fatalf("register failed: status=%d env=%+v", resp.StatusCode, env)
	}
	assertSecurityHeaders(t, resp)

	var regAuth struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	if err := json.Unmarshal(env.Data, &regAuth); err != nil {
		t.Fatal(err)
	}
	if regAuth.User == nil || regAuth.User.LastLoginAt == nil {
		t.Fatalf("expected LastLoginAt set on register")
	}

	// 2. Login -> updates LastLoginAt and emits user_login
	time.Sleep(15 * time.Millisecond)
	loginBody, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	resp, env = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "198.51.100.88",
	}, loginBody)
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("login failed: status=%d env=%+v", resp.StatusCode, env)
	}
	var loginAuth struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &loginAuth)
	if loginAuth.User == nil || loginAuth.User.LastLoginAt == nil {
		t.Fatalf("expected LastLoginAt set on login")
	}
	if loginAuth.User.LastLoginAt.Before(*regAuth.User.LastLoginAt) {
		t.Fatalf("expected login LastLoginAt (%v) >= register LastLoginAt (%v)", loginAuth.User.LastLoginAt, regAuth.User.LastLoginAt)
	}

	// 3. Logout -> revokes refresh token and records user_logout
	logoutBody, _ := json.Marshal(map[string]string{
		"refresh_token": loginAuth.RefreshToken,
	})
	resp, _ = doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/logout", loginAuth.AccessToken, map[string]string{
		"X-Forwarded-For": "198.51.100.88",
	}, logoutBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout failed: status=%d", resp.StatusCode)
	}

	// 4. Refresh rotation + reuse detection revoking entire token family outside rolled-back tx
	// Rotate regAuth's refresh token once -> yields rotatedTok
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": regAuth.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("initial refresh failed: %d (%+v)", code, env)
	}
	var rotated struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(env.Data, &rotated)
	if rotated.RefreshToken == "" || rotated.RefreshToken == regAuth.RefreshToken {
		t.Fatalf("expected new rotated refresh token")
	}

	// Replay old refresh token -> triggers reuse detection + revokes family outside tx
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": regAuth.RefreshToken,
	})
	if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "token_reuse_detected" {
		t.Fatalf("expected 401 token_reuse_detected on replay, got code=%d env=%+v", code, env)
	}

	// The previously valid rotated token in the same family must now also be revoked
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": rotated.RefreshToken,
	})
	if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "token_reuse_detected" {
		t.Fatalf("expected 401 token_reuse_detected for rotated sibling after family revocation, got code=%d env=%+v", code, env)
	}

	// 5. Non-admin gets 403 on admin endpoints
	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/users", loginAuth.AccessToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on /admin/users, got %d", code)
	}
	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity", loginAuth.AccessToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on /admin/activity, got %d", code)
	}

	// 6. Admin visibility via GET /api/v1/admin/users and GET /api/v1/admin/activity
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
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

	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/users?search="+email, adminAuth.AccessToken, nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("GET /admin/users failed: code=%d env=%+v", code, env)
	}
	if strings.Contains(string(env.Data), "password_hash") {
		t.Fatalf("password_hash leaked in /admin/users response")
	}

	var usersOut struct {
		Users []struct {
			ID           string     `json:"id"`
			Email        string     `json:"email"`
			LoginCount   int64      `json:"login_count"`
			LastLoginAt  *time.Time `json:"last_login_at"`
			LastLogoutAt *time.Time `json:"last_logout_at"`
		} `json:"users"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &usersOut); err != nil {
		t.Fatal(err)
	}
	if usersOut.Total != 1 || len(usersOut.Users) != 1 {
		t.Fatalf("expected 1 user matching %s, got total=%d len=%d", email, usersOut.Total, len(usersOut.Users))
	}
	u := usersOut.Users[0]
	if u.LoginCount != 1 || u.LastLoginAt == nil || u.LastLogoutAt == nil {
		t.Fatalf("expected login_count=1 and non-nil last_login_at & last_logout_at, got %+v", u)
	}

	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity?user_id="+regAuth.User.ID, adminAuth.AccessToken, nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("GET /admin/activity failed: code=%d env=%+v", code, env)
	}
	var actOut struct {
		Logs []struct {
			Action    string `json:"action"`
			IPAddress string `json:"ip_address"`
		} `json:"logs"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &actOut); err != nil {
		t.Fatal(err)
	}
	seenActions := map[string]string{}
	for _, l := range actOut.Logs {
		seenActions[l.Action] = l.IPAddress
	}
	if seenActions["user_registered"] != "203.0.113.77" {
		t.Fatalf("expected user_registered IP 203.0.113.77, got %q (logs=%+v)", seenActions["user_registered"], actOut.Logs)
	}
	if seenActions["user_login"] != "198.51.100.88" {
		t.Fatalf("expected user_login IP 198.51.100.88, got %q", seenActions["user_login"])
	}
	if seenActions["user_logout"] != "198.51.100.88" {
		t.Fatalf("expected user_logout IP 198.51.100.88, got %q", seenActions["user_logout"])
	}
}

func TestAcceptance_TrustedProxyCIDRAttribution(t *testing.T) {
	cases := []struct {
		name       string
		trustProxy bool
		cidrs      string
		xff        string
		wantXFF    bool
	}{
		{name: "untrusted_ignores_xff", trustProxy: false, cidrs: "", xff: "203.0.113.40", wantXFF: false},
		{name: "non_matching_cidr_ignores_xff", trustProxy: false, cidrs: "10.0.0.0/8", xff: "203.0.113.41", wantXFF: false},
		{name: "matching_loopback_cidr_honors_xff", trustProxy: false, cidrs: "127.0.0.0/8", xff: "203.0.113.42", wantXFF: true},
		{name: "trust_proxy_true_honors_xff", trustProxy: true, cidrs: "", xff: "203.0.113.43", wantXFF: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			t.Setenv("APP_ENV", "test")
			t.Setenv("LOG_LEVEL", "error")
			t.Setenv("JWT_SECRET", "cidr-acceptance-jwt-secret-key-32-chars")
			t.Setenv("DATABASE_DRIVER", "sqlite")
			t.Setenv("DATABASE_URL", "")
			t.Setenv("DATABASE_PATH", filepath.Join(tmpDir, "proxy.db"))
			t.Setenv("TRUST_PROXY", map[bool]string{true: "true", false: "false"}[tc.trustProxy])
			t.Setenv("TRUSTED_PROXY_CIDRS", tc.cidrs)
			t.Setenv("UPLOAD_DIR", filepath.Join(tmpDir, "uploads"))
			t.Setenv("BACKUP_DIR", filepath.Join(tmpDir, "backups"))

			srv, db, _ := bootAcceptanceStackFromEnv(t)
			regBody, _ := json.Marshal(map[string]string{
				"email":     "proxy_" + tc.name + "@example.com",
				"password":  "ProxyPass@2027",
				"full_name": "Proxy Check",
			})
			resp, _ := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
				"X-Forwarded-For": tc.xff,
			}, regBody)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("register failed: %d", resp.StatusCode)
			}
			assertSecurityHeaders(t, resp)

			var logEntry models.AuditLog
			if err := db.Where("action = ?", "user_registered").Order("created_at DESC").First(&logEntry).Error; err != nil {
				t.Fatal(err)
			}
			if tc.wantXFF && logEntry.IPAddress != tc.xff {
				t.Fatalf("expected audit IP %q, got %q", tc.xff, logEntry.IPAddress)
			}
			if !tc.wantXFF && logEntry.IPAddress == tc.xff {
				t.Fatalf("expected X-Forwarded-For %q to be ignored, but got it in audit log", tc.xff)
			}
		})
	}
}

func TestAcceptance_PostgresBlackBoxE2E(t *testing.T) {
	pgURL := strings.TrimSpace(os.Getenv("TEST_POSTGRES_URL"))
	if pgURL == "" {
		t.Skip("TEST_POSTGRES_URL not set; skipping Postgres black-box acceptance test")
	}

	tmpDir := t.TempDir()
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("JWT_SECRET", "pg-e2e-acceptance-jwt-secret-key-32-chars")
	t.Setenv("DATABASE_DRIVER", "")
	t.Setenv("DATABASE_URL", pgURL)
	t.Setenv("SCHEDULER_ENABLED", "false")
	t.Setenv("SEED_ON_STARTUP", "false")
	t.Setenv("SCHEDULER_INTERVAL_MINUTES", "0")
	t.Setenv("AI_EVAL_INTERVAL_MINUTES", "0")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	t.Setenv("DB_CONN_MAX_IDLE_TIME_SECONDS", "120")
	t.Setenv("UPLOAD_DIR", filepath.Join(tmpDir, "uploads"))
	t.Setenv("BACKUP_DIR", filepath.Join(tmpDir, "backups"))

	srv, _, cfg := bootAcceptanceStackFromEnv(t)
	if cfg.DatabaseDriver != "postgres" {
		t.Fatalf("expected auto-detected postgres driver, got %q", cfg.DatabaseDriver)
	}

	email := "pg_e2e_" + models.NewUUID()[:8] + "@example.com"
	password := "PgAccept@2027"
	regBody, _ := json.Marshal(map[string]string{
		"email":     email,
		"password":  password,
		"full_name": "PG E2E Aspirant",
	})
	resp, env := doReqWithHeaders(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"X-Forwarded-For": "203.0.113.90",
	}, regBody)
	if resp.StatusCode != http.StatusCreated || !env.Success {
		t.Fatalf("postgres register failed: status=%d env=%+v", resp.StatusCode, env)
	}
	assertSecurityHeaders(t, resp)

	var regAuth struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &regAuth)

	// Rotate & trigger reuse detection on Postgres
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": regAuth.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("postgres refresh failed: %d", code)
	}
	var rotated struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(env.Data, &rotated)

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": regAuth.RefreshToken,
	})
	if code != http.StatusUnauthorized || env.Error == nil || env.Error.Code != "token_reuse_detected" {
		t.Fatalf("expected token_reuse_detected on postgres replay, got code=%d env=%+v", code, env)
	}
	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refresh_token": rotated.RefreshToken,
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected rotated sibling token revoked on postgres, got %d", code)
	}

	// Admin check on Postgres
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "admin@syllabusos.in",
		"password": "Admin@2027",
	})
	if code != http.StatusOK {
		t.Fatalf("postgres admin login failed: %d", code)
	}
	var adminAuth struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &adminAuth)

	code, env = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity?user_id="+regAuth.User.ID, adminAuth.AccessToken, nil)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("postgres /admin/activity failed: %d", code)
	}
	if !strings.Contains(string(env.Data), `"user_registered"`) || !strings.Contains(string(env.Data), `"203.0.113.90"`) {
		t.Fatalf("expected user_registered with XFF IP in postgres /admin/activity, got %s", string(env.Data))
	}
}
