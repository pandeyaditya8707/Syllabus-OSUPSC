package chapters

import (
	"encoding/json"
	"errors"
	"net/http"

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

type ChapterDetailResponse struct {
	Chapter         models.Chapter           `json:"chapter"`
	Topic           models.SyllabusTopic     `json:"topic"`
	Subject         models.SyllabusSubject   `json:"subject"`
	Papers          []models.SyllabusPaper   `json:"papers"`
	Sections        []models.ChapterSection  `json:"sections"`
	Resources       []models.LearningResource `json:"resources"`
	Progress        *models.TopicProgress    `json:"progress,omitempty"`
	RevisionHistory []models.RevisionHistory `json:"revision_history"`
	PersonalNotes   []models.UserNote        `json:"personal_notes"`
	Questions       []models.Question        `json:"practice_questions"`
	BookmarkedIDs   []string                 `json:"bookmarked_ids"`
}

func (s *Service) GetByTopicOrSlug(userID, key string) (*ChapterDetailResponse, error) {
	var chapter models.Chapter
	err := s.db.Where("id = ? OR topic_id = ? OR slug = ?", key, key, key).First(&chapter).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "chapter_not_found", "Chapter learning module not found")
		}
		return nil, err
	}

	var topic models.SyllabusTopic
	if err := s.db.Where("id = ?", chapter.TopicID).First(&topic).Error; err != nil {
		return nil, err
	}

	var subject models.SyllabusSubject
	_ = s.db.Where("id = ?", topic.SubjectID).First(&subject).Error

	var mappings []models.TopicPaperMapping
	_ = s.db.Where("topic_id = ?", topic.ID).Find(&mappings).Error
	papers := make([]models.SyllabusPaper, 0)
	if len(mappings) > 0 {
		pids := make([]string, 0, len(mappings))
		for _, m := range mappings {
			pids = append(pids, m.PaperID)
		}
		_ = s.db.Where("id IN ?", pids).Find(&papers).Error
	}

	sections := make([]models.ChapterSection, 0)
	_ = s.db.Where("chapter_id = ?", chapter.ID).Order("sort_order ASC").Find(&sections).Error

	var resMappings []models.TopicResourceMapping
	_ = s.db.Where("topic_id = ?", topic.ID).Order("priority ASC").Find(&resMappings).Error
	resources := make([]models.LearningResource, 0)
	if len(resMappings) > 0 {
		rids := make([]string, 0, len(resMappings))
		for _, rm := range resMappings {
			rids = append(rids, rm.ResourceID)
		}
		_ = s.db.Where("id IN ? AND (user_id IS NULL OR user_id = ?)", rids, userID).Find(&resources).Error
	}

	var progress models.TopicProgress
	var progPtr *models.TopicProgress
	if err := s.db.Where("user_id = ? AND topic_id = ?", userID, topic.ID).First(&progress).Error; err == nil {
		progPtr = &progress
	}

	revHist := make([]models.RevisionHistory, 0)
	_ = s.db.Where("user_id = ? AND topic_id = ?", userID, topic.ID).Order("completed_at DESC").Find(&revHist).Error

	notes := make([]models.UserNote, 0)
	_ = s.db.Where("user_id = ? AND (topic_id = ? OR chapter_id = ?)", userID, topic.ID, chapter.ID).Order("updated_at DESC").Find(&notes).Error

	var qtm []models.QuestionTopicMapping
	_ = s.db.Where("topic_id = ?", topic.ID).Find(&qtm).Error
	questions := make([]models.Question, 0)
	if len(qtm) > 0 {
		qids := make([]string, 0, len(qtm))
		for _, m := range qtm {
			qids = append(qids, m.QuestionID)
		}
		_ = s.db.Where("id IN ? AND is_published = ?", qids, true).Find(&questions).Error
	}

	var bookmarks []models.Bookmark
	_ = s.db.Where("user_id = ? AND ((entity_type = 'chapter' AND entity_id = ?) OR entity_type = 'section')", userID, chapter.ID).Find(&bookmarks).Error
	bIDs := make([]string, 0, len(bookmarks))
	for _, b := range bookmarks {
		bIDs = append(bIDs, b.EntityID)
	}

	return &ChapterDetailResponse{
		Chapter:         chapter,
		Topic:           topic,
		Subject:         subject,
		Papers:          papers,
		Sections:        sections,
		Resources:       resources,
		Progress:        progPtr,
		RevisionHistory: revHist,
		PersonalNotes:   notes,
		Questions:       questions,
		BookmarkedIDs:   bIDs,
	}, nil
}

type AttachResourceInput struct {
	Title          string `json:"title"`
	ResourceType   string `json:"resource_type"`
	AuthorOrSource string `json:"author_or_source"`
	URL            string `json:"url"`
	Description    string `json:"description"`
}

func (s *Service) AttachResource(userID, topicID string, input AttachResourceInput) (*models.LearningResource, error) {
	if input.Title == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_title", "Resource title is required")
	}
	if input.ResourceType == "" {
		input.ResourceType = "external_link"
	}
	res := &models.LearningResource{
		ID:             models.NewUUID(),
		UserID:         &userID,
		Title:          input.Title,
		ResourceType:   input.ResourceType,
		AuthorOrSource: input.AuthorOrSource,
		URL:            input.URL,
		Description:    input.Description,
		IsOfficial:     false,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(res).Error; err != nil {
			return err
		}
		return tx.Create(&models.TopicResourceMapping{
			ID:         models.NewUUID(),
			TopicID:    topicID,
			ResourceID: res.ID,
			Priority:   10,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

type SectionActionInput struct {
	SectionID string `json:"section_id"`
	Completed *bool  `json:"completed"`
	Highlight string `json:"highlight"`
}

func (s *Service) UpdateSectionState(userID, topicID string, input SectionActionInput) (*models.TopicProgress, error) {
	var prog models.TopicProgress
	err := s.db.Where("user_id = ? AND topic_id = ?", userID, topicID).First(&prog).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		prog = models.TopicProgress{
			ID:                    models.NewUUID(),
			UserID:                userID,
			TopicID:               topicID,
			Status:                "reading",
			CompletedSectionsJSON: "[]",
			HighlightsJSON:        "[]",
		}
		if err := s.db.Create(&prog).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	var completed []string
	_ = json.Unmarshal([]byte(prog.CompletedSectionsJSON), &completed)
	if input.Completed != nil && input.SectionID != "" {
		set := map[string]bool{}
		for _, id := range completed {
			set[id] = true
		}
		if *input.Completed {
			set[input.SectionID] = true
		} else {
			delete(set, input.SectionID)
		}
		completed = make([]string, 0, len(set))
		for id := range set {
			completed = append(completed, id)
		}
	}

	var highlights []string
	_ = json.Unmarshal([]byte(prog.HighlightsJSON), &highlights)
	if input.Highlight != "" {
		highlights = append(highlights, input.Highlight)
	}

	// Calculate completion percentage based on chapter sections
	var chapter models.Chapter
	var totalSections int64
	if err := s.db.Where("topic_id = ?", topicID).First(&chapter).Error; err == nil {
		_ = s.db.Model(&models.ChapterSection{}).Where("chapter_id = ?", chapter.ID).Count(&totalSections).Error
	}

	pct := prog.CompletionPercent
	if totalSections > 0 {
		pct = int(float64(len(completed)) * 100.0 / float64(totalSections))
		if pct > 100 {
			pct = 100
		}
	}
	status := prog.Status
	if status == "not_started" && (len(completed) > 0 || input.Highlight != "") {
		status = "reading"
	}
	if totalSections > 0 && len(completed) >= int(totalSections) && status == "reading" {
		status = "read"
	}

	compBytes, _ := json.Marshal(completed)
	hlBytes, _ := json.Marshal(highlights)
	if err := s.db.Model(&prog).Updates(map[string]any{
		"completed_sections_json": string(compBytes),
		"highlights_json":         string(hlBytes),
		"completion_percent":      pct,
		"status":                  status,
	}).Error; err != nil {
		return nil, err
	}
	_ = s.db.Where("id = ?", prog.ID).First(&prog).Error
	return &prog, nil
}
