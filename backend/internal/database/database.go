package database

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/migrations"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type DB struct {
	*gorm.DB
	Driver string
	Path   string
}

func Connect(cfg *config.Config) (*DB, error) {
	if cfg == nil {
		return nil, fmt.Errorf("database config must not be nil")
	}
	if cfg.DatabaseDriver != "sqlite" && cfg.DatabaseDriver != "postgres" {
		return nil, fmt.Errorf("unsupported database driver %q: must be sqlite or postgres", cfg.DatabaseDriver)
	}

	gormLogLevel := logger.Warn
	if cfg.LogLevel == "debug" {
		gormLogLevel = logger.Info
	}

	nowUTC := func() time.Time {
		return time.Now().UTC()
	}

	if cfg.DatabaseDriver == "postgres" {
		if strings.TrimSpace(cfg.DatabaseURL) == "" {
			return nil, fmt.Errorf("DATABASE_URL is required when DATABASE_DRIVER=postgres")
		}

		gdb, err := gorm.Open(postgres.New(postgres.Config{
			DSN:                  cfg.DatabaseURL,
			PreferSimpleProtocol: true,
		}), &gorm.Config{
			Logger:      logger.Default.LogMode(gormLogLevel),
			PrepareStmt: false,
			NowFunc:     nowUTC,
		})
		if err != nil {
			return nil, fmt.Errorf("open postgres database: %w", err)
		}

		sqlDB, err := gdb.DB()
		if err != nil {
			return nil, fmt.Errorf("get underlying sql.DB: %w", err)
		}

		maxOpen := cfg.DBMaxOpenConns
		if maxOpen <= 0 {
			maxOpen = 10
		}
		maxIdle := cfg.DBMaxIdleConns
		if maxIdle <= 0 {
			maxIdle = 2
		}
		connMaxLifetime := cfg.DBConnMaxLifetime
		if connMaxLifetime <= 0 {
			connMaxLifetime = 30 * time.Minute
		}
		connMaxIdleTime := cfg.DBConnMaxIdleTime
		if connMaxIdleTime <= 0 {
			connMaxIdleTime = 120 * time.Second
		}

		sqlDB.SetMaxOpenConns(maxOpen)
		sqlDB.SetMaxIdleConns(maxIdle)
		sqlDB.SetConnMaxLifetime(connMaxLifetime)
		sqlDB.SetConnMaxIdleTime(connMaxIdleTime)

		return &DB{
			DB:     gdb,
			Driver: cfg.DatabaseDriver,
		}, nil
	}

	if cfg.DatabasePath != ":memory:" {
		dir := filepath.Dir(cfg.DatabasePath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	dsn := fmt.Sprintf("%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(%d)&_pragma=synchronous(NORMAL)",
		cfg.DatabasePath, cfg.SQLiteBusyTimeout)

	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:  logger.Default.LogMode(gormLogLevel),
		NowFunc: nowUTC,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}

	// SQLite handles concurrent reads well with WAL, while keeping writes serialized.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)

	// Explicitly enforce pragmas on the active connection.
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		fmt.Sprintf("PRAGMA busy_timeout = %d;", cfg.SQLiteBusyTimeout),
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			return nil, fmt.Errorf("execute pragma %q: %w", p, err)
		}
	}

	return &DB{
		DB:     gdb,
		Driver: cfg.DatabaseDriver,
		Path:   cfg.DatabasePath,
	}, nil
}

func (d *DB) Migrate() error {
	if d.Driver != "sqlite" && d.Driver != "postgres" {
		return fmt.Errorf("unsupported database driver %q for migrations", d.Driver)
	}

	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}

	schemaSQL := `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`
	checkQuery := `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`
	insertQuery := `INSERT INTO schema_migrations (version) VALUES (?)`
	if d.Driver == "postgres" {
		schemaSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP)`
		checkQuery = `SELECT COUNT(*) FROM schema_migrations WHERE version = $1`
		insertQuery = `INSERT INTO schema_migrations (version) VALUES ($1)`
	}

	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	entries, err := fs.ReadDir(migrations.FS, d.Driver)
	if err != nil {
		return fmt.Errorf("read migrations directory %q: %w", d.Driver, err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		var count int
		if err := sqlDB.QueryRow(checkQuery, name).Scan(&count); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if count > 0 {
			continue
		}

		raw, err := fs.ReadFile(migrations.FS, d.Driver+"/"+name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := sqlDB.Begin()
		if err != nil {
			return fmt.Errorf("begin migration tx %s: %w", name, err)
		}

		if _, err := tx.Exec(string(raw)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(insertQuery, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
		slog.Info("applied database migration", "driver", d.Driver, "version", name)
	}

	return nil
}

func (d *DB) Ping(ctx context.Context) error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Backup creates a consistent SQLite snapshot using VACUUM INTO.
func (d *DB) Backup(destPath string) error {
	if d.Driver != "sqlite" {
		return fmt.Errorf("backup is only supported for sqlite driver, got %q", d.Driver)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(destPath)
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	escaped := strings.ReplaceAll(destPath, "'", "''")
	_, err = sqlDB.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped))
	return err
}

func (d *DB) Close() error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
