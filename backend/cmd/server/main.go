package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/app"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/database"
	"github.com/syllabusos/backend/internal/scheduler"
	"github.com/syllabusos/backend/seed"
)

func main() {
	migrateOnly := flag.Bool("migrate", false, "Run database migrations and exit")
	seedOnly := flag.Bool("seed", false, "Run idempotent seed script and exit")
	backupPath := flag.String("backup", "", "Create consistent SQLite backup at given path and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	logLevel := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel})))

	db, err := database.Connect(cfg)
	if err != nil {
		slog.Error("failed to connect database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if *backupPath != "" {
		if err := db.Backup(*backupPath); err != nil {
			slog.Error("backup failed", "error", err)
			os.Exit(1)
		}
		slog.Info("database backup created", "path", *backupPath)
		return
	}

	if err := db.Migrate(); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}
	if *migrateOnly {
		slog.Info("migrations complete")
		return
	}

	if *seedOnly || cfg.SeedOnStartup {
		if err := seed.Run(db.DB); err != nil {
			slog.Error("failed to seed database", "error", err)
			os.Exit(1)
		}
		if *seedOnly {
			return
		}
	}

	// Ensure upload & backup directories exist
	_ = os.MkdirAll(cfg.UploadDir, 0o750)
	_ = os.MkdirAll(filepath.Clean(cfg.BackupDir), 0o750)

	var aiProvider ai.Provider
	switch cfg.AIProvider {
	case "openai_compat", "openai", "gemini", "groq", "openrouter":
		baseURL := cfg.AIBaseURL
		if baseURL == "" && cfg.AIProvider == "gemini" {
			baseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
		}
		apiKey := cfg.AIAPIKey
		if apiKey == "" {
			apiKey = cfg.OllamaAPIKey
		}
		model := cfg.AIModel
		if model == "" {
			model = cfg.OllamaModel
		}
		aiProvider = ai.NewOpenAICompatProvider(cfg.AIProvider, baseURL, apiKey, model, cfg.OllamaTimeout, cfg.OllamaRetries, cfg.AIEnabled)
	default:
		op := ai.NewOllamaProvider(cfg.OllamaBaseURL, cfg.OllamaModel, cfg.OllamaTimeout, cfg.OllamaRetries, cfg.AIEnabled, cfg.OllamaNumGPU)
		op.SetAPIKey(cfg.OllamaAPIKey)
		aiProvider = op
	}
	aiSvc := ai.NewService(db.DB, aiProvider)
	handler := app.NewRouter(app.Dependencies{
		Config: cfg,
		DB:     db,
		AIProv: aiProvider,
		AISvc:  aiSvc,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.SchedulerEnabled {
		runner := scheduler.NewRunner(db.DB, aiSvc, cfg.SchedulerInterval, cfg.AIEvalInterval)
		go runner.Start(ctx)
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("SyllabusOS backend listening", "addr", cfg.Addr(), "env", cfg.AppEnv, "ai_enabled", cfg.AIEnabled)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down SyllabusOS backend gracefully")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown error", "error", err)
	}
}
