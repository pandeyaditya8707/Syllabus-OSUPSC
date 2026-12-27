package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Runner struct {
	db           *gorm.DB
	aiSvc        *ai.Service
	interval     time.Duration
	evalInterval time.Duration
	mu           sync.Mutex
	aiMu         sync.Mutex
}

func NewRunner(db *gorm.DB, aiSvc *ai.Service, interval, evalInterval time.Duration) *Runner {
	return &Runner{
		db:           db,
		aiSvc:        aiSvc,
		interval:     interval,
		evalInterval: evalInterval,
	}
}

func (r *Runner) Start(ctx context.Context) {
	if r.interval <= 0 && r.evalInterval <= 0 {
		slog.Info("background scheduler disabled: both maintenance and AI evaluation intervals <= 0")
		return
	}

	var maintCh <-chan time.Time
	if r.interval > 0 {
		r.RunOnce(ctx)
		maintTicker := time.NewTicker(r.interval)
		defer maintTicker.Stop()
		maintCh = maintTicker.C
	}

	var aiCh <-chan time.Time
	if r.evalInterval > 0 {
		go r.runAIEvaluations(ctx)
		aiTicker := time.NewTicker(r.evalInterval)
		defer aiTicker.Stop()
		aiCh = aiTicker.C
	}

	for {
		select {
		case <-ctx.Done():
			slog.Info("background scheduler stopped")
			return
		case <-maintCh:
			r.RunOnce(ctx)
		case <-aiCh:
			go r.runAIEvaluations(ctx)
		}
	}
}

func (r *Runner) RunOnce(ctx context.Context) {
	if !r.mu.TryLock() {
		return
	}
	defer r.mu.Unlock()

	today := time.Now().UTC().Format("2006-01-02")
	if err := r.runDailyMaintenance(today); err != nil {
		slog.Error("background scheduler maintenance failed", "error", err)
	}
}

func (r *Runner) runDailyMaintenance(today string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Update due and overdue revisions dynamically from dates
		if err := tx.Model(&models.RevisionSchedule{}).
			Where("status = 'scheduled' AND scheduled_date = ?", today).
			Update("status", "due").Error; err != nil {
			return err
		}
		if err := tx.Model(&models.RevisionSchedule{}).
			Where("status IN ('scheduled', 'due') AND scheduled_date < ?", today).
			Update("status", "overdue").Error; err != nil {
			return err
		}

		// 2. Detect missed/overdue plan tasks
		if err := tx.Model(&models.PlanTask{}).
			Where("status = 'pending' AND scheduled_date < ?", today).
			Update("status", "overdue").Error; err != nil {
			return err
		}

		// 3. Record job run idempotently for today
		var count int64
		_ = tx.Model(&models.SchedulerJobRun{}).
			Where("job_name = ? AND run_date = ?", "daily_maintenance", today).
			Count(&count).Error
		if count == 0 {
			_ = tx.Create(&models.SchedulerJobRun{
				ID:      models.NewUUID(),
				JobName: "daily_maintenance",
				RunDate: today,
				Status:  "completed",
				Details: "Updated due/overdue revisions and missed tasks",
			}).Error
		}
		return nil
	})
}

// runAIEvaluations runs the live Ollama AI engine for active users whose profile
// has never been evaluated or hasn't been evaluated within evalInterval.
func (r *Runner) runAIEvaluations(ctx context.Context) {
	if r.aiSvc == nil || r.aiSvc.Provider() == nil || !r.aiSvc.Provider().IsEnabled() {
		return
	}
	if !r.aiMu.TryLock() {
		return
	}
	defer r.aiMu.Unlock()

	if !r.aiSvc.Provider().Health(ctx) {
		slog.Warn("background AI evaluation skipped: Ollama unreachable")
		return
	}

	var users []models.User
	if err := r.db.Where("is_active = ? AND role = ?", true, "aspirant").Find(&users).Error; err != nil {
		return
	}

	cutoff := time.Now().UTC().Add(-r.evalInterval)
	for _, u := range users {
		select {
		case <-ctx.Done():
			return
		default:
		}
		var pref models.UserPreference
		if err := r.db.Where("user_id = ?", u.ID).First(&pref).Error; err != nil {
			continue
		}
		if pref.AILastEvaluatedAt != nil && pref.AILastEvaluatedAt.After(cutoff) {
			continue
		}
		evalCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		_, err := r.aiSvc.EvaluateAndUpdateProfile(evalCtx, u.ID, "background_scheduler")
		cancel()
		if err != nil {
			slog.Warn("background AI evaluation error", "user_id", u.ID, "error", err)
		}
	}
}
