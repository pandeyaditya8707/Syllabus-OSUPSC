package tests

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/syllabusos/backend/internal/app"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/scheduler"
	"github.com/syllabusos/backend/migrations"
	"github.com/syllabusos/backend/seed"
)

func TestConfigDualDriverAndNeonIdleDefaults(t *testing.T) {
	// Default: no DATABASE_DRIVER and no DATABASE_URL -> sqlite
	t.Setenv("DATABASE_DRIVER", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SCHEDULER_INTERVAL_MINUTES", "")
	t.Setenv("AI_EVAL_INTERVAL_MINUTES", "")
	t.Setenv("DB_CONN_MAX_IDLE_TIME_SECONDS", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("default config.Load failed: %v", err)
	}
	if cfg.DatabaseDriver != "sqlite" {
		t.Fatalf("expected default driver sqlite, got %q", cfg.DatabaseDriver)
	}
	if cfg.DBConnMaxIdleTime != 120*time.Second || cfg.DBConnMaxIdleTime >= 5*time.Minute {
		t.Fatalf("expected DBConnMaxIdleTime=120s (<5m), got %v", cfg.DBConnMaxIdleTime)
	}
	if cfg.SchedulerInterval != 15*time.Minute || cfg.AIEvalInterval != 10*time.Minute {
		t.Fatalf("expected default scheduler intervals 15m/10m, got %v/%v", cfg.SchedulerInterval, cfg.AIEvalInterval)
	}

	// Auto-detect postgres from postgres:// and postgresql://
	for _, url := range []string{
		"postgres://user:pass@ep-cool-host.us-east-2.aws.neon.tech/neondb?sslmode=require",
		"POSTGRESQL://user:pass@localhost:5432/syllabusos",
	} {
		t.Setenv("DATABASE_DRIVER", "")
		t.Setenv("DATABASE_URL", url)
		cfg, err = config.Load()
		if err != nil {
			t.Fatalf("auto-detect config.Load(%q) failed: %v", url, err)
		}
		if cfg.DatabaseDriver != "postgres" {
			t.Fatalf("expected auto-detected driver postgres for %q, got %q", url, cfg.DatabaseDriver)
		}
		if cfg.DBMaxOpenConns != 10 || cfg.DBMaxIdleConns != 2 {
			t.Fatalf("expected postgres pool defaults 10/2, got %d/%d", cfg.DBMaxOpenConns, cfg.DBMaxIdleConns)
		}
	}

	// Normalize DATABASE_DRIVER=postgresql -> postgres
	t.Setenv("DATABASE_DRIVER", "PostgreSQL")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/syllabusos")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("normalized postgresql config.Load failed: %v", err)
	}
	if cfg.DatabaseDriver != "postgres" {
		t.Fatalf("expected normalized driver postgres, got %q", cfg.DatabaseDriver)
	}

	// Zero / negative scheduler intervals must be preserved (not overwritten to 15/10)
	t.Setenv("SCHEDULER_INTERVAL_MINUTES", "0")
	t.Setenv("AI_EVAL_INTERVAL_MINUTES", "-1")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,172.16.0.0/12")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("zero-interval config.Load failed: %v", err)
	}
	if cfg.SchedulerInterval != 0 {
		t.Fatalf("expected SchedulerInterval=0, got %v", cfg.SchedulerInterval)
	}
	if cfg.AIEvalInterval >= 0 {
		t.Fatalf("expected negative AIEvalInterval preserved, got %v", cfg.AIEvalInterval)
	}
	if !cfg.TrustProxy || cfg.TrustedProxyCIDRS != "10.0.0.0/8,172.16.0.0/12" {
		t.Fatalf("unexpected proxy settings: trust=%v cidrs=%q", cfg.TrustProxy, cfg.TrustedProxyCIDRS)
	}

	// Fail fast: postgres driver with empty DATABASE_URL
	t.Setenv("DATABASE_DRIVER", "postgres")
	t.Setenv("DATABASE_URL", "   ")
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected config.Load error when DATABASE_DRIVER=postgres and DATABASE_URL is empty")
	}

	// Fail fast: unsupported driver
	t.Setenv("DATABASE_DRIVER", "mysql")
	t.Setenv("DATABASE_URL", "mysql://localhost/db")
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected config.Load error for unsupported driver mysql")
	}
}

func TestDatabaseConnectValidationAndSQLiteBackup(t *testing.T) {
	if _, err := database.Connect(&config.Config{DatabaseDriver: "mysql"}); err == nil {
		t.Fatalf("expected database.Connect to reject unsupported driver")
	}
	if _, err := database.Connect(&config.Config{DatabaseDriver: "postgres", DatabaseURL: ""}); err == nil {
		t.Fatalf("expected database.Connect to fail fast on empty DATABASE_URL")
	}

	// Backup should reject non-sqlite driver
	nonSQLite := &database.DB{Driver: "postgres"}
	if err := nonSQLite.Backup(filepath.Join(t.TempDir(), "out.db")); err == nil {
		t.Fatalf("expected Backup to reject postgres driver")
	}

	// SQLite Migrate() idempotency
	tmpDir := t.TempDir()
	db, err := database.Connect(&config.Config{
		AppEnv:            "test",
		LogLevel:          "error",
		DatabaseDriver:    "sqlite",
		DatabasePath:      filepath.Join(tmpDir, "migrate_idempotent.db"),
		SQLiteBusyTimeout: 5000,
	})
	if err != nil {
		t.Fatalf("sqlite connect failed: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(); err != nil {
		t.Fatalf("first migrate failed: %v", err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatalf("second (idempotent) migrate failed: %v", err)
	}
	var migCount int64
	if err := db.Raw("SELECT COUNT(*) FROM schema_migrations").Scan(&migCount).Error; err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if migCount != 2 {
		t.Fatalf("expected 2 applied migrations, got %d", migCount)
	}
}

func TestMigrationParityAndPostgresDDL(t *testing.T) {
	sqliteEntries, err := fs.ReadDir(migrations.FS, "sqlite")
	if err != nil {
		t.Fatalf("read sqlite migrations: %v", err)
	}
	pgEntries, err := fs.ReadDir(migrations.FS, "postgres")
	if err != nil {
		t.Fatalf("read postgres migrations: %v", err)
	}

	collectSQL := func(entries []fs.DirEntry) []string {
		var out []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
				out = append(out, e.Name())
			}
		}
		sort.Strings(out)
		return out
	}

	sqliteFiles := collectSQL(sqliteEntries)
	pgFiles := collectSQL(pgEntries)
	if len(sqliteFiles) == 0 {
		t.Fatalf("expected embedded sqlite migration files")
	}
	if len(sqliteFiles) != len(pgFiles) {
		t.Fatalf("migration count mismatch: sqlite=%v postgres=%v", sqliteFiles, pgFiles)
	}
	for i := range sqliteFiles {
		if sqliteFiles[i] != pgFiles[i] {
			t.Fatalf("migration filename mismatch at %d: sqlite=%q postgres=%q", i, sqliteFiles[i], pgFiles[i])
		}
	}

	reDatetime := regexp.MustCompile(`\bDATETIME\b`)
	reReal := regexp.MustCompile(`\bREAL\b`)
	reSchemaMig := regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(IF\s+NOT\s+EXISTS\s+)?schema_migrations\b`)
	reBoolAsInt := regexp.MustCompile(`\b(is_active|onboarding_completed|is_current|is_qualifying|is_optional|is_published|is_official|is_weak|is_personal|ai_used|needs_another_revision|is_pyq|is_correct|is_attempted|is_bookmarked|is_public|is_pinned|is_read|profile_updated)\s+INTEGER\b`)

	for _, name := range pgFiles {
		raw, err := fs.ReadFile(migrations.FS, "postgres/"+name)
		if err != nil {
			t.Fatalf("read postgres/%s: %v", name, err)
		}
		sqlText := string(raw)
		if reDatetime.MatchString(sqlText) {
			t.Fatalf("postgres/%s must not contain DATETIME", name)
		}
		if reReal.MatchString(sqlText) {
			t.Fatalf("postgres/%s must not contain REAL", name)
		}
		if reSchemaMig.MatchString(sqlText) {
			t.Fatalf("postgres/%s must not redundantly create schema_migrations", name)
		}
		if m := reBoolAsInt.FindString(sqlText); m != "" {
			t.Fatalf("postgres/%s contains INTEGER boolean column %q; must be BOOLEAN", name, m)
		}
	}
}

func TestModelAfterFindDateNormalization(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	goal := &models.ExamGoal{
		TargetExamDate: "2027-05-23T00:00:00Z",
		PrelimsDate:    strPtr("2027-05-23T00:00:00Z"),
		MainsDate:      strPtr("2027-09-17T00:00:00+05:30"),
	}
	if err := goal.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if goal.TargetExamDate != "2027-05-23" || *goal.PrelimsDate != "2027-05-23" || *goal.MainsDate != "2027-09-17" {
		t.Fatalf("ExamGoal normalization failed: %+v", goal)
	}

	plan := &models.StudyPlan{
		StartDate: "2027-01-01T00:00:00Z",
		EndDate:   "2027-05-23T00:00:00Z",
	}
	if err := plan.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if plan.StartDate != "2027-01-01" || plan.EndDate != "2027-05-23" {
		t.Fatalf("StudyPlan normalization failed: %+v", plan)
	}

	task := &models.PlanTask{ScheduledDate: "2027-01-05T00:00:00Z"}
	if err := task.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if task.ScheduledDate != "2027-01-05" {
		t.Fatalf("PlanTask normalization failed: %s", task.ScheduledDate)
	}

	rev := &models.RevisionSchedule{
		OriginalStudyDate:   "2027-01-01T00:00:00Z",
		ScheduledDate:       "2027-01-02T00:00:00Z",
		ActualRevisionDate:  strPtr("2027-01-02T00:00:00Z"),
		NextRecommendedDate: strPtr("2027-01-09T00:00:00Z"),
	}
	if err := rev.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if rev.OriginalStudyDate != "2027-01-01" || rev.ScheduledDate != "2027-01-02" || *rev.ActualRevisionDate != "2027-01-02" || *rev.NextRecommendedDate != "2027-01-09" {
		t.Fatalf("RevisionSchedule normalization failed: %+v", rev)
	}

	streak := &models.UserStreak{LastActiveDate: strPtr("2027-01-03T00:00:00Z")}
	if err := streak.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if *streak.LastActiveDate != "2027-01-03" {
		t.Fatalf("UserStreak normalization failed: %s", *streak.LastActiveDate)
	}

	jobRun := &models.SchedulerJobRun{RunDate: "2027-01-04T00:00:00Z"}
	if err := jobRun.AfterFind(nil); err != nil {
		t.Fatal(err)
	}
	if jobRun.RunDate != "2027-01-04" {
		t.Fatalf("SchedulerJobRun normalization failed: %s", jobRun.RunDate)
	}

	// Verify GORM triggers AfterFind on DB query
	tmpDir := t.TempDir()
	db, err := database.Connect(&config.Config{
		AppEnv:            "test",
		LogLevel:          "error",
		DatabaseDriver:    "sqlite",
		DatabasePath:      filepath.Join(tmpDir, "afterfind.db"),
		SQLiteBusyTimeout: 5000,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SchedulerJobRun{
		ID:      models.NewUUID(),
		JobName: "norm_test",
		RunDate: "2027-02-10T00:00:00Z",
		Status:  "completed",
	}).Error; err != nil {
		t.Fatal(err)
	}
	var fetched models.SchedulerJobRun
	if err := db.Where("job_name = ?", "norm_test").First(&fetched).Error; err != nil {
		t.Fatal(err)
	}
	if fetched.RunDate != "2027-02-10" {
		t.Fatalf("expected DB-fetched RunDate normalized to 2027-02-10, got %q", fetched.RunDate)
	}
}

func TestSchedulerIdleSafetyZeroIntervals(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Connect(&config.Config{
		AppEnv:            "test",
		LogLevel:          "error",
		DatabaseDriver:    "sqlite",
		DatabasePath:      filepath.Join(tmpDir, "sched_idle.db"),
		SQLiteBusyTimeout: 5000,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}

	// Both intervals == 0: Start must return immediately without panic and without touching DB
	runner := scheduler.NewRunner(db.DB, nil, 0, 0)
	done := make(chan struct{})
	go func() {
		runner.Start(context.Background())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected scheduler.Start(0, 0) to return immediately")
	}

	var runCount int64
	if err := db.Model(&models.SchedulerJobRun{}).Count(&runCount).Error; err != nil {
		t.Fatal(err)
	}
	if runCount != 0 {
		t.Fatalf("expected zero DB wakeups/job runs when intervals <= 0, got %d", runCount)
	}

	// Maintenance disabled (interval == 0), AI interval active -> no panic, no maintenance job run
	runnerAIOnly := scheduler.NewRunner(db.DB, nil, 0, 20*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	runnerAIOnly.Start(ctx)

	if err := db.Model(&models.SchedulerJobRun{}).Count(&runCount).Error; err != nil {
		t.Fatal(err)
	}
	if runCount != 0 {
		t.Fatalf("expected zero maintenance job runs when interval == 0, got %d", runCount)
	}
}

func TestPostgresLiveMigrationSeedAndAuthFlow(t *testing.T) {
	pgURL := strings.TrimSpace(os.Getenv("TEST_POSTGRES_URL"))
	if pgURL == "" {
		t.Skip("TEST_POSTGRES_URL not set; skipping live Postgres verification")
	}

	cfg := &config.Config{
		AppEnv:            "test",
		Host:              "127.0.0.1",
		Port:              "0",
		LogLevel:          "error",
		FrontendURL:       "http://localhost:3000",
		AllowedCORS:       []string{"http://localhost:3000"},
		DatabaseDriver:    "postgres",
		DatabaseURL:       pgURL,
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    2,
		DBConnMaxLifetime: 10 * time.Minute,
		DBConnMaxIdleTime: 120 * time.Second,
		JWTSecret:         "test-jwt-secret-key-at-least-32-chars",
		JWTAccessTTL:      15 * time.Minute,
		JWTRefreshTTL:     24 * time.Hour,
		UploadDir:         t.TempDir(),
		MaxUploadBytes:    10 << 20,
		BackupDir:         t.TempDir(),
	}

	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("postgres connect failed: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(); err != nil {
		t.Fatalf("postgres migrate 1 failed: %v", err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatalf("postgres migrate 2 (idempotent) failed: %v", err)
	}
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("postgres seed 1 failed: %v", err)
	}
	if err := seed.Run(db.DB); err != nil {
		t.Fatalf("postgres seed 2 (idempotent) failed: %v", err)
	}
	if err := db.Backup(filepath.Join(cfg.BackupDir, "pg.db")); err == nil {
		t.Fatalf("expected Backup() to return error on postgres")
	}

	router := app.NewRouter(app.Dependencies{
		Config: cfg,
		DB:     db,
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	email := "pgtest_" + models.NewUUID()[:8] + "@syllabusos.in"
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     email,
		"password":  "PgTestPass@2027",
		"full_name": "PG Test Aspirant",
	})
	if code != http.StatusCreated || !env.Success {
		t.Fatalf("postgres register failed: code=%d env=%+v", code, env)
	}

	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    email,
		"password": "PgTestPass@2027",
	})
	if code != http.StatusOK || !env.Success {
		t.Fatalf("postgres login failed: code=%d env=%+v", code, env)
	}
	var loginRes struct {
		AccessToken  string       `json:"access_token"`
		RefreshToken string       `json:"refresh_token"`
		User         *models.User `json:"user"`
	}
	_ = json.Unmarshal(env.Data, &loginRes)
	if loginRes.User == nil || loginRes.User.LastLoginAt == nil {
		t.Fatalf("expected LastLoginAt set on postgres login")
	}

	code, _ = doReq(t, srv, http.MethodPost, "/api/v1/auth/logout", loginRes.AccessToken, map[string]string{
		"refresh_token": loginRes.RefreshToken,
	})
	if code != http.StatusOK {
		t.Fatalf("postgres logout failed: code=%d", code)
	}

	// Admin login & admin endpoints check
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "admin@syllabusos.in",
		"password": "Admin@2027",
	})
	if code != http.StatusOK {
		t.Fatalf("postgres admin login failed: code=%d", code)
	}
	var adminRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &adminRes)

	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/users", adminRes.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("postgres admin users endpoint failed: code=%d", code)
	}
	code, _ = doReq(t, srv, http.MethodGet, "/api/v1/admin/activity", adminRes.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("postgres admin activity endpoint failed: code=%d", code)
	}
}
