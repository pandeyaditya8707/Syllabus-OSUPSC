package admin

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Handler struct {
	db *gorm.DB
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

type ImportQuestionItem struct {
	TopicCode       string   `json:"topic_code"`
	QuestionType    string   `json:"question_type"`
	Prompt          string   `json:"prompt"`
	Explanation     string   `json:"explanation"`
	Difficulty      string   `json:"difficulty"`
	ExamStage       string   `json:"exam_stage"`
	IsPYQ           bool     `json:"is_pyq"`
	PYQYear         *int     `json:"pyq_year"`
	SourceReference string   `json:"source_reference"`
	Options         []string `json:"options"`
	CorrectIndices  []int    `json:"correct_indices"`
}

func (h *Handler) ImportQuestionsJSON(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var items []ImportQuestionItem
	if err := middleware.DecodeJSON(r, &items); err != nil {
		middleware.WriteError(w, err)
		return
	}

	imported := 0
	err := h.db.Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			if strings.TrimSpace(it.Prompt) == "" || len(it.Options) < 2 {
				continue
			}
			qType := it.QuestionType
			if qType == "" {
				qType = "single_choice"
			}
			diff := it.Difficulty
			if diff == "" {
				diff = "medium"
			}
			stage := it.ExamStage
			if stage == "" {
				stage = "prelims"
			}
			q := &models.Question{
				ID:              models.NewUUID(),
				QuestionType:    qType,
				Prompt:          it.Prompt,
				Explanation:     it.Explanation,
				Difficulty:      diff,
				ExamStage:       stage,
				IsPYQ:           it.IsPYQ,
				PYQYear:         it.PYQYear,
				SourceReference: it.SourceReference,
				Marks:           2.0,
				NegativeMarks:   0.66,
				IsPublished:     true,
				CreatedBy:       &userID,
			}
			if err := tx.Create(q).Error; err != nil {
				return err
			}
			corrSet := make(map[int]bool)
			for _, idx := range it.CorrectIndices {
				corrSet[idx] = true
			}
			labels := []string{"A", "B", "C", "D", "E"}
			for i, optText := range it.Options {
				lbl := "A"
				if i < len(labels) {
					lbl = labels[i]
				}
				if err := tx.Create(&models.QuestionOption{
					ID:          models.NewUUID(),
					QuestionID:  q.ID,
					OptionLabel: lbl,
					OptionText:  optText,
					IsCorrect:   corrSet[i],
					SortOrder:   i,
				}).Error; err != nil {
					return err
				}
			}
			if it.TopicCode != "" {
				var topic models.SyllabusTopic
				if err := tx.Where("code = ?", it.TopicCode).First(&topic).Error; err == nil {
					_ = tx.Create(&models.QuestionTopicMapping{
						ID:         models.NewUUID(),
						QuestionID: q.ID,
						TopicID:    topic.ID,
					}).Error
				}
			}
			imported++
		}
		return nil
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]int{"imported": imported})
}

func (h *Handler) ImportQuestionsCSV(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	reader := csv.NewReader(io.LimitReader(r.Body, 5<<20))
	records, err := reader.ReadAll()
	if err != nil || len(records) < 2 {
		middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", "CSV must contain a header row and at least one question row"))
		return
	}

	// Header: topic_code,prompt,opt_a,opt_b,opt_c,opt_d,correct_index,explanation,exam_stage,is_pyq,pyq_year,source_reference
	var items []ImportQuestionItem
	for _, row := range records[1:] {
		if len(row) < 8 {
			continue
		}
		corrIdx, _ := strconv.Atoi(strings.TrimSpace(row[6]))
		isPYQ := strings.EqualFold(strings.TrimSpace(safeCol(row, 9)), "true")
		var pyqYear *int
		if y, err := strconv.Atoi(strings.TrimSpace(safeCol(row, 10))); err == nil && y > 1990 {
			pyqYear = &y
		}
		items = append(items, ImportQuestionItem{
			TopicCode:       strings.TrimSpace(row[0]),
			Prompt:          strings.TrimSpace(row[1]),
			Options:         []string{row[2], row[3], row[4], row[5]},
			CorrectIndices:  []int{corrIdx},
			Explanation:     strings.TrimSpace(row[7]),
			ExamStage:       strings.TrimSpace(safeCol(row, 8)),
			IsPYQ:           isPYQ,
			PYQYear:         pyqYear,
			SourceReference: strings.TrimSpace(safeCol(row, 11)),
		})
	}

	imported := 0
	err = h.db.Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			stage := it.ExamStage
			if stage == "" {
				stage = "prelims"
			}
			q := &models.Question{
				ID:              models.NewUUID(),
				QuestionType:    "single_choice",
				Prompt:          it.Prompt,
				Explanation:     it.Explanation,
				Difficulty:      "medium",
				ExamStage:       stage,
				IsPYQ:           it.IsPYQ,
				PYQYear:         it.PYQYear,
				SourceReference: it.SourceReference,
				Marks:           2.0,
				NegativeMarks:   0.66,
				IsPublished:     true,
				CreatedBy:       &userID,
			}
			if err := tx.Create(q).Error; err != nil {
				return err
			}
			labels := []string{"A", "B", "C", "D"}
			for i, opt := range it.Options {
				_ = tx.Create(&models.QuestionOption{
					ID:          models.NewUUID(),
					QuestionID:  q.ID,
					OptionLabel: labels[i],
					OptionText:  opt,
					IsCorrect:   len(it.CorrectIndices) > 0 && it.CorrectIndices[0] == i,
					SortOrder:   i,
				}).Error
			}
			if it.TopicCode != "" {
				var t models.SyllabusTopic
				if err := tx.Where("code = ?", it.TopicCode).First(&t).Error; err == nil {
					_ = tx.Create(&models.QuestionTopicMapping{ID: models.NewUUID(), QuestionID: q.ID, TopicID: t.ID}).Error
				}
			}
			imported++
		}
		return nil
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]int{"imported": imported})
}

type UpsertChapterInput struct {
	TopicID               string   `json:"topic_id"`
	Slug                  string   `json:"slug"`
	Title                 string   `json:"title"`
	ShortIntro            string   `json:"short_intro"`
	HistoricalBackground  string   `json:"historical_background"`
	ConceptualExplanation string   `json:"conceptual_explanation"`
	PrelimsNotes          string   `json:"prelims_notes"`
	MainsDimensions       string   `json:"mains_dimensions"`
	Difficulty            string   `json:"difficulty"`
	EstimatedMinutes      int      `json:"estimated_minutes"`
	IsPublished           bool     `json:"is_published"`
	LearningObjectives    []string `json:"learning_objectives"`
}

func (h *Handler) UpsertChapter(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input UpsertChapterInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if input.TopicID == "" || input.Title == "" || input.Slug == "" {
		middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_chapter", "topic_id, slug, and title are required"))
		return
	}
	objBytes, _ := json.Marshal(input.LearningObjectives)
	if len(input.LearningObjectives) == 0 {
		objBytes = []byte("[]")
	}

	var ch models.Chapter
	err := h.db.Where("topic_id = ?", input.TopicID).First(&ch).Error
	if err != nil {
		ch = models.Chapter{
			ID:                     models.NewUUID(),
			TopicID:                input.TopicID,
			Slug:                   input.Slug,
			Title:                  input.Title,
			ShortIntro:             input.ShortIntro,
			HistoricalBackground:   input.HistoricalBackground,
			ConceptualExplanation:  input.ConceptualExplanation,
			LearningObjectivesJSON: string(objBytes),
			PrelimsNotes:           input.PrelimsNotes,
			MainsDimensions:        input.MainsDimensions,
			Difficulty:             defaultVal(input.Difficulty, "medium"),
			EstimatedMinutes:       defaultInt(input.EstimatedMinutes, 120),
			IsPublished:            input.IsPublished,
		}
		if err := h.db.Create(&ch).Error; err != nil {
			middleware.WriteError(w, err)
			return
		}
	} else {
		_ = h.db.Model(&ch).Updates(map[string]any{
			"title":                    input.Title,
			"short_intro":              input.ShortIntro,
			"historical_background":    input.HistoricalBackground,
			"conceptual_explanation":   input.ConceptualExplanation,
			"learning_objectives_json": string(objBytes),
			"prelims_notes":            input.PrelimsNotes,
			"mains_dimensions":         input.MainsDimensions,
			"is_published":             input.IsPublished,
		}).Error
		_ = h.db.Where("id = ?", ch.ID).First(&ch).Error
	}

	_ = h.db.Create(&models.ContentVersion{
		ID:            models.NewUUID(),
		EntityType:    "chapter",
		EntityID:      ch.ID,
		VersionNumber: 1,
		Status:        "published",
		ChangedBy:     &userID,
		ChangeSummary: "Updated via admin studio",
	}).Error

	middleware.WriteJSON(w, http.StatusOK, ch)
}

func safeCol(row []string, idx int) string {
	if idx < len(row) {
		return row[idx]
	}
	return ""
}

func defaultVal(s, fb string) string {
	if s == "" {
		return fb
	}
	return s
}

func defaultInt(v, fb int) int {
	if v <= 0 {
		return fb
	}
	return v
}
