package answers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/study_sessions"
	"gorm.io/gorm"
)

type Service struct {
	db       *gorm.DB
	provider ai.Provider
	onEvent  func(userID, trigger string)
}

func NewService(db *gorm.DB, provider ai.Provider) *Service {
	return &Service{db: db, provider: provider}
}

func (s *Service) SetProfileEvaluator(fn func(userID, trigger string)) {
	s.onEvent = fn
}

type SaveAnswerInput struct {
	ID               string  `json:"id"`
	PaperID          *string `json:"paper_id"`
	TopicID          *string `json:"topic_id"`
	QuestionText     string  `json:"question_text"`
	AnswerText       string  `json:"answer_text"`
	TimeSpentSeconds int     `json:"time_spent_seconds"`
	Submit           bool    `json:"submit"`
	Evaluate         bool    `json:"evaluate"`
}

type SubmissionWithEval struct {
	Submission      models.AnswerSubmission  `json:"submission"`
	Evaluation      *models.AnswerEvaluation `json:"evaluation,omitempty"`
	EvaluationError string                   `json:"evaluation_error,omitempty"`
}

func (s *Service) List(userID string) ([]SubmissionWithEval, error) {
	var subs []models.AnswerSubmission
	if err := s.db.Where("user_id = ?", userID).Order("updated_at DESC").Find(&subs).Error; err != nil {
		return nil, err
	}
	subIDs := make([]string, 0, len(subs))
	for _, sub := range subs {
		subIDs = append(subIDs, sub.ID)
	}
	evalMap := make(map[string]models.AnswerEvaluation)
	if len(subIDs) > 0 {
		var evals []models.AnswerEvaluation
		_ = s.db.Where("submission_id IN ?", subIDs).Find(&evals).Error
		for _, e := range evals {
			evalMap[e.SubmissionID] = e
		}
	}
	out := make([]SubmissionWithEval, 0, len(subs))
	for _, sub := range subs {
		var evPtr *models.AnswerEvaluation
		if ev, ok := evalMap[sub.ID]; ok {
			evCopy := ev
			evPtr = &evCopy
		}
		out = append(out, SubmissionWithEval{
			Submission: sub,
			Evaluation: evPtr,
		})
	}
	return out, nil
}

func (s *Service) SaveOrSubmit(ctx context.Context, userID string, input SaveAnswerInput) (*SubmissionWithEval, error) {
	qText := strings.TrimSpace(input.QuestionText)
	if qText == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_question", "Question text is required")
	}
	wordCount := len(strings.Fields(input.AnswerText))
	now := time.Now().UTC()
	status := "draft"
	var submittedAt *time.Time
	if input.Submit {
		if wordCount < 10 {
			return nil, middleware.NewAppError(http.StatusBadRequest, "answer_too_short", "Please write at least 10 words before submitting")
		}
		status = "submitted"
		submittedAt = &now
	}

	var sub models.AnswerSubmission
	if input.ID != "" {
		if err := s.db.Where("id = ? AND user_id = ?", input.ID, userID).First(&sub).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, middleware.NewAppError(http.StatusNotFound, "submission_not_found", "Answer submission not found")
			}
			return nil, err
		}
		if err := s.db.Model(&sub).Updates(map[string]any{
			"paper_id":           input.PaperID,
			"topic_id":           input.TopicID,
			"question_text":      qText,
			"answer_text":        input.AnswerText,
			"word_count":         wordCount,
			"time_spent_seconds": input.TimeSpentSeconds,
			"status":             status,
			"submitted_at":       submittedAt,
		}).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("id = ?", sub.ID).First(&sub).Error
	} else {
		sub = models.AnswerSubmission{
			ID:               models.NewUUID(),
			UserID:           userID,
			PaperID:          input.PaperID,
			TopicID:          input.TopicID,
			QuestionText:     qText,
			AnswerText:       input.AnswerText,
			WordCount:        wordCount,
			TimeSpentSeconds: input.TimeSpentSeconds,
			Status:           status,
			SubmittedAt:      submittedAt,
		}
		if err := s.db.Create(&sub).Error; err != nil {
			return nil, err
		}
	}

	var evalPtr *models.AnswerEvaluation
	var evalErrMsg string
	if input.Submit {
		_ = study_sessions.UpdateUserStreak(s.db, userID, now.Format("2006-01-02"))
		if input.Evaluate {
			ev, err := s.evaluateSubmission(ctx, userID, &sub)
			if err != nil {
				evalErrMsg = err.Error()
			} else {
				evalPtr = ev
				_ = s.db.Model(&sub).Update("status", "evaluated").Error
				sub.Status = "evaluated"
			}
		}
		if s.onEvent != nil {
			s.onEvent(userID, "answer_submitted")
		}
	}

	return &SubmissionWithEval{
		Submission:      sub,
		Evaluation:      evalPtr,
		EvaluationError: evalErrMsg,
	}, nil
}

func truncateError(s string, maxChars int) string {
	s = strings.TrimSpace(s)
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	if maxChars <= 3 {
		return string(runes[:maxChars])
	}
	return string(runes[:maxChars-3]) + "..."
}

func (s *Service) evaluateSubmission(ctx context.Context, userID string, sub *models.AnswerSubmission) (*models.AnswerEvaluation, error) {
	if s.provider == nil || !s.provider.IsEnabled() {
		return nil, errors.New("AI service is currently disabled; answer saved as submitted.")
	}

	type rubricFeedback struct {
		Introduction     string   `json:"introduction"`
		Body             string   `json:"body"`
		Conclusion       string   `json:"conclusion"`
		Dimensions       []string `json:"dimensions_covered"`
		MissingArguments []string `json:"missing_arguments"`
		Suggestions      []string `json:"suggestions"`
	}

	sys := `You are a UPSC Mains answer-writing evaluator. Evaluate the student's exact answer on a 10-point scale. Return STRICT JSON only:
{"overall_score": number, "relevance_score": number, "structure_score": number, "content_depth_score": number, "introduction": string, "body": string, "conclusion": string, "dimensions_covered": string[], "missing_arguments": string[], "suggestions": string[]}`
	usr := fmt.Sprintf("Question: %s\nWord Count: %d\nAnswer:\n%s", sub.QuestionText, sub.WordCount, sub.AnswerText)

	start := time.Now()
	raw, err := s.provider.Chat(ctx, sys, usr, true)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		errMsg := truncateError(err.Error(), 300)
		_ = s.db.Create(&models.AIRun{
			ID:            models.NewUUID(),
			UserID:        &userID,
			RunType:       "answer_evaluation",
			Provider:      s.provider.Name(),
			ModelName:     s.provider.ModelName(),
			PromptSummary: truncateError(sub.QuestionText, 500),
			ResponseJSON:  "{}",
			Status:        "error",
			ErrorMessage:  errMsg,
			LatencyMs:     latency,
		}).Error
		slog.Warn("ai answer evaluation failed", "user_id", userID, "submission_id", sub.ID, "error", errMsg)
		return nil, errors.New("AI service is temporarily unavailable; please retry.")
	}

	var aiRes struct {
		OverallScore      float64  `json:"overall_score"`
		RelevanceScore    float64  `json:"relevance_score"`
		StructureScore    float64  `json:"structure_score"`
		ContentDepthScore float64  `json:"content_depth_score"`
		Introduction      string   `json:"introduction"`
		Body              string   `json:"body"`
		Conclusion        string   `json:"conclusion"`
		Dimensions        []string `json:"dimensions_covered"`
		MissingArguments  []string `json:"missing_arguments"`
		Suggestions       []string `json:"suggestions"`
	}
	if jsonErr := json.Unmarshal([]byte(raw), &aiRes); jsonErr != nil {
		_ = s.db.Create(&models.AIRun{
			ID:            models.NewUUID(),
			UserID:        &userID,
			RunType:       "answer_evaluation",
			Provider:      s.provider.Name(),
			ModelName:     s.provider.ModelName(),
			PromptSummary: truncateError(sub.QuestionText, 500),
			ResponseJSON:  raw,
			Status:        "error",
			ErrorMessage:  "invalid JSON from AI provider",
			LatencyMs:     latency,
		}).Error
		slog.Warn("ai answer evaluation invalid JSON", "user_id", userID, "submission_id", sub.ID)
		return nil, errors.New("AI service returned an invalid evaluation format; answer kept as submitted.")
	}

	fb := rubricFeedback{
		Introduction:     aiRes.Introduction,
		Body:             aiRes.Body,
		Conclusion:       aiRes.Conclusion,
		Dimensions:       aiRes.Dimensions,
		MissingArguments: aiRes.MissingArguments,
		Suggestions:      aiRes.Suggestions,
	}
	fbBytes, _ := json.Marshal(fb)
	_ = s.db.Where("submission_id = ?", sub.ID).Delete(&models.AnswerEvaluation{}).Error
	ev := &models.AnswerEvaluation{
		ID:                models.NewUUID(),
		SubmissionID:      sub.ID,
		EvaluatorType:     "ollama_ai",
		OverallScore:      aiRes.OverallScore,
		MaxScore:          10,
		RelevanceScore:    aiRes.RelevanceScore,
		StructureScore:    aiRes.StructureScore,
		ContentDepthScore: aiRes.ContentDepthScore,
		FeedbackJSON:      string(fbBytes),
		Disclaimer:        fmt.Sprintf("Live evaluation by Ollama (%s) for learning assistance only, not official UPSC marking.", s.provider.ModelName()),
	}
	if err := s.db.Create(ev).Error; err != nil {
		return nil, err
	}
	_ = s.db.Create(&models.AIRun{
		ID:            models.NewUUID(),
		UserID:        &userID,
		RunType:       "answer_evaluation",
		Provider:      s.provider.Name(),
		ModelName:     s.provider.ModelName(),
		PromptSummary: sub.QuestionText,
		ResponseJSON:  raw,
		Status:        "success",
		LatencyMs:     latency,
	}).Error
	return ev, nil
}
