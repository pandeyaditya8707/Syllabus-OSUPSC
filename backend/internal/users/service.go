package users

import (
	"encoding/json"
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

type ProfileResponse struct {
	User        models.User           `json:"user"`
	Preferences models.UserPreference `json:"preferences"`
	CurrentGoal *models.ExamGoal      `json:"current_goal,omitempty"`
	Streak      *models.UserStreak    `json:"streak,omitempty"`
}

type UpdateMeInput struct {
	FullName            *string `json:"full_name"`
	OnboardingCompleted *bool   `json:"onboarding_completed"`
}

type UpdatePreferencesInput struct {
	Theme                  *string        `json:"theme"`
	DailyStudyHours        *float64       `json:"daily_study_hours"`
	WeeklyAvailability     map[string]any `json:"weekly_availability"`
	WeeklyAvailabilityJSON *string        `json:"weekly_availability_json"`
	PreferredSchedule      *string        `json:"preferred_schedule"`
	PreparationStage       *string        `json:"preparation_stage"`
	PreferredResources     []string       `json:"preferred_resources"`
	PreferredResourcesJSON *string        `json:"preferred_resources_json"`
	RevisionIntervals      []int          `json:"revision_intervals"`
	BufferDayOfWeek        *int           `json:"buffer_day_of_week"`
}

type OnboardingInput struct {
	FullName           string         `json:"full_name"`
	TargetAttempt      string         `json:"target_attempt"`
	TargetExamDate     string         `json:"target_exam_date"`
	PreparationStage   string         `json:"preparation_stage"`
	OptionalSubject    string         `json:"optional_subject"`
	DailyStudyHours    float64        `json:"daily_study_hours"`
	WeeklyAvailability map[string]any `json:"weekly_availability"`
	PreferredSchedule  string         `json:"preferred_schedule"`
	PreferredResources []string       `json:"preferred_resources"`
	CompletedTopicIDs  []string       `json:"completed_topic_ids"`
}

func (s *Service) GetProfile(userID string) (*ProfileResponse, error) {
	var user models.User
	if err := s.db.Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "user_not_found", "User not found")
	}
	var pref models.UserPreference
	if err := s.db.Where("user_id = ?", userID).First(&pref).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			pref = models.UserPreference{
				ID:                     models.NewUUID(),
				UserID:                 userID,
				Theme:                  "light",
				DailyStudyHours:        6,
				WeeklyAvailabilityJSON: `{"mon":6,"tue":6,"wed":6,"thu":6,"fri":6,"sat":6,"sun":4}`,
				PreferredSchedule:      "morning",
				PreparationStage:       "beginner",
				PreferredResourcesJSON: "[]",
				RevisionIntervalsJSON:  "[1,7,21,45,90]",
			}
			_ = s.db.Create(&pref).Error
		} else {
			return nil, err
		}
	}
	var goal models.ExamGoal
	var goalPtr *models.ExamGoal
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error; err == nil {
		goalPtr = &goal
	}
	var streak models.UserStreak
	var streakPtr *models.UserStreak
	if err := s.db.Where("user_id = ?", userID).First(&streak).Error; err == nil {
		streakPtr = &streak
	}
	return &ProfileResponse{
		User:        user,
		Preferences: pref,
		CurrentGoal: goalPtr,
		Streak:      streakPtr,
	}, nil
}

func (s *Service) UpdateMe(userID string, input UpdateMeInput) (*models.User, error) {
	var user models.User
	if err := s.db.Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "user_not_found", "User not found")
	}
	updates := map[string]any{}
	if input.FullName != nil {
		name := strings.TrimSpace(*input.FullName)
		if name == "" {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_name", "Full name cannot be empty")
		}
		updates["full_name"] = name
	}
	if input.OnboardingCompleted != nil {
		updates["onboarding_completed"] = *input.OnboardingCompleted
	}
	if len(updates) > 0 {
		if err := s.db.Model(&user).Updates(updates).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("id = ?", userID).First(&user).Error
	}
	return &user, nil
}

func (s *Service) GetPreferences(userID string) (*models.UserPreference, error) {
	var pref models.UserPreference
	if err := s.db.Where("user_id = ?", userID).First(&pref).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "preferences_not_found", "User preferences not found")
	}
	return &pref, nil
}

func (s *Service) UpdatePreferences(userID string, input UpdatePreferencesInput) (*models.UserPreference, error) {
	pref, err := s.GetPreferences(userID)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if input.Theme != nil {
		if *input.Theme != "dark" && *input.Theme != "light" {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_theme", "Theme must be dark or light")
		}
		updates["theme"] = *input.Theme
	}
	if input.DailyStudyHours != nil {
		if *input.DailyStudyHours < 0.5 || *input.DailyStudyHours > 16 {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_hours", "Daily study hours must be between 0.5 and 16")
		}
		updates["daily_study_hours"] = *input.DailyStudyHours
	}
	if input.WeeklyAvailability != nil {
		raw, _ := json.Marshal(input.WeeklyAvailability)
		updates["weekly_availability_json"] = string(raw)
	} else if input.WeeklyAvailabilityJSON != nil {
		updates["weekly_availability_json"] = *input.WeeklyAvailabilityJSON
	}
	if input.PreferredSchedule != nil {
		updates["preferred_schedule"] = *input.PreferredSchedule
	}
	if input.PreparationStage != nil {
		st := *input.PreparationStage
		if st != "beginner" && st != "intermediate" && st != "advanced" {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_stage", "Preparation stage must be beginner, intermediate, or advanced")
		}
		updates["preparation_stage"] = st
	}
	if input.PreferredResources != nil {
		raw, _ := json.Marshal(input.PreferredResources)
		updates["preferred_resources_json"] = string(raw)
	} else if input.PreferredResourcesJSON != nil {
		updates["preferred_resources_json"] = *input.PreferredResourcesJSON
	}
	if len(input.RevisionIntervals) > 0 {
		raw, _ := json.Marshal(input.RevisionIntervals)
		updates["revision_intervals_json"] = string(raw)
	}
	if input.BufferDayOfWeek != nil {
		if *input.BufferDayOfWeek < 0 || *input.BufferDayOfWeek > 6 {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_buffer_day", "Buffer day must be 0..6")
		}
		updates["buffer_day_of_week"] = *input.BufferDayOfWeek
	}

	if len(updates) > 0 {
		if err := s.db.Model(pref).Updates(updates).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("user_id = ?", userID).First(pref).Error
	}
	return pref, nil
}

func (s *Service) CompleteOnboarding(userID string, input OnboardingInput) (*ProfileResponse, error) {
	if strings.TrimSpace(input.TargetAttempt) == "" {
		input.TargetAttempt = "UPSC CSE 2027"
	}
	if strings.TrimSpace(input.TargetExamDate) == "" {
		input.TargetExamDate = "2027-05-23"
	}
	if _, err := time.Parse("2006-01-02", input.TargetExamDate); err != nil {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_date", "Target exam date must be YYYY-MM-DD")
	}
	if input.DailyStudyHours <= 0 || input.DailyStudyHours > 16 {
		input.DailyStudyHours = 6.0
	}
	if input.PreparationStage == "" {
		input.PreparationStage = "beginner"
	}
	if input.PreferredSchedule == "" {
		input.PreferredSchedule = "morning"
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if strings.TrimSpace(input.FullName) != "" {
			if err := tx.Model(&models.User{}).Where("id = ?", userID).Updates(map[string]any{
				"full_name":            strings.TrimSpace(input.FullName),
				"onboarding_completed": true,
			}).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Model(&models.User{}).Where("id = ?", userID).Update("onboarding_completed", true).Error; err != nil {
				return err
			}
		}

		weeklyJSON := `{"mon":6,"tue":6,"wed":6,"thu":6,"fri":6,"sat":6,"sun":4}`
		if input.WeeklyAvailability != nil {
			if b, err := json.Marshal(input.WeeklyAvailability); err == nil {
				weeklyJSON = string(b)
			}
		}
		resJSON := "[]"
		if input.PreferredResources != nil {
			if b, err := json.Marshal(input.PreferredResources); err == nil {
				resJSON = string(b)
			}
		}

		if err := tx.Model(&models.UserPreference{}).Where("user_id = ?", userID).Updates(map[string]any{
			"daily_study_hours":        input.DailyStudyHours,
			"weekly_availability_json": weeklyJSON,
			"preferred_schedule":       input.PreferredSchedule,
			"preparation_stage":        input.PreparationStage,
			"preferred_resources_json": resJSON,
		}).Error; err != nil {
			return err
		}

		if err := tx.Model(&models.ExamGoal{}).Where("user_id = ? AND is_current = ?", userID, true).Update("is_current", false).Error; err != nil {
			return err
		}

		goal := &models.ExamGoal{
			ID:              models.NewUUID(),
			UserID:          userID,
			TargetAttempt:   input.TargetAttempt,
			TargetExamDate:  input.TargetExamDate,
			OptionalSubject: input.OptionalSubject,
			DailyHours:      input.DailyStudyHours,
			WeeklyHours:     input.DailyStudyHours * 6.5,
			IsCurrent:       true,
		}
		if err := tx.Create(goal).Error; err != nil {
			return err
		}

		now := time.Now().UTC()
		for _, topicID := range input.CompletedTopicIDs {
			var existing models.TopicProgress
			err := tx.Where("user_id = ? AND topic_id = ?", userID, topicID).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				tp := &models.TopicProgress{
					ID:                models.NewUUID(),
					UserID:            userID,
					TopicID:           topicID,
					Status:            "read",
					CompletionPercent: 100,
					ConfidenceRating:  4,
					LastStudiedAt:     &now,
					CompletedAt:       &now,
				}
				if err := tx.Create(tp).Error; err != nil {
					return err
				}
				_ = tx.Create(&models.ProgressHistory{
					ID:               models.NewUUID(),
					UserID:           userID,
					TopicID:          topicID,
					PreviousStatus:   "not_started",
					NewStatus:        "read",
					PreviousPercent:  0,
					NewPercent:       100,
					ConfidenceRating: 4,
					Reason:           "Marked completed during onboarding",
				}).Error
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetProfile(userID)
}
