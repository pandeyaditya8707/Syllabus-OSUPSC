package revision

import (
	"encoding/json"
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

type RevisionItem struct {
	models.RevisionSchedule
	TopicTitle   string `json:"topic_title"`
	TopicCode    string `json:"topic_code"`
	SubjectName  string `json:"subject_name"`
	Difficulty   string `json:"difficulty"`
	IsWeak       bool   `json:"is_weak"`
	ChapterSlug  string `json:"chapter_slug,omitempty"`
}

type CompleteRevisionInput struct {
	ConfidenceLevel      int      `json:"confidence_level"`
	QuizAccuracy         *float64 `json:"quiz_accuracy"`
	TimeSpentMinutes     int      `json:"time_spent_minutes"`
	NeedsAnotherRevision bool     `json:"needs_another_revision"`
	Notes                string   `json:"notes"`
}

type RevisionCenterResponse struct {
	DueToday          []RevisionItem           `json:"due_today"`
	Overdue           []RevisionItem           `json:"overdue"`
	Upcoming          []RevisionItem           `json:"upcoming"`
	RecentlyCompleted []models.RevisionHistory `json:"recently_completed"`
	WeakTopics        []RevisionItem           `json:"weak_topics"`
}

func DefaultIntervals(db *gorm.DB, userID string) []int {
	defaults := []int{1, 7, 21, 45, 90}
	var pref models.UserPreference
	if err := db.Where("user_id = ?", userID).First(&pref).Error; err == nil {
		var parsed []int
		if err := json.Unmarshal([]byte(pref.RevisionIntervalsJSON), &parsed); err == nil && len(parsed) > 0 {
			return parsed
		}
	}
	return defaults
}

// EnsureInitialRevision creates the Day 1 revision entry when a topic is newly completed if none exists.
func EnsureInitialRevision(tx *gorm.DB, userID, topicID string, confidence int) error {
	var existing int64
	if err := tx.Model(&models.RevisionSchedule{}).
		Where("user_id = ? AND topic_id = ? AND status IN ?", userID, topicID, []string{"scheduled", "due", "overdue"}).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}

	intervals := DefaultIntervals(tx, userID)
	firstInterval := intervals[0]
	if firstInterval < 1 {
		firstInterval = 1
	}

	today := time.Now().UTC().Format("2006-01-02")
	schedDate := time.Now().UTC().AddDate(0, 0, firstInterval).Format("2006-01-02")

	var countAll int64
	_ = tx.Model(&models.RevisionSchedule{}).Where("user_id = ? AND topic_id = ?", userID, topicID).Count(&countAll).Error

	rec := &models.RevisionSchedule{
		ID:                models.NewUUID(),
		UserID:            userID,
		TopicID:           topicID,
		OriginalStudyDate: today,
		ScheduledDate:     schedDate,
		RevisionNumber:    int(countAll) + 1,
		IntervalDays:      firstInterval,
		Status:            "scheduled",
		ConfidenceScore:   confidence,
	}
	return tx.Create(rec).Error
}

// ComputeNextInterval adjusts the spaced repetition interval based on confidence & quiz accuracy.
func ComputeNextInterval(intervals []int, currentRevNum int, confidence int, quizAcc *float64, needsAnother bool) int {
	if len(intervals) == 0 {
		intervals = []int{1, 7, 21, 45, 90}
	}
	if needsAnother || confidence <= 2 || (quizAcc != nil && *quizAcc < 50) {
		// Shorten interval for weak retention
		return 2
	}
	idx := currentRevNum
	if idx >= len(intervals) {
		idx = len(intervals) - 1
	}
	base := intervals[idx]
	if quizAcc != nil && *quizAcc >= 85 && confidence >= 4 {
		// Strong mastery: boost slightly
		return int(float64(base) * 1.2)
	}
	if quizAcc != nil && *quizAcc < 70 {
		if base > 3 {
			return base / 2
		}
	}
	return base
}

func (s *Service) GetRevisionCenter(userID string) (*RevisionCenterResponse, error) {
	today := time.Now().UTC().Format("2006-01-02")
	// Refresh status for due/overdue dynamically
	_ = s.db.Model(&models.RevisionSchedule{}).
		Where("user_id = ? AND status = 'scheduled' AND scheduled_date = ?", userID, today).
		Update("status", "due").Error
	_ = s.db.Model(&models.RevisionSchedule{}).
		Where("user_id = ? AND status IN ('scheduled', 'due') AND scheduled_date < ?", userID, today).
		Update("status", "overdue").Error

	var schedules []models.RevisionSchedule
	if err := s.db.Where("user_id = ? AND status IN ('scheduled', 'due', 'overdue')", userID).
		Order("scheduled_date ASC").Find(&schedules).Error; err != nil {
		return nil, err
	}

	items, err := s.enrichRevisions(userID, schedules)
	if err != nil {
		return nil, err
	}

	resp := &RevisionCenterResponse{
		DueToday:          []RevisionItem{},
		Overdue:           []RevisionItem{},
		Upcoming:          []RevisionItem{},
		RecentlyCompleted: []models.RevisionHistory{},
		WeakTopics:        []RevisionItem{},
	}

	for _, it := range items {
		if it.ScheduledDate < today || it.Status == "overdue" {
			resp.Overdue = append(resp.Overdue, it)
		} else if it.ScheduledDate == today || it.Status == "due" {
			resp.DueToday = append(resp.DueToday, it)
		} else {
			resp.Upcoming = append(resp.Upcoming, it)
		}
		if it.IsWeak {
			resp.WeakTopics = append(resp.WeakTopics, it)
		}
	}

	_ = s.db.Where("user_id = ?", userID).Order("completed_at DESC").Limit(20).Find(&resp.RecentlyCompleted).Error
	return resp, nil
}

func (s *Service) GetDue(userID string) ([]RevisionItem, error) {
	center, err := s.GetRevisionCenter(userID)
	if err != nil {
		return nil, err
	}
	out := make([]RevisionItem, 0, len(center.Overdue)+len(center.DueToday))
	out = append(out, center.Overdue...)
	out = append(out, center.DueToday...)
	return out, nil
}

func (s *Service) GetUpcoming(userID string) ([]RevisionItem, error) {
	center, err := s.GetRevisionCenter(userID)
	if err != nil {
		return nil, err
	}
	return center.Upcoming, nil
}

func (s *Service) CompleteRevision(userID, revID string, input CompleteRevisionInput) (*models.RevisionSchedule, error) {
	if input.ConfidenceLevel < 1 || input.ConfidenceLevel > 5 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_confidence", "Confidence level must be between 1 and 5")
	}

	var sched models.RevisionSchedule
	if err := s.db.Where("id = ? AND user_id = ?", revID, userID).First(&sched).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "revision_not_found", "Revision schedule not found")
		}
		return nil, err
	}
	if sched.Status == "completed" {
		return nil, middleware.NewAppError(http.StatusConflict, "already_completed", "This revision has already been completed")
	}

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	intervals := DefaultIntervals(s.db, userID)
	nextInterval := ComputeNextInterval(intervals, sched.RevisionNumber, input.ConfidenceLevel, input.QuizAccuracy, input.NeedsAnotherRevision)
	nextDate := now.AddDate(0, 0, nextInterval).Format("2006-01-02")

	var nextSched *models.RevisionSchedule
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&sched).Updates(map[string]any{
			"status":                "completed",
			"actual_revision_date":  today,
			"last_quiz_accuracy":    input.QuizAccuracy,
			"confidence_score":      input.ConfidenceLevel,
			"next_recommended_date": nextDate,
		}).Error; err != nil {
			return err
		}

		hist := &models.RevisionHistory{
			ID:                   models.NewUUID(),
			RevisionScheduleID:   sched.ID,
			UserID:               userID,
			TopicID:              sched.TopicID,
			RevisionNumber:       sched.RevisionNumber,
			CompletedAt:          now,
			TimeSpentMinutes:     input.TimeSpentMinutes,
			QuizAccuracy:         input.QuizAccuracy,
			ConfidenceLevel:      input.ConfidenceLevel,
			NeedsAnotherRevision: input.NeedsAnotherRevision,
			NextIntervalDays:     nextInterval,
			Notes:                input.Notes,
		}
		if err := tx.Create(hist).Error; err != nil {
			return err
		}

		isWeak := input.ConfidenceLevel <= 2 || (input.QuizAccuracy != nil && *input.QuizAccuracy < 50)
		_ = tx.Model(&models.TopicProgress{}).
			Where("user_id = ? AND topic_id = ?", userID, sched.TopicID).
			Updates(map[string]any{
				"confidence_rating": input.ConfidenceLevel,
				"is_weak":           isWeak,
				"last_studied_at":   now,
			}).Error

		nextSched = &models.RevisionSchedule{
			ID:                models.NewUUID(),
			UserID:            userID,
			TopicID:           sched.TopicID,
			OriginalStudyDate: sched.OriginalStudyDate,
			ScheduledDate:     nextDate,
			RevisionNumber:    sched.RevisionNumber + 1,
			IntervalDays:      nextInterval,
			Status:            "scheduled",
			LastQuizAccuracy:  input.QuizAccuracy,
			ConfidenceScore:   input.ConfidenceLevel,
		}
		return tx.Create(nextSched).Error
	})
	if err != nil {
		return nil, err
	}
	if s.onEvent != nil {
		s.onEvent(userID, "revision_completed")
	}
	return nextSched, nil
}

func (s *Service) enrichRevisions(userID string, schedules []models.RevisionSchedule) ([]RevisionItem, error) {
	if len(schedules) == 0 {
		return []RevisionItem{}, nil
	}
	topicIDs := make([]string, 0, len(schedules))
	for _, sc := range schedules {
		topicIDs = append(topicIDs, sc.TopicID)
	}

	var topics []models.SyllabusTopic
	_ = s.db.Where("id IN ?", topicIDs).Find(&topics).Error
	topicMap := make(map[string]models.SyllabusTopic, len(topics))
	subjIDs := make([]string, 0, len(topics))
	for _, t := range topics {
		topicMap[t.ID] = t
		subjIDs = append(subjIDs, t.SubjectID)
	}

	var subjects []models.SyllabusSubject
	if len(subjIDs) > 0 {
		_ = s.db.Where("id IN ?", subjIDs).Find(&subjects).Error
	}
	subjMap := make(map[string]models.SyllabusSubject, len(subjects))
	for _, sb := range subjects {
		subjMap[sb.ID] = sb
	}

	var progs []models.TopicProgress
	_ = s.db.Where("user_id = ? AND topic_id IN ?", userID, topicIDs).Find(&progs).Error
	weakMap := make(map[string]bool, len(progs))
	for _, p := range progs {
		weakMap[p.TopicID] = p.IsWeak
	}

	var chaps []models.Chapter
	_ = s.db.Select("topic_id, slug").Where("topic_id IN ?", topicIDs).Find(&chaps).Error
	slugMap := make(map[string]string, len(chaps))
	for _, c := range chaps {
		slugMap[c.TopicID] = c.Slug
	}

	out := make([]RevisionItem, 0, len(schedules))
	for _, sc := range schedules {
		t := topicMap[sc.TopicID]
		sb := subjMap[t.SubjectID]
		out = append(out, RevisionItem{
			RevisionSchedule: sc,
			TopicTitle:       t.Title,
			TopicCode:        t.Code,
			SubjectName:      sb.Name,
			Difficulty:       t.Difficulty,
			IsWeak:           weakMap[sc.TopicID],
			ChapterSlug:      slugMap[sc.TopicID],
		})
	}
	return out, nil
}
