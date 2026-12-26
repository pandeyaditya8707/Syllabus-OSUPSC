package study_sessions

import (
	"errors"
	"net/http"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db      *gorm.DB
	onEvent func(userID, trigger string)
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) SetProfileEvaluator(fn func(userID, trigger string)) {
	s.onEvent = fn
}

var validCategories = map[string]bool{
	"reading":        true,
	"note_making":    true,
	"revision":       true,
	"mcq_practice":   true,
	"answer_writing": true,
	"mock_test":      true,
}

type StartSessionInput struct {
	TopicID          *string `json:"topic_id"`
	ChapterID        *string `json:"chapter_id"`
	PlanTaskID       *string `json:"plan_task_id"`
	Category         string  `json:"category"`
	PlannedMinutes   int     `json:"planned_minutes"`
	Notes            string  `json:"notes"`
	ClientSessionKey *string `json:"client_session_key"`
}

type UpdateSessionInput struct {
	Action             string  `json:"action"` // pause, resume, stop, cancel, update_notes
	Notes              *string `json:"notes"`
	AccumulatedSeconds *int    `json:"accumulated_seconds"`
}

func (s *Service) Start(userID string, input StartSessionInput) (*models.StudySession, error) {
	if input.Category == "" {
		input.Category = "reading"
	}
	if !validCategories[input.Category] {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_category", "Invalid study session category")
	}

	// Idempotency via client_session_key
	if input.ClientSessionKey != nil && *input.ClientSessionKey != "" {
		var existing models.StudySession
		if err := s.db.Where("user_id = ? AND client_session_key = ?", userID, *input.ClientSessionKey).First(&existing).Error; err == nil {
			return &existing, nil
		}
	}

	// Prevent duplicate active/paused sessions for the same user
	var active models.StudySession
	if err := s.db.Where("user_id = ? AND status IN ('active', 'paused')", userID).First(&active).Error; err == nil {
		return &active, nil
	}

	now := time.Now().UTC()
	sess := &models.StudySession{
		ID:                 models.NewUUID(),
		UserID:             userID,
		TopicID:            input.TopicID,
		ChapterID:          input.ChapterID,
		PlanTaskID:         input.PlanTaskID,
		Category:           input.Category,
		Status:             "active",
		StartedAt:          now,
		AccumulatedSeconds: 0,
		PlannedMinutes:     input.PlannedMinutes,
		Notes:              input.Notes,
		ClientSessionKey:   input.ClientSessionKey,
	}

	if err := s.db.Create(sess).Error; err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Service) List(userID string, status string) ([]models.StudySession, error) {
	var list []models.StudySession
	q := s.db.Where("user_id = ?", userID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Order("started_at DESC").Limit(100).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) GetActive(userID string) (*models.StudySession, error) {
	var sess models.StudySession
	if err := s.db.Where("user_id = ? AND status IN ('active', 'paused')", userID).Order("started_at DESC").First(&sess).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &sess, nil
}

func (s *Service) Update(userID, sessionID string, input UpdateSessionInput) (*models.StudySession, error) {
	var sess models.StudySession
	if err := s.db.Where("id = ? AND user_id = ?", sessionID, userID).First(&sess).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "session_not_found", "Study session not found")
		}
		return nil, err
	}

	now := time.Now().UTC()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{}
		if input.Notes != nil {
			updates["notes"] = *input.Notes
		}

		elapsedSinceActive := 0
		if sess.Status == "active" {
			ref := sess.StartedAt
			if sess.PausedAt != nil {
				// Shouldn't happen while active, fallback to UpdatedAt
				ref = sess.UpdatedAt
			}
			// Use UpdatedAt as last resume checkpoint if accumulated > 0
			if sess.AccumulatedSeconds > 0 && sess.UpdatedAt.After(sess.StartedAt) {
				ref = sess.UpdatedAt
			}
			diff := int(now.Sub(ref).Seconds())
			if diff > 0 {
				elapsedSinceActive = diff
			}
		}

		totalSecs := sess.AccumulatedSeconds + elapsedSinceActive
		if input.AccumulatedSeconds != nil && *input.AccumulatedSeconds > totalSecs {
			totalSecs = *input.AccumulatedSeconds
		}

		switch input.Action {
		case "pause":
			if sess.Status != "active" {
				return middleware.NewAppError(http.StatusBadRequest, "invalid_state", "Only an active session can be paused")
			}
			updates["status"] = "paused"
			updates["paused_at"] = now
			updates["accumulated_seconds"] = totalSecs
		case "resume":
			if sess.Status != "paused" {
				return middleware.NewAppError(http.StatusBadRequest, "invalid_state", "Only a paused session can be resumed")
			}
			updates["status"] = "active"
			updates["paused_at"] = nil
		case "stop", "complete":
			if sess.Status == "completed" || sess.Status == "cancelled" {
				return middleware.NewAppError(http.StatusBadRequest, "already_ended", "Session already ended")
			}
			if totalSecs < 60 && sess.AccumulatedSeconds == 0 {
				// Minimum 1 minute if completed quickly during testing or fast reads
				if totalSecs == 0 {
					totalSecs = 60
				}
			}
			updates["status"] = "completed"
			updates["ended_at"] = now
			updates["accumulated_seconds"] = totalSecs

			minutes := (totalSecs + 59) / 60
			if sess.TopicID != nil && *sess.TopicID != "" {
				var tp models.TopicProgress
				if err := tx.Where("user_id = ? AND topic_id = ?", userID, *sess.TopicID).First(&tp).Error; err == nil {
					_ = tx.Model(&tp).Updates(map[string]any{
						"total_study_minutes": tp.TotalStudyMinutes + minutes,
						"last_studied_at":     now,
					}).Error
				}
			}
			if sess.PlanTaskID != nil && *sess.PlanTaskID != "" {
				_ = tx.Model(&models.PlanTask{}).Where("id = ? AND user_id = ?", *sess.PlanTaskID, userID).
					Update("actual_minutes", gorm.Expr("actual_minutes + ?", minutes)).Error
			}
			if err := UpdateUserStreak(tx, userID, now.Format("2006-01-02")); err != nil {
				return err
			}
		case "cancel":
			updates["status"] = "cancelled"
			updates["ended_at"] = now
		case "update_notes", "":
			// notes already added
		default:
			return middleware.NewAppError(http.StatusBadRequest, "invalid_action", "Unsupported session action")
		}

		if len(updates) > 0 {
			if err := tx.Model(&sess).Updates(updates).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", sess.ID).First(&sess).Error
	})
	if err != nil {
		return nil, err
	}
	if (input.Action == "stop" || input.Action == "complete") && s.onEvent != nil {
		s.onEvent(userID, "study_session_completed")
	}
	return &sess, nil
}

func UpdateUserStreak(tx *gorm.DB, userID, activeDate string) error {
	var streak models.UserStreak
	err := tx.Where("user_id = ?", userID).First(&streak).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		streak = models.UserStreak{
			ID:              models.NewUUID(),
			UserID:          userID,
			CurrentStreak:   1,
			LongestStreak:   1,
			LastActiveDate:  &activeDate,
			TotalActiveDays: 1,
		}
		return tx.Create(&streak).Error
	}
	if err != nil {
		return err
	}

	if streak.LastActiveDate != nil && *streak.LastActiveDate == activeDate {
		return nil
	}

	newCurrent := 1
	if streak.LastActiveDate != nil {
		lastT, err1 := time.Parse("2006-01-02", *streak.LastActiveDate)
		currT, err2 := time.Parse("2006-01-02", activeDate)
		if err1 == nil && err2 == nil {
			diffDays := int(currT.Sub(lastT).Hours() / 24)
			if diffDays == 1 {
				newCurrent = streak.CurrentStreak + 1
			}
		}
	}
	newLongest := streak.LongestStreak
	if newCurrent > newLongest {
		newLongest = newCurrent
	}

	return tx.Model(&streak).Updates(map[string]any{
		"current_streak":    newCurrent,
		"longest_streak":    newLongest,
		"last_active_date":  activeDate,
		"total_active_days": streak.TotalActiveDays + 1,
	}).Error
}
