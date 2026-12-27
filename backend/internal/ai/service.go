package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db         *gorm.DB
	provider   Provider
	evalInFlight sync.Map
}

func NewService(db *gorm.DB, provider Provider) *Service {
	return &Service{db: db, provider: provider}
}

func (s *Service) Provider() Provider {
	return s.provider
}

type ChatInput struct {
	Query   string `json:"query"`
	TopicID string `json:"topic_id,omitempty"`
}

type ChatResponse struct {
	Answer           string   `json:"answer"`
	UsedAI           bool     `json:"used_ai"`
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	FallbackReason   string   `json:"fallback_reason,omitempty"`
	SuggestedActions []string `json:"suggested_actions,omitempty"`
}

type PlanRecommendationInput struct {
	Reason string `json:"reason"`
}

type AIPlanAdvice struct {
	Summary            string   `json:"summary"`
	PrioritySubjectIDs []string `json:"priority_subject_ids,omitempty"`
	PriorityTopicIDs   []string `json:"priority_topic_ids"`
	AllSubjectsDaily   bool     `json:"all_subjects_daily,omitempty"`
	Tradeoffs          []string `json:"tradeoffs"`
	SuggestedStrategy  string   `json:"suggested_strategy"`
	UsedAI             bool     `json:"used_ai"`
	FallbackReason     string   `json:"fallback_reason,omitempty"`
}

type GenerateQuestionsInput struct {
	TopicID string `json:"topic_id"`
	Count   int    `json:"count"`
}

type GeneratedQuestion struct {
	Prompt      string   `json:"prompt"`
	Options     []string `json:"options"`
	CorrectIdx  int      `json:"correct_index"`
	Explanation string   `json:"explanation"`
	Note        string   `json:"note"`
}

type GenerateQuestionsResponse struct {
	TopicTitle     string              `json:"topic_title"`
	UsedAI         bool                `json:"used_ai"`
	FallbackReason string              `json:"fallback_reason,omitempty"`
	Questions      []GeneratedQuestion `json:"questions"`
}

type AnswerPromptInput struct {
	PaperID string `json:"paper_id,omitempty"`
	TopicID string `json:"topic_id,omitempty"`
	Words   int    `json:"words,omitempty"`
}

type AnswerPromptResponse struct {
	Question  string `json:"question"`
	PaperName string `json:"paper_name,omitempty"`
	TopicName string `json:"topic_name,omitempty"`
	Words     int    `json:"words"`
	Model     string `json:"model"`
}

func (s *Service) Chat(ctx context.Context, userID string, input ChatInput) (*ChatResponse, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "empty_query", "Query cannot be empty")
	}
	if utf8.RuneCountInString(query) > 4000 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "query_too_long", "Query must not exceed 4000 characters")
	}
	if s.provider == nil || !s.provider.IsEnabled() {
		s.logRun(userID, "chat", query, "{}", "error", "AI provider is disabled", 0)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_disabled", "AI service is currently disabled.")
	}

	contextSummary := s.buildMinimalContext(userID, query, input.TopicID)
	systemPrompt := `You are SyllabusOS AI Engine, a live UPSC Civil Services Examination mentor.
Use ONLY the student's real database context provided below and verified constitutional/UPSC syllabus facts.
Do not invent fake PYQs, fake statistics, or static boilerplate. Be concise, direct, and actionable.`

	userPrompt := fmt.Sprintf("Live Student Context:\n%s\n\nStudent Question: %s", contextSummary, query)

	start := time.Now()
	ans, err := s.provider.Chat(ctx, systemPrompt, userPrompt, false)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		errMsg := truncateErrorText(err.Error(), 300)
		s.logRun(userID, "chat", query, "{}", "error", errMsg, latency)
		slog.Warn("ai chat failed", "user_id", userID, "error", errMsg)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_unavailable", "AI service is temporarily unavailable; please retry.")
	}

	s.logRun(userID, "chat", query, ans, "success", "", latency)
	return &ChatResponse{
		Answer:   ans,
		UsedAI:   true,
		Provider: s.provider.Name(),
		Model:    s.provider.ModelName(),
	}, nil
}

func (s *Service) RecommendPlan(ctx context.Context, userID string, reason string) (*AIPlanAdvice, error) {
	var overdueTasks []models.PlanTask
	today := time.Now().UTC().Format("2006-01-02")
	_ = s.db.Where("user_id = ? AND scheduled_date < ? AND status IN ('pending', 'overdue')", userID, today).
		Limit(20).Find(&overdueTasks).Error

	var weakProgs []models.TopicProgress
	_ = s.db.Where("user_id = ? AND is_weak = ?", userID, true).Limit(15).Find(&weakProgs).Error

	var dueRevs []models.RevisionSchedule
	_ = s.db.Where("user_id = ? AND status IN ('due', 'overdue')", userID).Limit(15).Find(&dueRevs).Error

	var goal models.ExamGoal
	_ = s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error

	var pref models.UserPreference
	_ = s.db.Where("user_id = ?", userID).First(&pref).Error

	var subjects []models.SyllabusSubject
	_ = s.db.Order("sort_order ASC, name ASC").Find(&subjects).Error
	subjectList := make([]map[string]string, 0, len(subjects))
	for _, sb := range subjects {
		subjectList = append(subjectList, map[string]string{
			"id":   sb.ID,
			"name": sb.Name,
			"code": sb.Code,
		})
	}

	var pendingTopics []models.SyllabusTopic
	_ = s.db.Where("node_type != ?", "subtopic").Order("priority_weight DESC, sort_order ASC").Limit(50).Find(&pendingTopics).Error
	topicList := make([]map[string]string, 0, len(pendingTopics))
	for _, tp := range pendingTopics {
		topicList = append(topicList, map[string]string{
			"id":         tp.ID,
			"title":      tp.Title,
			"subject_id": tp.SubjectID,
		})
	}

	weakIDs := make([]string, 0, len(weakProgs))
	for _, w := range weakProgs {
		weakIDs = append(weakIDs, w.TopicID)
	}

	ctxMap := map[string]any{
		"target_attempt":       goal.TargetAttempt,
		"exam_date":            goal.TargetExamDate,
		"daily_hours":          goal.DailyHours,
		"ai_readiness_score":   pref.AIReadinessScore,
		"preparation_stage":    pref.PreparationStage,
		"overdue_tasks_count":  len(overdueTasks),
		"due_revisions_count":  len(dueRevs),
		"weak_topics_count":    len(weakProgs),
		"weak_topic_ids":       weakIDs,
		"subjects":             subjectList,
		"topics":               topicList,
		"user_prompt":          reason,
	}
	ctxBytes, _ := json.Marshal(ctxMap)

	var errMsg string
	if s.provider != nil && s.provider.IsEnabled() {
		sys := `You are the SyllabusOS adaptive planner AI engine. Analyze the live student context AND the student's natural-language planning request ("user_prompt"). Return STRICT JSON matching:
{"summary": string, "priority_subject_ids": string[], "priority_topic_ids": string[], "all_subjects_daily": boolean, "tradeoffs": string[], "suggested_strategy": string}.
Rules:
- Put requested starting/priority subjects FIRST in priority_subject_ids using ONLY exact IDs from subjects.
- Set all_subjects_daily to true if the student asks to study all/multiple subjects every day or rotate daily.
- priority_topic_ids must contain ONLY exact IDs from topics or weak_topic_ids.`
		usr := fmt.Sprintf("Live Student Context: %s", string(ctxBytes))

		start := time.Now()
		raw, err := s.provider.Chat(ctx, sys, usr, true)
		latency := time.Since(start).Milliseconds()
		if err == nil {
			var parsed AIPlanAdvice
			if jsonErr := json.Unmarshal([]byte(raw), &parsed); jsonErr == nil && parsed.Summary != "" {
				filteredTopics := make([]string, 0)
				for _, tid := range parsed.PriorityTopicIDs {
					var cnt int64
					if s.db.Model(&models.SyllabusTopic{}).Where("id = ?", tid).Count(&cnt).Error == nil && cnt > 0 {
						filteredTopics = append(filteredTopics, tid)
					}
				}
				filteredSubjects := make([]string, 0)
				seenSub := make(map[string]bool)
				for _, sid := range parsed.PrioritySubjectIDs {
					if seenSub[sid] {
						continue
					}
					var cnt int64
					if s.db.Model(&models.SyllabusSubject{}).Where("id = ?", sid).Count(&cnt).Error == nil && cnt > 0 {
						filteredSubjects = append(filteredSubjects, sid)
						seenSub[sid] = true
					}
				}
				parsed.PriorityTopicIDs = filteredTopics
				parsed.PrioritySubjectIDs = filteredSubjects
				parsed.UsedAI = true
				s.logRun(userID, "plan_recommendation", reason, raw, "success", "", latency)
				return &parsed, nil
			}
			s.logRun(userID, "plan_recommendation", reason, raw, "error", "invalid JSON returned by AI provider", latency)
			errMsg = "AI service returned an invalid response; please retry."
		} else {
			internalErr := truncateErrorText(err.Error(), 300)
			s.logRun(userID, "plan_recommendation", reason, "{}", "error", internalErr, latency)
			slog.Warn("ai plan recommendation failed", "user_id", userID, "error", internalErr)
			errMsg = "AI service is temporarily unavailable; please retry."
		}
	} else {
		errMsg = "AI service is disabled or unconfigured."
	}

	// Return factual numeric scheduling metadata without static canned AI prose
	return &AIPlanAdvice{
		Summary:           "",
		PriorityTopicIDs:  weakIDs,
		Tradeoffs:         []string{},
		SuggestedStrategy: "",
		UsedAI:            false,
		FallbackReason:    errMsg,
	}, nil
}

func (s *Service) GenerateQuestions(ctx context.Context, userID string, input GenerateQuestionsInput) (*GenerateQuestionsResponse, error) {
	if input.TopicID == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_topic_id", "topic_id is required")
	}
	if input.Count <= 0 || input.Count > 10 {
		input.Count = 5
	}
	var topic models.SyllabusTopic
	if err := s.db.Where("id = ?", input.TopicID).First(&topic).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "topic_not_found", "Syllabus topic not found")
	}

	if s.provider == nil || !s.provider.IsEnabled() {
		s.logRun(userID, "generate_questions", topic.Title, "{}", "error", "AI provider is disabled", 0)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_disabled", "AI service is currently disabled.")
	}

	sys := `You generate UPSC Prelims style conceptual practice MCQs. Return STRICT JSON:
{"questions":[{"prompt":"...","options":["A","B","C","D"],"correct_index":0,"explanation":"..."}]}.
Never claim generated questions are official UPSC PYQs.`
	usr := fmt.Sprintf("Generate %d conceptual UPSC Prelims MCQs on topic: %s (%s).", input.Count, topic.Title, topic.Description)
	start := time.Now()
	raw, err := s.provider.Chat(ctx, sys, usr, true)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		errMsg := truncateErrorText(err.Error(), 300)
		s.logRun(userID, "generate_questions", topic.Title, "{}", "error", errMsg, latency)
		slog.Warn("ai generate questions failed", "user_id", userID, "topic_id", input.TopicID, "error", errMsg)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_unavailable", "AI service is temporarily unavailable; please retry.")
	}

	var parsed struct {
		Questions []GeneratedQuestion `json:"questions"`
	}
	if jsonErr := json.Unmarshal([]byte(raw), &parsed); jsonErr != nil || len(parsed.Questions) == 0 {
		s.logRun(userID, "generate_questions", topic.Title, raw, "error", "invalid JSON from AI provider", latency)
		return nil, middleware.NewAppError(http.StatusBadGateway, "ai_invalid_response", "AI service returned an invalid response; please retry.")
	}

	validQuestions := make([]GeneratedQuestion, 0, len(parsed.Questions))
	for _, q := range parsed.Questions {
		q.Prompt = strings.TrimSpace(q.Prompt)
		q.Explanation = strings.TrimSpace(q.Explanation)
		if q.Prompt == "" || len(q.Options) < 2 || q.CorrectIdx < 0 || q.CorrectIdx >= len(q.Options) {
			continue
		}
		q.Note = fmt.Sprintf("Generated live by %s", s.provider.ModelName())
		validQuestions = append(validQuestions, q)
	}
	if len(validQuestions) == 0 {
		s.logRun(userID, "generate_questions", topic.Title, raw, "error", "no valid questions in AI output", latency)
		return nil, middleware.NewAppError(http.StatusBadGateway, "ai_invalid_response", "AI service returned invalid MCQ items; please retry.")
	}

	s.logRun(userID, "generate_questions", topic.Title, raw, "success", "", latency)
	return &GenerateQuestionsResponse{
		TopicTitle: topic.Title,
		UsedAI:     true,
		Questions:  validQuestions,
	}, nil
}

func (s *Service) GenerateAnswerPrompt(ctx context.Context, userID string, input AnswerPromptInput) (*AnswerPromptResponse, error) {
	if s.provider == nil || !s.provider.IsEnabled() {
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_disabled", "AI service is currently disabled.")
	}
	words := input.Words
	if words != 250 {
		words = 150
	}

	var paperName, topicName, topicDesc string
	if input.PaperID != "" {
		var p models.SyllabusPaper
		if err := s.db.Where("id = ?", input.PaperID).First(&p).Error; err == nil {
			paperName = p.Name
		}
	}
	if input.TopicID != "" {
		var t models.SyllabusTopic
		if err := s.db.Where("id = ?", input.TopicID).First(&t).Error; err == nil {
			topicName = t.Title
			topicDesc = t.Description
		}
	}

	sys := `You are a UPSC Mains examiner. Return STRICT JSON: {"question": "..."} with one analytical UPSC Mains question suitable for the specified word limit. Do not include commentary or answers.`
	usr := fmt.Sprintf("Paper: %s\nTopic: %s (%s)\nWord Limit: %d words", paperName, topicName, topicDesc, words)
	start := time.Now()
	raw, err := s.provider.Chat(ctx, sys, usr, true)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		errMsg := truncateErrorText(err.Error(), 300)
		s.logRun(userID, "answer_prompt", topicName, "{}", "error", errMsg, latency)
		slog.Warn("ai answer prompt failed", "user_id", userID, "error", errMsg)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_unavailable", "AI service is temporarily unavailable; please retry.")
	}

	var parsed struct {
		Question string `json:"question"`
	}
	if jsonErr := json.Unmarshal([]byte(raw), &parsed); jsonErr != nil || strings.TrimSpace(parsed.Question) == "" {
		s.logRun(userID, "answer_prompt", topicName, raw, "error", "invalid JSON from AI provider", latency)
		return nil, middleware.NewAppError(http.StatusBadGateway, "ai_invalid_response", "AI service returned an invalid response; please retry.")
	}
	s.logRun(userID, "answer_prompt", topicName, raw, "success", "", latency)
	return &AnswerPromptResponse{
		Question:  strings.TrimSpace(parsed.Question),
		PaperName: paperName,
		TopicName: topicName,
		Words:     words,
		Model:     s.provider.ModelName(),
	}, nil
}

func (s *Service) ListRuns(userID string, limit int) ([]models.AIRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	var runs []models.AIRun
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Limit(limit).Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}

func (s *Service) Status(ctx context.Context) map[string]any {
	enabled := s.provider != nil && s.provider.IsEnabled()
	healthy := false
	model := ""
	providerName := "none"
	if s.provider != nil {
		model = s.provider.ModelName()
		providerName = s.provider.Name()
		if enabled {
			healthy = s.provider.Health(ctx)
		}
	}
	return map[string]any{
		"ai_enabled": enabled,
		"healthy":    healthy,
		"provider":   providerName,
		"model":      model,
	}
}

func (s *Service) buildMinimalContext(userID, query, topicID string) string {
	var parts []string
	var pref models.UserPreference
	if err := s.db.Where("user_id = ?", userID).First(&pref).Error; err == nil {
		parts = append(parts, fmt.Sprintf("Preparation Stage: %s, AI Readiness Score: %.1f/100", pref.PreparationStage, pref.AIReadinessScore))
		if pref.AIProfileSummary != "" {
			parts = append(parts, fmt.Sprintf("Latest AI Profile Summary: %s", pref.AIProfileSummary))
		}
	}
	var goal models.ExamGoal
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error; err == nil {
		parts = append(parts, fmt.Sprintf("Target: %s (Exam Date: %s, Daily Hours: %.1f)", goal.TargetAttempt, goal.TargetExamDate, goal.DailyHours))
	}

	today := time.Now().UTC().Format("2006-01-02")
	var dueRevs int64
	_ = s.db.Model(&models.RevisionSchedule{}).Where("user_id = ? AND status IN ('due','overdue') AND scheduled_date <= ?", userID, today).Count(&dueRevs).Error
	parts = append(parts, fmt.Sprintf("Due/Overdue Revisions: %d", dueRevs))

	var pendingToday int64
	_ = s.db.Model(&models.PlanTask{}).Where("user_id = ? AND scheduled_date = ? AND status = 'pending'", userID, today).Count(&pendingToday).Error
	parts = append(parts, fmt.Sprintf("Today's Pending Tasks: %d", pendingToday))

	var weakProgs []models.TopicProgress
	_ = s.db.Where("user_id = ? AND is_weak = ?", userID, true).Limit(5).Find(&weakProgs).Error
	if len(weakProgs) > 0 {
		tids := make([]string, 0, len(weakProgs))
		for _, wp := range weakProgs {
			tids = append(tids, wp.TopicID)
		}
		var weakTopics []models.SyllabusTopic
		_ = s.db.Where("id IN ?", tids).Find(&weakTopics).Error
		names := make([]string, 0, len(weakTopics))
		for _, wt := range weakTopics {
			names = append(names, wt.Title)
		}
		parts = append(parts, fmt.Sprintf("Weak Topics: %s", strings.Join(names, ", ")))
	}

	if topicID != "" {
		var topic models.SyllabusTopic
		if err := s.db.Where("id = ?", topicID).First(&topic).Error; err == nil {
			parts = append(parts, fmt.Sprintf("Focused Topic: %s — %s", topic.Title, topic.Description))
		}
	}

	lower := strings.ToLower(query)
	if strings.Contains(lower, "note") || strings.Contains(lower, "weak") || strings.Contains(lower, "behind") {
		var notes []models.UserNote
		_ = s.db.Where("user_id = ?", userID).Order("updated_at DESC").Limit(3).Find(&notes).Error
		for _, n := range notes {
			parts = append(parts, fmt.Sprintf("Recent Note: %s", n.Title))
		}
	}
	return strings.Join(parts, "\n")
}

func (s *Service) logRun(userID, runType, promptSummary, respJSON, status, errMsg string, latencyMs int64) {
	model := ""
	provider := "ollama"
	if s.provider != nil {
		model = s.provider.ModelName()
		provider = s.provider.Name()
	}
	promptSummary = truncateErrorText(promptSummary, 500)
	errMsg = truncateErrorText(errMsg, 500)
	_ = s.db.Create(&models.AIRun{
		ID:            models.NewUUID(),
		UserID:        &userID,
		RunType:       runType,
		Provider:      provider,
		ModelName:     model,
		PromptSummary: promptSummary,
		ResponseJSON:  respJSON,
		Status:        status,
		ErrorMessage:  errMsg,
		LatencyMs:     latencyMs,
	}).Error
}
