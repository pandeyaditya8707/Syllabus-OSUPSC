package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv       string
	Host         string
	Port         string
	LogLevel     string
	FrontendURL  string
	AllowedCORS  []string

	DatabaseDriver    string
	DatabaseURL       string
	DatabasePath      string
	SQLiteBusyTimeout int
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	DBConnMaxIdleTime time.Duration

	TrustProxy        bool
	TrustedProxyCIDRS string

	JWTSecret           string
	JWTAccessTTL        time.Duration
	JWTRefreshTTL       time.Duration

	AIEnabled     bool
	AIProvider    string
	AIBaseURL     string
	AIAPIKey      string
	AIModel       string
	OllamaBaseURL string
	OllamaAPIKey  string
	OllamaModel   string
	OllamaTimeout time.Duration
	OllamaRetries int
	OllamaNumGPU  *int

	UploadDir       string
	MaxUploadBytes  int64
	BackupDir       string

	SchedulerEnabled  bool
	SchedulerInterval time.Duration
	AIEvalInterval    time.Duration
	SeedOnStartup     bool
}

func Load() (*Config, error) {
	appEnv := getEnv("APP_ENV", "development")
	port := getEnv("PORT", "8080")
	host := getEnv("HOST", "0.0.0.0")
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")

	allowedCORS := []string{frontendURL}
	if extra := os.Getenv("CORS_ALLOWED_ORIGINS"); extra != "" {
		for _, o := range strings.Split(extra, ",") {
			trimmed := strings.TrimSpace(o)
			if trimmed != "" {
				allowedCORS = append(allowedCORS, trimmed)
			}
		}
	}

	jwtSecret := getEnv("JWT_SECRET", "")
	if jwtSecret == "" {
		if appEnv == "production" {
			return nil, fmt.Errorf("JWT_SECRET must be set in production")
		}
		jwtSecret = "dev-only-syllabusos-secret-key-change-in-prod"
	}

	accessTTLMin := getEnvInt("JWT_ACCESS_TTL_MINUTES", 30)
	refreshTTLHours := getEnvInt("JWT_REFRESH_TTL_HOURS", 168)
	ollamaTimeoutSec := getEnvInt("OLLAMA_TIMEOUT_SECONDS", 60)
	maxUploadMB := getEnvInt("MAX_UPLOAD_SIZE_MB", 10)
	schedIntervalMin := getEnvInt("SCHEDULER_INTERVAL_MINUTES", 15)
	aiEvalIntervalMin := getEnvInt("AI_EVAL_INTERVAL_MINUTES", 10)

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	dbDriver := strings.ToLower(strings.TrimSpace(os.Getenv("DATABASE_DRIVER")))
	if dbDriver == "" {
		lowerURL := strings.ToLower(dbURL)
		if strings.HasPrefix(lowerURL, "postgres://") || strings.HasPrefix(lowerURL, "postgresql://") {
			dbDriver = "postgres"
		} else {
			dbDriver = "sqlite"
		}
	}
	if dbDriver == "postgresql" {
		dbDriver = "postgres"
	}
	if dbDriver != "sqlite" && dbDriver != "postgres" {
		return nil, fmt.Errorf("unsupported DATABASE_DRIVER %q: must be sqlite or postgres", dbDriver)
	}
	if dbDriver == "postgres" && dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required when DATABASE_DRIVER=postgres")
	}

	defaultMaxOpen, defaultMaxIdle := 1, 1
	if dbDriver == "postgres" {
		defaultMaxOpen, defaultMaxIdle = 10, 2
	}
	dbMaxOpenConns := getEnvInt("DB_MAX_OPEN_CONNS", defaultMaxOpen)
	dbMaxIdleConns := getEnvInt("DB_MAX_IDLE_CONNS", defaultMaxIdle)
	dbConnMaxLifetimeMin := getEnvInt("DB_CONN_MAX_LIFETIME_MINUTES", 30)
	dbConnMaxIdleSec := getEnvInt("DB_CONN_MAX_IDLE_TIME_SECONDS", 120)

	cfg := &Config{
		AppEnv:             appEnv,
		Host:               host,
		Port:               port,
		LogLevel:           getEnv("LOG_LEVEL", "info"),
		FrontendURL:        frontendURL,
		AllowedCORS:        allowedCORS,
		DatabaseDriver:     dbDriver,
		DatabaseURL:        dbURL,
		DatabasePath:       getEnv("DATABASE_PATH", "./data/syllabusos.db"),
		SQLiteBusyTimeout:  getEnvInt("SQLITE_BUSY_TIMEOUT_MS", 5000),
		DBMaxOpenConns:     dbMaxOpenConns,
		DBMaxIdleConns:     dbMaxIdleConns,
		DBConnMaxLifetime:  time.Duration(dbConnMaxLifetimeMin) * time.Minute,
		DBConnMaxIdleTime:  time.Duration(dbConnMaxIdleSec) * time.Second,
		TrustProxy:         getEnvBool("TRUST_PROXY", false),
		TrustedProxyCIDRS:  strings.TrimSpace(getEnv("TRUSTED_PROXY_CIDRS", "")),
		JWTSecret:          jwtSecret,
		JWTAccessTTL:       time.Duration(accessTTLMin) * time.Minute,
		JWTRefreshTTL:      time.Duration(refreshTTLHours) * time.Hour,
		AIEnabled:          getEnvBool("AI_ENABLED", true),
		AIProvider:         strings.ToLower(strings.TrimSpace(getEnv("AI_PROVIDER", "ollama"))),
		AIBaseURL:          strings.TrimRight(getEnv("AI_BASE_URL", ""), "/"),
		AIAPIKey:           strings.TrimSpace(getEnv("AI_API_KEY", "")),
		AIModel:            strings.TrimSpace(getEnv("AI_MODEL", "")),
		OllamaBaseURL:      strings.TrimRight(getEnv("OLLAMA_BASE_URL", "http://localhost:11434"), "/"),
		OllamaAPIKey:       strings.TrimSpace(getEnv("OLLAMA_API_KEY", "")),
		OllamaModel:        getEnv("OLLAMA_MODEL", "gemma3:4b"),
		OllamaTimeout:      time.Duration(ollamaTimeoutSec) * time.Second,
		OllamaRetries:      getEnvInt("OLLAMA_MAX_RETRIES", 2),
		OllamaNumGPU:       getEnvIntPtr("OLLAMA_NUM_GPU"),
		UploadDir:          getEnv("UPLOAD_DIR", "./uploads"),
		MaxUploadBytes:     int64(maxUploadMB) * 1024 * 1024,
		BackupDir:          getEnv("BACKUP_DIR", "./backups"),
		SchedulerEnabled:   getEnvBool("SCHEDULER_ENABLED", true),
		SchedulerInterval:  time.Duration(schedIntervalMin) * time.Minute,
		AIEvalInterval:     time.Duration(aiEvalIntervalMin) * time.Minute,
		SeedOnStartup:      getEnvBool("SEED_ON_STARTUP", true),
	}
	return cfg, nil
}

func (c *Config) Addr() string {
	return fmt.Sprintf("%s:%s", c.Host, c.Port)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvIntPtr(key string) *int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return &parsed
		}
	}
	return nil
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}
