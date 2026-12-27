package admin

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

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

type AdminUserSummary struct {
	ID                  string     `json:"id"`
	Email               string     `json:"email"`
	FullName            string     `json:"full_name"`
	Role                string     `json:"role"`
	IsActive            bool       `json:"is_active"`
	OnboardingCompleted bool       `json:"onboarding_completed"`
	LastLoginAt         *time.Time `json:"last_login_at,omitempty"`
	LastLogoutAt        *time.Time `json:"last_logout_at,omitempty"`
	LoginCount          int64      `json:"login_count"`
	CreatedAt           time.Time  `json:"created_at"`
}

type AdminAuditLogEntry struct {
	ID           string    `json:"id"`
	UserID       *string   `json:"user_id,omitempty"`
	UserEmail    string    `json:"user_email,omitempty"`
	UserName     string    `json:"user_name,omitempty"`
	Action       string    `json:"action"`
	EntityType   string    `json:"entity_type"`
	EntityID     string    `json:"entity_id"`
	MetadataJSON string    `json:"metadata_json"`
	IPAddress    string    `json:"ip_address"`
	CreatedAt    time.Time `json:"created_at"`
}

func parseLimitOffset(r *http.Request) (int, int) {
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			limit = v
		}
	}
	if limit < 1 {
		limit = 1
	} else if limit > 200 {
		limit = 200
	}

	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			offset = v
		}
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	q := h.db.Model(&models.User{})
	if search != "" {
		escaped := likeEscaper.Replace(strings.ToLower(search))
		pat := "%" + escaped + "%"
		q = q.Where(`LOWER(email) LIKE ? ESCAPE '\' OR LOWER(full_name) LIKE ? ESCAPE '\'`, pat, pat)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		middleware.WriteError(w, err)
		return
	}

	var users []models.User
	if err := q.Order("COALESCE(last_login_at, created_at) DESC").Limit(limit).Offset(offset).Find(&users).Error; err != nil {
		middleware.WriteError(w, err)
		return
	}

	userIDs := make([]string, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}

	loginCounts := make(map[string]int64, len(userIDs))
	lastLogouts := make(map[string]*time.Time, len(userIDs))
	if len(userIDs) > 0 {
		var logs []models.AuditLog
		if err := h.db.Where("action IN ? AND user_id IN ?", []string{"user_login", "user_logout"}, userIDs).
			Order("created_at DESC").
			Find(&logs).Error; err != nil {
			middleware.WriteError(w, err)
			return
		}
		for _, l := range logs {
			if l.UserID == nil {
				continue
			}
			uid := *l.UserID
			switch l.Action {
			case "user_login":
				loginCounts[uid]++
			case "user_logout":
				if _, exists := lastLogouts[uid]; !exists {
					ts := l.CreatedAt
					lastLogouts[uid] = &ts
				}
			}
		}
	}

	summaries := make([]AdminUserSummary, 0, len(users))
	for _, u := range users {
		summaries = append(summaries, AdminUserSummary{
			ID:                  u.ID,
			Email:               u.Email,
			FullName:            u.FullName,
			Role:                u.Role,
			IsActive:            u.IsActive,
			OnboardingCompleted: u.OnboardingCompleted,
			LastLoginAt:         u.LastLoginAt,
			LastLogoutAt:        lastLogouts[u.ID],
			LoginCount:          loginCounts[u.ID],
			CreatedAt:           u.CreatedAt,
		})
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"users": summaries,
		"total": total,
	})
}

func (h *Handler) ListActivity(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	action := strings.TrimSpace(r.URL.Query().Get("action"))

	q := h.db.Model(&models.AuditLog{})
	if userID != "" {
		q = q.Where("user_id = ?", userID)
	}
	if action != "" {
		q = q.Where("action = ?", action)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		middleware.WriteError(w, err)
		return
	}

	var logs []models.AuditLog
	if err := q.Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		middleware.WriteError(w, err)
		return
	}

	uidSet := make(map[string]struct{})
	userIDs := make([]string, 0, len(logs))
	for _, l := range logs {
		if l.UserID != nil && *l.UserID != "" {
			if _, ok := uidSet[*l.UserID]; !ok {
				uidSet[*l.UserID] = struct{}{}
				userIDs = append(userIDs, *l.UserID)
			}
		}
	}

	userMap := make(map[string]models.User, len(userIDs))
	if len(userIDs) > 0 {
		var users []models.User
		if err := h.db.Select("id, email, full_name").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			middleware.WriteError(w, err)
			return
		}
		for _, u := range users {
			userMap[u.ID] = u
		}
	}

	entries := make([]AdminAuditLogEntry, 0, len(logs))
	for _, l := range logs {
		entry := AdminAuditLogEntry{
			ID:           l.ID,
			UserID:       l.UserID,
			Action:       l.Action,
			EntityType:   l.EntityType,
			EntityID:     l.EntityID,
			MetadataJSON: l.MetadataJSON,
			IPAddress:    l.IPAddress,
			CreatedAt:    l.CreatedAt,
		}
		if l.UserID != nil {
			if u, ok := userMap[*l.UserID]; ok {
				entry.UserEmail = u.Email
				entry.UserName = u.FullName
			}
		}
		entries = append(entries, entry)
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"logs":  entries,
		"total": total,
	})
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
	if len(items) == 0 {
		middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_questions", "At least one question is required"))
		return
	}

	for idx, it := range items {
		if strings.TrimSpace(it.Prompt) == "" {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_question", fmt.Sprintf("Question %d: prompt is required", idx+1)))
			return
		}
		if len(it.Options) < 2 || len(it.Options) > 26 {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_question", fmt.Sprintf("Question %d: between 2 and 26 options are required", idx+1)))
			return
		}
		for optIdx, optText := range it.Options {
			if strings.TrimSpace(optText) == "" {
				middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_question", fmt.Sprintf("Question %d: option %d text cannot be empty", idx+1, optIdx+1)))
				return
			}
		}
		if len(it.CorrectIndices) == 0 {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_question", fmt.Sprintf("Question %d: at least one correct index is required", idx+1)))
			return
		}
		for _, corrIdx := range it.CorrectIndices {
			if corrIdx < 0 || corrIdx >= len(it.Options) {
				middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_question", fmt.Sprintf("Question %d: correct index %d out of range [0, %d]", idx+1, corrIdx, len(it.Options)-1)))
				return
			}
		}
	}

	imported := 0
	err := h.db.Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			qType := strings.TrimSpace(it.QuestionType)
			if qType == "" {
				qType = "single_choice"
			}
			diff := strings.TrimSpace(it.Difficulty)
			if diff == "" {
				diff = "medium"
			}
			stage := strings.TrimSpace(it.ExamStage)
			if stage == "" {
				stage = "prelims"
			}
			q := &models.Question{
				ID:              models.NewUUID(),
				QuestionType:    qType,
				Prompt:          strings.TrimSpace(it.Prompt),
				Explanation:     strings.TrimSpace(it.Explanation),
				Difficulty:      diff,
				ExamStage:       stage,
				IsPYQ:           it.IsPYQ,
				PYQYear:         it.PYQYear,
				SourceReference: strings.TrimSpace(it.SourceReference),
				Marks:           2.0,
				NegativeMarks:   0.66,
				IsPublished:     true,
				CreatedBy:       &userID,
			}
			if err := tx.Create(q).Error; err != nil {
				return err
			}
			corrSet := make(map[int]bool, len(it.CorrectIndices))
			for _, idx := range it.CorrectIndices {
				corrSet[idx] = true
			}
			for i, optText := range it.Options {
				lbl := string(rune('A' + i))
				if err := tx.Create(&models.QuestionOption{
					ID:          models.NewUUID(),
					QuestionID:  q.ID,
					OptionLabel: lbl,
					OptionText:  strings.TrimSpace(optText),
					IsCorrect:   corrSet[i],
					SortOrder:   i,
				}).Error; err != nil {
					return err
				}
			}
			if tc := strings.TrimSpace(it.TopicCode); tc != "" {
				var topic models.SyllabusTopic
				if err := tx.Where("code = ?", tc).First(&topic).Error; err == nil {
					if err := tx.Create(&models.QuestionTopicMapping{
						ID:         models.NewUUID(),
						QuestionID: q.ID,
						TopicID:    topic.ID,
					}).Error; err != nil {
						return err
					}
				} else if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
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
	for rowIdx, row := range records[1:] {
		if len(row) < 8 {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", fmt.Sprintf("CSV row %d: expected at least 8 columns", rowIdx+2)))
			return
		}
		prompt := strings.TrimSpace(row[1])
		opts := []string{
			strings.TrimSpace(row[2]),
			strings.TrimSpace(row[3]),
			strings.TrimSpace(row[4]),
			strings.TrimSpace(row[5]),
		}
		if prompt == "" {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", fmt.Sprintf("CSV row %d: prompt is required", rowIdx+2)))
			return
		}
		for optIdx, opt := range opts {
			if opt == "" {
				middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", fmt.Sprintf("CSV row %d: option %c is required", rowIdx+2, 'A'+optIdx)))
				return
			}
		}
		corrRaw := strings.TrimSpace(row[6])
		if corrRaw == "" {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", fmt.Sprintf("CSV row %d: correct_index is required", rowIdx+2)))
			return
		}
		corrIdx, err := strconv.Atoi(corrRaw)
		if err != nil || corrIdx < 0 || corrIdx >= len(opts) {
			middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_csv", fmt.Sprintf("CSV row %d: invalid correct_index %q", rowIdx+2, corrRaw)))
			return
		}
		isPYQ := strings.EqualFold(strings.TrimSpace(safeCol(row, 9)), "true")
		var pyqYear *int
		if y, err := strconv.Atoi(strings.TrimSpace(safeCol(row, 10))); err == nil && y > 1990 {
			pyqYear = &y
		}
		items = append(items, ImportQuestionItem{
			TopicCode:       strings.TrimSpace(row[0]),
			Prompt:          prompt,
			Options:         opts,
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
			for i, opt := range it.Options {
				lbl := string(rune('A' + i))
				if err := tx.Create(&models.QuestionOption{
					ID:          models.NewUUID(),
					QuestionID:  q.ID,
					OptionLabel: lbl,
					OptionText:  opt,
					IsCorrect:   len(it.CorrectIndices) > 0 && it.CorrectIndices[0] == i,
					SortOrder:   i,
				}).Error; err != nil {
					return err
				}
			}
			if it.TopicCode != "" {
				var t models.SyllabusTopic
				if err := tx.Where("code = ?", it.TopicCode).First(&t).Error; err == nil {
					if err := tx.Create(&models.QuestionTopicMapping{
						ID:         models.NewUUID(),
						QuestionID: q.ID,
						TopicID:    t.ID,
					}).Error; err != nil {
						return err
					}
				} else if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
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
	input.TopicID = strings.TrimSpace(input.TopicID)
	input.Slug = strings.TrimSpace(input.Slug)
	input.Title = strings.TrimSpace(input.Title)
	if input.TopicID == "" || input.Title == "" || input.Slug == "" {
		middleware.WriteError(w, middleware.NewAppError(http.StatusBadRequest, "invalid_chapter", "topic_id, slug, and title are required"))
		return
	}
	objBytes, err := json.Marshal(input.LearningObjectives)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	if len(input.LearningObjectives) == 0 {
		objBytes = []byte("[]")
	}

	var ch models.Chapter
	err = h.db.Transaction(func(tx *gorm.DB) error {
		var topic models.SyllabusTopic
		if err := tx.Where("id = ?", input.TopicID).First(&topic).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return middleware.NewAppError(http.StatusNotFound, "topic_not_found", "Syllabus topic not found")
			}
			return err
		}

		err := tx.Where("topic_id = ?", input.TopicID).First(&ch).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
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
			if err := tx.Create(&ch).Error; err != nil {
				if isDuplicateKeyError(err) {
					return middleware.NewAppError(http.StatusConflict, "chapter_slug_exists", "A chapter with this slug already exists")
				}
				return err
			}
		} else if err != nil {
			return err
		} else {
			updates := map[string]any{
				"slug":                     input.Slug,
				"title":                    input.Title,
				"short_intro":              input.ShortIntro,
				"historical_background":    input.HistoricalBackground,
				"conceptual_explanation":   input.ConceptualExplanation,
				"learning_objectives_json": string(objBytes),
				"prelims_notes":            input.PrelimsNotes,
				"mains_dimensions":         input.MainsDimensions,
				"is_published":             input.IsPublished,
			}
			if strings.TrimSpace(input.Difficulty) != "" {
				updates["difficulty"] = input.Difficulty
			}
			if input.EstimatedMinutes > 0 {
				updates["estimated_minutes"] = input.EstimatedMinutes
			}
			if err := tx.Model(&ch).Updates(updates).Error; err != nil {
				if isDuplicateKeyError(err) {
					return middleware.NewAppError(http.StatusConflict, "chapter_slug_exists", "A chapter with this slug already exists")
				}
				return err
			}
			if err := tx.Where("id = ?", ch.ID).First(&ch).Error; err != nil {
				return err
			}
		}

		var latestVersion models.ContentVersion
		nextVersion := 1
		if err := tx.Where("entity_type = ? AND entity_id = ?", "chapter", ch.ID).
			Order("version_number DESC").
			First(&latestVersion).Error; err == nil {
			nextVersion = latestVersion.VersionNumber + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		return tx.Create(&models.ContentVersion{
			ID:            models.NewUUID(),
			EntityType:    "chapter",
			EntityID:      ch.ID,
			VersionNumber: nextVersion,
			Status:        "published",
			ChangedBy:     &userID,
			ChangeSummary: "Updated via admin studio",
		}).Error
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}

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

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
