package progress

import (
	"errors"
	"net/http"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/revision"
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

var validStatuses = map[string]bool{
	"not_started":  true,
	"reading":      true,
	"read":         true,
	"notes_ready":  true,
	"practiced":    true,
	"revision_due": true,
	"mastered":     true,
}

type UpsertProgressInput struct {
	TopicID           string `json:"topic_id"`
	Status            string `json:"status"`
	CompletionPercent *int   `json:"completion_percent"`
	ConfidenceRating  *int   `json:"confidence_rating"`
	IsWeak            *bool  `json:"is_weak"`
	Reason            string `json:"reason"`
}

type UpdateProgressInput struct {
	Status            *string `json:"status"`
	CompletionPercent *int    `json:"completion_percent"`
	ConfidenceRating  *int    `json:"confidence_rating"`
	IsWeak            *bool   `json:"is_weak"`
	Reason            string  `json:"reason"`
}

type SubjectCoverage struct {
	SubjectID       string  `json:"subject_id"`
	SubjectName     string  `json:"subject_name"`
	TotalTopics     int     `json:"total_topics"`
	CompletedTopics int     `json:"completed_topics"`
	WeakTopics      int     `json:"weak_topics"`
	CoveragePercent float64 `json:"coverage_percent"`
}

type OverviewResponse struct {
	OverallCoveragePercent float64           `json:"overall_coverage_percent"`
	PrelimsCoveragePercent float64           `json:"prelims_coverage_percent"`
	CSATCoveragePercent    float64           `json:"csat_coverage_percent"`
	MainsCoveragePercent   float64           `json:"mains_coverage_percent"`
	TotalTopics            int               `json:"total_topics"`
	CompletedTopics        int               `json:"completed_topics"`
	WeakTopicsCount        int               `json:"weak_topics_count"`
	MasteredTopicsCount    int               `json:"mastered_topics_count"`
	Subjects               []SubjectCoverage `json:"subjects"`
}

func IsCompletedStatus(status string, pct int) bool {
	return status == "read" || status == "notes_ready" || status == "practiced" || status == "mastered" || pct >= 100
}

func (s *Service) List(userID string) ([]models.TopicProgress, error) {
	var list []models.TopicProgress
	if err := s.db.Where("user_id = ?", userID).Order("updated_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) Upsert(userID string, input UpsertProgressInput) (*models.TopicProgress, error) {
	if input.TopicID == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_topic_id", "topic_id is required")
	}
	var topic models.SyllabusTopic
	if err := s.db.Where("id = ?", input.TopicID).First(&topic).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "topic_not_found", "Syllabus topic not found")
	}
	if input.Status != "" && !validStatuses[input.Status] {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_status", "Unsupported progress status")
	}

	var prog models.TopicProgress
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		err := tx.Where("user_id = ? AND topic_id = ?", userID, input.TopicID).First(&prog).Error
		prevStatus := "not_started"
		prevPct := 0

		if errors.Is(err, gorm.ErrRecordNotFound) {
			status := input.Status
			if status == "" {
				status = "reading"
			}
			pct := defaultPercentForStatus(status)
			if input.CompletionPercent != nil {
				pct = clampPercent(*input.CompletionPercent)
			}
			conf := 3
			if input.ConfidenceRating != nil {
				conf = clampConfidence(*input.ConfidenceRating)
			}
			isWeak := conf <= 2
			if input.IsWeak != nil {
				isWeak = *input.IsWeak
			}
			var compAt *time.Time
			if IsCompletedStatus(status, pct) {
				compAt = &now
			}
			prog = models.TopicProgress{
				ID:                    models.NewUUID(),
				UserID:                userID,
				TopicID:               input.TopicID,
				Status:                status,
				CompletionPercent:     pct,
				ConfidenceRating:      conf,
				CompletedSectionsJSON: "[]",
				HighlightsJSON:        "[]",
				IsWeak:                isWeak,
				LastStudiedAt:         &now,
				CompletedAt:           compAt,
			}
			if err := tx.Create(&prog).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			prevStatus = prog.Status
			prevPct = prog.CompletionPercent
			status := prog.Status
			if input.Status != "" {
				status = input.Status
			}
			pct := prog.CompletionPercent
			if input.CompletionPercent != nil {
				pct = clampPercent(*input.CompletionPercent)
			} else if input.Status != "" {
				pct = defaultPercentForStatus(status)
			}
			conf := prog.ConfidenceRating
			if input.ConfidenceRating != nil {
				conf = clampConfidence(*input.ConfidenceRating)
			}
			isWeak := prog.IsWeak
			if input.IsWeak != nil {
				isWeak = *input.IsWeak
			} else if input.ConfidenceRating != nil {
				isWeak = conf <= 2
			}
			updates := map[string]any{
				"status":             status,
				"completion_percent": pct,
				"confidence_rating":  conf,
				"is_weak":            isWeak,
				"last_studied_at":    now,
			}
			if IsCompletedStatus(status, pct) && prog.CompletedAt == nil {
				updates["completed_at"] = now
			}
			if err := tx.Model(&prog).Updates(updates).Error; err != nil {
				return err
			}
			_ = tx.Where("id = ?", prog.ID).First(&prog).Error
		}

		reason := input.Reason
		if reason == "" {
			reason = "Updated by aspirant"
		}
		if err := tx.Create(&models.ProgressHistory{
			ID:               models.NewUUID(),
			UserID:           userID,
			TopicID:          input.TopicID,
			PreviousStatus:   prevStatus,
			NewStatus:        prog.Status,
			PreviousPercent:  prevPct,
			NewPercent:       prog.CompletionPercent,
			ConfidenceRating: prog.ConfidenceRating,
			Reason:           reason,
		}).Error; err != nil {
			return err
		}

		if IsCompletedStatus(prog.Status, prog.CompletionPercent) {
			if err := revision.EnsureInitialRevision(tx, userID, input.TopicID, prog.ConfidenceRating); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.onEvent != nil {
		s.onEvent(userID, "progress_updated")
	}
	return &prog, nil
}

func (s *Service) UpdateByID(userID, progressID string, input UpdateProgressInput) (*models.TopicProgress, error) {
	var existing models.TopicProgress
	if err := s.db.Where("id = ? AND user_id = ?", progressID, userID).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "progress_not_found", "Progress record not found")
		}
		return nil, err
	}
	status := existing.Status
	if input.Status != nil {
		status = *input.Status
	}
	return s.Upsert(userID, UpsertProgressInput{
		TopicID:           existing.TopicID,
		Status:            status,
		CompletionPercent: input.CompletionPercent,
		ConfidenceRating:  input.ConfidenceRating,
		IsWeak:            input.IsWeak,
		Reason:            input.Reason,
	})
}

func (s *Service) GetOverview(userID string) (*OverviewResponse, error) {
	var subjects []models.SyllabusSubject
	if err := s.db.Order("sort_order ASC").Find(&subjects).Error; err != nil {
		return nil, err
	}
	var topics []models.SyllabusTopic
	if err := s.db.Find(&topics).Error; err != nil {
		return nil, err
	}
	var progs []models.TopicProgress
	if err := s.db.Where("user_id = ?", userID).Find(&progs).Error; err != nil {
		return nil, err
	}

	progByTopic := make(map[string]models.TopicProgress, len(progs))
	for _, p := range progs {
		progByTopic[p.TopicID] = p
	}

	var stages []models.ExaminationStage
	_ = s.db.Find(&stages).Error
	stageCodeByID := make(map[string]string, len(stages))
	for _, st := range stages {
		stageCodeByID[st.ID] = st.Code
	}

	var papers []models.SyllabusPaper
	_ = s.db.Find(&papers).Error
	paperByID := make(map[string]models.SyllabusPaper, len(papers))
	for _, p := range papers {
		paperByID[p.ID] = p
	}

	var mappings []models.TopicPaperMapping
	_ = s.db.Find(&mappings).Error
	topicStageSet := make(map[string]map[string]bool)
	topicCSAT := make(map[string]bool)
	for _, m := range mappings {
		p, ok := paperByID[m.PaperID]
		if !ok {
			continue
		}
		stCode := stageCodeByID[p.StageID]
		if topicStageSet[m.TopicID] == nil {
			topicStageSet[m.TopicID] = make(map[string]bool)
		}
		if p.Code == "PRELIMS_CSAT" {
			topicCSAT[m.TopicID] = true
		} else {
			topicStageSet[m.TopicID][stCode] = true
		}
	}

	resp := &OverviewResponse{
		TotalTopics: len(topics),
		Subjects:    make([]SubjectCoverage, 0, len(subjects)),
	}

	subTotal := make(map[string]int)
	subComp := make(map[string]int)
	subWeak := make(map[string]int)

	prelimsTotal, prelimsComp := 0, 0
	csatTotal, csatComp := 0, 0
	mainsTotal, mainsComp := 0, 0

	for _, t := range topics {
		subTotal[t.SubjectID]++
		p, hasProg := progByTopic[t.ID]
		completed := hasProg && IsCompletedStatus(p.Status, p.CompletionPercent)
		if completed {
			resp.CompletedTopics++
			subComp[t.SubjectID]++
		}
		if hasProg && p.IsWeak {
			resp.WeakTopicsCount++
			subWeak[t.SubjectID]++
		}
		if hasProg && p.Status == "mastered" {
			resp.MasteredTopicsCount++
		}

		if topicStageSet[t.ID]["prelims"] {
			prelimsTotal++
			if completed {
				prelimsComp++
			}
		}
		if topicCSAT[t.ID] {
			csatTotal++
			if completed {
				csatComp++
			}
		}
		if topicStageSet[t.ID]["mains"] {
			mainsTotal++
			if completed {
				mainsComp++
			}
		}
	}

	if resp.TotalTopics > 0 {
		resp.OverallCoveragePercent = float64(resp.CompletedTopics) * 100.0 / float64(resp.TotalTopics)
	}
	if prelimsTotal > 0 {
		resp.PrelimsCoveragePercent = float64(prelimsComp) * 100.0 / float64(prelimsTotal)
	}
	if csatTotal > 0 {
		resp.CSATCoveragePercent = float64(csatComp) * 100.0 / float64(csatTotal)
	}
	if mainsTotal > 0 {
		resp.MainsCoveragePercent = float64(mainsComp) * 100.0 / float64(mainsTotal)
	}

	for _, sub := range subjects {
		tot := subTotal[sub.ID]
		if tot == 0 {
			continue
		}
		comp := subComp[sub.ID]
		resp.Subjects = append(resp.Subjects, SubjectCoverage{
			SubjectID:       sub.ID,
			SubjectName:     sub.Name,
			TotalTopics:     tot,
			CompletedTopics: comp,
			WeakTopics:      subWeak[sub.ID],
			CoveragePercent: float64(comp) * 100.0 / float64(tot),
		})
	}
	return resp, nil
}

func (s *Service) GetHistory(userID, topicID string) ([]models.ProgressHistory, error) {
	var hist []models.ProgressHistory
	q := s.db.Where("user_id = ?", userID)
	if topicID != "" {
		q = q.Where("topic_id = ?", topicID)
	}
	if err := q.Order("created_at DESC").Limit(100).Find(&hist).Error; err != nil {
		return nil, err
	}
	return hist, nil
}

func defaultPercentForStatus(status string) int {
	switch status {
	case "not_started":
		return 0
	case "reading":
		return 30
	case "read":
		return 75
	case "notes_ready":
		return 85
	case "practiced":
		return 95
	case "revision_due":
		return 80
	case "mastered":
		return 100
	default:
		return 0
	}
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func clampConfidence(v int) int {
	if v < 0 {
		return 0
	}
	if v > 5 {
		return 5
	}
	return v
}
