package syllabus

import (
	"errors"
	"net/http"
	"strings"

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

type TopicWithProgress struct {
	models.SyllabusTopic
	PaperIDs          []string              `json:"paper_ids"`
	PaperCodes        []string              `json:"paper_codes"`
	SubjectName       string                `json:"subject_name"`
	HasChapter        bool                  `json:"has_chapter"`
	ChapterSlug       string                `json:"chapter_slug,omitempty"`
	Progress          *models.TopicProgress `json:"progress,omitempty"`
	Children          []*TopicWithProgress  `json:"children,omitempty"`
	PrerequisiteIDs   []string              `json:"prerequisite_ids,omitempty"`
}

type SubjectNode struct {
	models.SyllabusSubject
	TotalTopics     int                  `json:"total_topics"`
	CompletedTopics int                  `json:"completed_topics"`
	ProgressPercent float64              `json:"progress_percent"`
	Topics          []*TopicWithProgress `json:"topics"`
}

type PaperNode struct {
	models.SyllabusPaper
	StageCode       string        `json:"stage_code"`
	StageName       string        `json:"stage_name"`
	TotalTopics     int           `json:"total_topics"`
	CompletedTopics int           `json:"completed_topics"`
	ProgressPercent float64       `json:"progress_percent"`
	Subjects        []SubjectNode `json:"subjects,omitempty"`
}

type StageNode struct {
	models.ExaminationStage
	Papers []PaperNode `json:"papers"`
}

type SyllabusTreeResponse struct {
	Version *models.SyllabusVersion `json:"version"`
	Stages  []StageNode             `json:"stages"`
	Subjects []SubjectNode          `json:"subjects"`
}

type TopicQuery struct {
	Search     string
	StageCode  string
	PaperID    string
	SubjectID  string
	Status     string
	Difficulty string
}

func (s *Service) GetFullSyllabus(userID string, q TopicQuery) (*SyllabusTreeResponse, error) {
	var version models.SyllabusVersion
	if err := s.db.Where("is_active = ?", true).First(&version).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "syllabus_not_found", "No active syllabus version found")
	}

	var stages []models.ExaminationStage
	if err := s.db.Where("version_id = ?", version.ID).Order("sort_order ASC").Find(&stages).Error; err != nil {
		return nil, err
	}

	var papers []models.SyllabusPaper
	if err := s.db.Order("sort_order ASC").Find(&papers).Error; err != nil {
		return nil, err
	}

	var subjects []models.SyllabusSubject
	if err := s.db.Order("sort_order ASC").Find(&subjects).Error; err != nil {
		return nil, err
	}

	var topics []models.SyllabusTopic
	if err := s.db.Order("sort_order ASC, title ASC").Find(&topics).Error; err != nil {
		return nil, err
	}

	var mappings []models.TopicPaperMapping
	if err := s.db.Find(&mappings).Error; err != nil {
		return nil, err
	}

	var chapters []models.Chapter
	_ = s.db.Select("id, topic_id, slug").Find(&chapters).Error
	chapterByTopic := make(map[string]string, len(chapters))
	for _, c := range chapters {
		chapterByTopic[c.TopicID] = c.Slug
	}

	var prereqs []models.TopicPrerequisite
	_ = s.db.Find(&prereqs).Error
	prereqMap := make(map[string][]string)
	for _, pr := range prereqs {
		prereqMap[pr.TopicID] = append(prereqMap[pr.TopicID], pr.PrerequisiteTopicID)
	}

	progressMap := make(map[string]*models.TopicProgress)
	if userID != "" {
		var progs []models.TopicProgress
		if err := s.db.Where("user_id = ?", userID).Find(&progs).Error; err == nil {
			for i := range progs {
				p := progs[i]
				progressMap[p.TopicID] = &p
			}
		}
	}

	paperMap := make(map[string]models.SyllabusPaper, len(papers))
	stageByID := make(map[string]models.ExaminationStage, len(stages))
	for _, st := range stages {
		stageByID[st.ID] = st
	}
	for _, p := range papers {
		paperMap[p.ID] = p
	}

	subjectMap := make(map[string]models.SyllabusSubject, len(subjects))
	for _, sub := range subjects {
		subjectMap[sub.ID] = sub
	}

	topicPapers := make(map[string][]string)
	topicPaperCodes := make(map[string][]string)
	paperTopicIDs := make(map[string]map[string]bool)
	for _, m := range mappings {
		topicPapers[m.TopicID] = append(topicPapers[m.TopicID], m.PaperID)
		if p, ok := paperMap[m.PaperID]; ok {
			topicPaperCodes[m.TopicID] = append(topicPaperCodes[m.TopicID], p.Code)
		}
		if paperTopicIDs[m.PaperID] == nil {
			paperTopicIDs[m.PaperID] = make(map[string]bool)
		}
		paperTopicIDs[m.PaperID][m.TopicID] = true
	}

	searchLower := strings.ToLower(strings.TrimSpace(q.Search))

	// Build topic DTO map and filter
	nodeByID := make(map[string]*TopicWithProgress, len(topics))
	for _, t := range topics {
		subName := ""
		if sub, ok := subjectMap[t.SubjectID]; ok {
			subName = sub.Name
		}
		slug, hasChap := chapterByTopic[t.ID]
		nodeByID[t.ID] = &TopicWithProgress{
			SyllabusTopic:   t,
			PaperIDs:        topicPapers[t.ID],
			PaperCodes:      topicPaperCodes[t.ID],
			SubjectName:     subName,
			HasChapter:      hasChap,
			ChapterSlug:     slug,
			Progress:        progressMap[t.ID],
			PrerequisiteIDs: prereqMap[t.ID],
		}
	}

	matchesFilter := func(n *TopicWithProgress) bool {
		if q.SubjectID != "" && n.SubjectID != q.SubjectID {
			return false
		}
		if q.Difficulty != "" && n.Difficulty != q.Difficulty {
			return false
		}
		if q.PaperID != "" {
			if !paperTopicIDs[q.PaperID][n.ID] {
				return false
			}
		}
		if q.StageCode != "" {
			matchedStage := false
			for _, pid := range n.PaperIDs {
				if p, ok := paperMap[pid]; ok {
					if st, ok2 := stageByID[p.StageID]; ok2 && strings.EqualFold(st.Code, q.StageCode) {
						matchedStage = true
						break
					}
				}
			}
			if !matchedStage {
				return false
			}
		}
		if q.Status != "" {
			st := "not_started"
			if n.Progress != nil {
				st = n.Progress.Status
			}
			if q.Status == "weak" {
				if n.Progress == nil || !n.Progress.IsWeak {
					return false
				}
			} else if st != q.Status {
				return false
			}
		}
		if searchLower != "" {
			hay := strings.ToLower(n.Title + " " + n.Description + " " + n.Code + " " + n.SubjectName)
			if !strings.Contains(hay, searchLower) {
				return false
			}
		}
		return true
	}

	// Build hierarchical subject nodes
	subjectNodes := make([]SubjectNode, 0, len(subjects))
	for _, sub := range subjects {
		sn := SubjectNode{
			SyllabusSubject: sub,
			Topics:          []*TopicWithProgress{},
		}
		var roots []*TopicWithProgress
		childrenByParent := make(map[string][]*TopicWithProgress)

		for _, t := range topics {
			if t.SubjectID != sub.ID {
				continue
			}
			n := nodeByID[t.ID]
			sn.TotalTopics++
			if n.Progress != nil && (n.Progress.Status == "read" || n.Progress.Status == "notes_ready" || n.Progress.Status == "practiced" || n.Progress.Status == "mastered" || n.Progress.CompletionPercent >= 100) {
				sn.CompletedTopics++
			}
			if t.ParentTopicID == nil || *t.ParentTopicID == "" {
				roots = append(roots, n)
			} else {
				childrenByParent[*t.ParentTopicID] = append(childrenByParent[*t.ParentTopicID], n)
			}
		}

		var attach func(node *TopicWithProgress) bool
		attach = func(node *TopicWithProgress) bool {
			kids := childrenByParent[node.ID]
			keptKids := make([]*TopicWithProgress, 0)
			for _, k := range kids {
				if attach(k) {
					keptKids = append(keptKids, k)
				}
			}
			node.Children = keptKids
			return matchesFilter(node) || len(keptKids) > 0
		}

		for _, r := range roots {
			if attach(r) {
				sn.Topics = append(sn.Topics, r)
			}
		}
		if sn.TotalTopics > 0 {
			sn.ProgressPercent = float64(sn.CompletedTopics) * 100.0 / float64(sn.TotalTopics)
		}
		// If filtering by subject/search/paper, omit empty subjects
		hasAnyFilter := searchLower != "" || q.StageCode != "" || q.PaperID != "" || q.SubjectID != "" || q.Status != "" || q.Difficulty != ""
		if !hasAnyFilter || len(sn.Topics) > 0 {
			subjectNodes = append(subjectNodes, sn)
		}
	}

	// Build stages & papers aggregation
	stageNodes := make([]StageNode, 0, len(stages))
	for _, st := range stages {
		stn := StageNode{
			ExaminationStage: st,
			Papers:           []PaperNode{},
		}
		for _, p := range papers {
			if p.StageID != st.ID {
				continue
			}
			pn := PaperNode{
				SyllabusPaper: p,
				StageCode:     st.Code,
				StageName:     st.Name,
			}
			tset := paperTopicIDs[p.ID]
			for tid := range tset {
				pn.TotalTopics++
				if pr, ok := progressMap[tid]; ok && (pr.Status == "read" || pr.Status == "notes_ready" || pr.Status == "practiced" || pr.Status == "mastered" || pr.CompletionPercent >= 100) {
					pn.CompletedTopics++
				}
			}
			if pn.TotalTopics > 0 {
				pn.ProgressPercent = float64(pn.CompletedTopics) * 100.0 / float64(pn.TotalTopics)
			}
			stn.Papers = append(stn.Papers, pn)
		}
		stageNodes = append(stageNodes, stn)
	}

	return &SyllabusTreeResponse{
		Version:  &version,
		Stages:   stageNodes,
		Subjects: subjectNodes,
	}, nil
}

func (s *Service) ListPapers(userID string) ([]PaperNode, error) {
	tree, err := s.GetFullSyllabus(userID, TopicQuery{})
	if err != nil {
		return nil, err
	}
	var out []PaperNode
	for _, st := range tree.Stages {
		out = append(out, st.Papers...)
	}
	return out, nil
}

func (s *Service) ListSubjects(userID string) ([]SubjectNode, error) {
	tree, err := s.GetFullSyllabus(userID, TopicQuery{})
	if err != nil {
		return nil, err
	}
	return tree.Subjects, nil
}

func (s *Service) ListTopics(userID string, q TopicQuery) ([]*TopicWithProgress, error) {
	tree, err := s.GetFullSyllabus(userID, q)
	if err != nil {
		return nil, err
	}
	var flat []*TopicWithProgress
	var walk func(nodes []*TopicWithProgress)
	walk = func(nodes []*TopicWithProgress) {
		for _, n := range nodes {
			flat = append(flat, n)
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	for _, sub := range tree.Subjects {
		walk(sub.Topics)
	}
	return flat, nil
}

func (s *Service) GetTopic(userID, topicID string) (*TopicWithProgress, error) {
	var t models.SyllabusTopic
	if err := s.db.Where("id = ?", topicID).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "topic_not_found", "Syllabus topic not found")
		}
		return nil, err
	}
	var sub models.SyllabusSubject
	_ = s.db.Where("id = ?", t.SubjectID).First(&sub).Error

	var mappings []models.TopicPaperMapping
	_ = s.db.Where("topic_id = ?", topicID).Find(&mappings).Error
	paperIDs := make([]string, 0, len(mappings))
	paperCodes := make([]string, 0, len(mappings))
	for _, m := range mappings {
		paperIDs = append(paperIDs, m.PaperID)
		var p models.SyllabusPaper
		if err := s.db.Where("id = ?", m.PaperID).First(&p).Error; err == nil {
			paperCodes = append(paperCodes, p.Code)
		}
	}

	var ch models.Chapter
	hasChap := false
	slug := ""
	if err := s.db.Where("topic_id = ?", topicID).First(&ch).Error; err == nil {
		hasChap = true
		slug = ch.Slug
	}

	var prog models.TopicProgress
	var progPtr *models.TopicProgress
	if userID != "" {
		if err := s.db.Where("user_id = ? AND topic_id = ?", userID, topicID).First(&prog).Error; err == nil {
			progPtr = &prog
		}
	}

	var prereqs []models.TopicPrerequisite
	_ = s.db.Where("topic_id = ?", topicID).Find(&prereqs).Error
	prereqIDs := make([]string, 0, len(prereqs))
	for _, pr := range prereqs {
		prereqIDs = append(prereqIDs, pr.PrerequisiteTopicID)
	}

	return &TopicWithProgress{
		SyllabusTopic:   t,
		PaperIDs:        paperIDs,
		PaperCodes:      paperCodes,
		SubjectName:     sub.Name,
		HasChapter:      hasChap,
		ChapterSlug:     slug,
		Progress:        progPtr,
		PrerequisiteIDs: prereqIDs,
	}, nil
}

func (s *Service) GetTopicResources(userID, topicID string) ([]models.LearningResource, error) {
	var mappings []models.TopicResourceMapping
	if err := s.db.Where("topic_id = ?", topicID).Order("priority ASC").Find(&mappings).Error; err != nil {
		return nil, err
	}
	resIDs := make([]string, 0, len(mappings))
	for _, m := range mappings {
		resIDs = append(resIDs, m.ResourceID)
	}
	var resources []models.LearningResource
	if len(resIDs) > 0 {
		if err := s.db.Where("id IN ? AND (user_id IS NULL OR user_id = ?)", resIDs, userID).Find(&resources).Error; err != nil {
			return nil, err
		}
	}
	return resources, nil
}
