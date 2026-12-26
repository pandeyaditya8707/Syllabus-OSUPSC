package goals

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type CreateGoalInput struct {
	TargetAttempt   string  `json:"target_attempt"`
	TargetExamDate  string  `json:"target_exam_date"`
	PrelimsDate     *string `json:"prelims_date"`
	MainsDate       *string `json:"mains_date"`
	OptionalSubject string  `json:"optional_subject"`
	DailyHours      float64 `json:"daily_hours"`
	WeeklyHours     float64 `json:"weekly_hours"`
	Notes           string  `json:"notes"`
}

type UpdateGoalInput struct {
	TargetAttempt   *string  `json:"target_attempt"`
	TargetExamDate  *string  `json:"target_exam_date"`
	PrelimsDate     *string  `json:"prelims_date"`
	MainsDate       *string  `json:"mains_date"`
	OptionalSubject *string  `json:"optional_subject"`
	DailyHours      *float64 `json:"daily_hours"`
	WeeklyHours     *float64 `json:"weekly_hours"`
	Notes           *string  `json:"notes"`
}

func (s *Service) Create(userID string, input CreateGoalInput) (*models.ExamGoal, error) {
	if strings.TrimSpace(input.TargetAttempt) == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_attempt", "Target attempt is required")
	}
	if _, err := time.Parse("2006-01-02", input.TargetExamDate); err != nil {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_date", "Target exam date must be YYYY-MM-DD")
	}
	if input.DailyHours <= 0 || input.DailyHours > 16 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_hours", "Daily hours must be between 0.5 and 16")
	}
	if input.WeeklyHours <= 0 {
		input.WeeklyHours = input.DailyHours * 6.5
	}

	var goal *models.ExamGoal
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ExamGoal{}).Where("user_id = ? AND is_current = ?", userID, true).Update("is_current", false).Error; err != nil {
			return err
		}
		goal = &models.ExamGoal{
			ID:              models.NewUUID(),
			UserID:          userID,
			TargetAttempt:   strings.TrimSpace(input.TargetAttempt),
			TargetExamDate:  input.TargetExamDate,
			PrelimsDate:     input.PrelimsDate,
			MainsDate:       input.MainsDate,
			OptionalSubject: strings.TrimSpace(input.OptionalSubject),
			DailyHours:      input.DailyHours,
			WeeklyHours:     input.WeeklyHours,
			IsCurrent:       true,
			Notes:           input.Notes,
		}
		if err := tx.Create(goal).Error; err != nil {
			return err
		}
		return tx.Model(&models.UserPreference{}).Where("user_id = ?", userID).Update("daily_study_hours", input.DailyHours).Error
	})
	if err != nil {
		return nil, err
	}
	return goal, nil
}

func (s *Service) GetCurrent(userID string) (*models.ExamGoal, error) {
	var goal models.ExamGoal
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "goal_not_found", "No active examination goal configured")
		}
		return nil, err
	}
	return &goal, nil
}

func (s *Service) Update(userID, goalID string, input UpdateGoalInput) (*models.ExamGoal, error) {
	var goal models.ExamGoal
	if err := s.db.Where("id = ? AND user_id = ?", goalID, userID).First(&goal).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "goal_not_found", "Examination goal not found")
		}
		return nil, err
	}
	updates := map[string]any{}
	if input.TargetAttempt != nil {
		updates["target_attempt"] = strings.TrimSpace(*input.TargetAttempt)
	}
	if input.TargetExamDate != nil {
		if _, err := time.Parse("2006-01-02", *input.TargetExamDate); err != nil {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_date", "Target exam date must be YYYY-MM-DD")
		}
		updates["target_exam_date"] = *input.TargetExamDate
	}
	if input.PrelimsDate != nil {
		updates["prelims_date"] = input.PrelimsDate
	}
	if input.MainsDate != nil {
		updates["mains_date"] = input.MainsDate
	}
	if input.OptionalSubject != nil {
		updates["optional_subject"] = strings.TrimSpace(*input.OptionalSubject)
	}
	if input.DailyHours != nil {
		if *input.DailyHours <= 0 || *input.DailyHours > 16 {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_hours", "Daily hours must be between 0.5 and 16")
		}
		updates["daily_hours"] = *input.DailyHours
	}
	if input.WeeklyHours != nil {
		updates["weekly_hours"] = *input.WeeklyHours
	}
	if input.Notes != nil {
		updates["notes"] = *input.Notes
	}

	if len(updates) > 0 {
		if err := s.db.Model(&goal).Updates(updates).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("id = ?", goalID).First(&goal).Error
	}
	return &goal, nil
}
