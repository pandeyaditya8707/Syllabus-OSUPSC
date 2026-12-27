package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/notifications"
	"gorm.io/gorm"
)

type ProfileEvaluationResponse struct {
	Latest  *models.AIProfileEvaluation  `json:"latest,omitempty"`
	History []models.AIProfileEvaluation `json:"history"`
	Profile struct {
		PreparationStage  string     `json:"preparation_stage"`
		AIReadinessScore  float64    `json:"ai_readiness_score"`
		AIProfileSummary  string     `json:"ai_profile_summary"`
		Strengths         []string   `json:"strengths"`
		Weaknesses        []string   `json:"weaknesses"`
		RecommendedFocus  []string   `json:"recommended_focus"`
		RevisionIntervals []int      `json:"revision_intervals"`
		EvaluationModel   string     `json:"ai_evaluation_model"`
		LastEvaluatedAt   *time.Time `json:"ai_last_evaluated_at,omitempty"`
	} `json:"profile"`
}

type TopicAdjustment struct {
	TopicID string `json:"topic_id"`
	Title   string `json:"title"`
	Action  string `json:"action"` // marked_weak | cleared_weak
}

type aiEvalPayload struct {
	ReadinessScore      float64  `json:"readiness_score"`
	EvaluatedStage      string   `json:"evaluated_stage"`
	Summary             string   `json:"summary"`
	Strengths           []string `json:"strengths"`
	Weaknesses          []string `json:"weaknesses"`
	RecommendedFocus    []string `json:"recommended_focus"`
	RevisionIntervals   []int    `json:"revision_intervals"`
	WeakTopicIDs        []string `json:"weak_topic_ids"`
	StrongTopicIDs      []string `json:"strong_topic_ids"`
	NotificationTitle   string   `json:"notification_title"`
	NotificationMessage string   `json:"notification_message"`
}

// EvaluateAndUpdateProfileAsync runs live Ollama evaluation in the background without blocking HTTP responses.
func (s *Service) EvaluateAndUpdateProfileAsync(userID, trigger string) {
	if s.provider == nil || !s.provider.IsEnabled() || userID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := s.EvaluateAndUpdateProfile(ctx, userID, trigger); err != nil {
			slog.Warn("background AI profile evaluation failed", "user_id", userID, "trigger", trigger, "error", err)
		}
	}()
}

// EvaluateAndUpdateProfile queries the user's real live DB activity, calls Ollama to evaluate it,
// and updates the user's profile (stage, readiness score, summary, strengths/weaknesses, revision intervals,
// topic weak flags, and notifications) inside a transaction. Zero static fallback data is ever written.
func (s *Service) EvaluateAndUpdateProfile(ctx context.Context, userID, trigger string) (*models.AIProfileEvaluation, error) {
	if s.provider == nil || !s.provider.IsEnabled() {
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_disabled", "AI service is currently disabled.")
	}
	if _, loaded := s.evalInFlight.LoadOrStore(userID, true); loaded {
		return nil, middleware.NewAppError(http.StatusConflict, "evaluation_in_progress", "An AI profile evaluation is already running for this account.")
	}
	defer s.evalInFlight.Delete(userID)

	if strings.TrimSpace(trigger) == "" {
		trigger = "manual"
	}

	snapshot, trackedTopics := s.collectLiveUserSnapshot(userID)
	snapBytes, _ := json.Marshal(snapshot)

	sys := `You are SyllabusOS's live AI evaluation engine for UPSC CSE aspirants.
Analyze ONLY the student's real live telemetry JSON and return STRICT JSON matching exactly:
{
  "readiness_score": number (0 to 100),
  "evaluated_stage": "beginner" | "intermediate" | "advanced",
  "summary": "2 concise sentences referencing actual numbers from telemetry",
  "strengths": ["concise factual strength"],
  "weaknesses": ["concise factual gap"],
  "recommended_focus": ["specific next action"],
  "revision_intervals": [1, 7, 21, 45, 90] (5 positive day integers tailored to retention/accuracy),
  "weak_topic_ids": ["only exact IDs from tracked_topics"],
  "strong_topic_ids": ["only exact IDs from tracked_topics"],
  "notification_title": "short 3-6 word insight title",
  "notification_message": "one concise actionable sentence for the student"
}
Never invent data or cite fake numbers.`

	usr := fmt.Sprintf("Trigger: %s\nLive Student Telemetry JSON:\n%s", trigger, string(snapBytes))

	start := time.Now()
	raw, err := s.provider.Chat(ctx, sys, usr, true)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		errMsg := truncateErrorText(err.Error(), 300)
		s.logRun(userID, "profile_evaluation", trigger, "{}", "error", errMsg, latency)
		slog.Warn("ai profile evaluation failed", "user_id", userID, "trigger", trigger, "error", errMsg)
		return nil, middleware.NewAppError(http.StatusServiceUnavailable, "ai_unavailable", "AI service is temporarily unavailable; please retry.")
	}

	var parsed aiEvalPayload
	if jsonErr := json.Unmarshal([]byte(raw), &parsed); jsonErr != nil || strings.TrimSpace(parsed.Summary) == "" {
		s.logRun(userID, "profile_evaluation", trigger, raw, "error", "invalid JSON returned by AI provider", latency)
		return nil, middleware.NewAppError(http.StatusBadGateway, "ai_invalid_response", "AI service returned an invalid response; please retry.")
	}

	// Strict deterministic validation & normalization
	score := math.Round(math.Max(0, math.Min(100, parsed.ReadinessScore))*10) / 10
	stage := strings.ToLower(strings.TrimSpace(parsed.EvaluatedStage))
	if stage != "beginner" && stage != "intermediate" && stage != "advanced" {
		stage = "beginner"
	}

	intervals := sanitizeIntervals(parsed.RevisionIntervals)
	strengthsBytes, _ := json.Marshal(nonNilSlice(parsed.Strengths))
	weaknessesBytes, _ := json.Marshal(nonNilSlice(parsed.Weaknesses))
	focusBytes, _ := json.Marshal(nonNilSlice(parsed.RecommendedFocus))
	intervalsBytes, _ := json.Marshal(intervals)

	validTopics := make(map[string]string, len(trackedTopics))
	for _, tt := range trackedTopics {
		validTopics[tt["id"].(string)] = tt["title"].(string)
	}

	adjustments := make([]TopicAdjustment, 0)
	now := time.Now().UTC()

	evalRec := &models.AIProfileEvaluation{
		ID:                    models.NewUUID(),
		UserID:                userID,
		TriggerEvent:          trigger,
		ModelName:             s.provider.ModelName(),
		ReadinessScore:        score,
		EvaluatedStage:        stage,
		Summary:               strings.TrimSpace(parsed.Summary),
		StrengthsJSON:         string(strengthsBytes),
		WeaknessesJSON:        string(weaknessesBytes),
		RecommendedFocusJSON:  string(focusBytes),
		RevisionIntervalsJSON: string(intervalsBytes),
		ContextSnapshotJSON:   string(snapBytes),
		ProfileUpdated:        true,
		LatencyMs:             latency,
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		// 1. Update topic weak flags strictly for tracked topics returned by AI
		for _, tid := range parsed.WeakTopicIDs {
			title, ok := validTopics[tid]
			if !ok {
				continue
			}
			if res := tx.Model(&models.TopicProgress{}).
				Where("user_id = ? AND topic_id = ?", userID, tid).
				Update("is_weak", true); res.Error == nil && res.RowsAffected > 0 {
				adjustments = append(adjustments, TopicAdjustment{TopicID: tid, Title: title, Action: "marked_weak"})
			}
		}
		for _, tid := range parsed.StrongTopicIDs {
			title, ok := validTopics[tid]
			if !ok {
				continue
			}
			if res := tx.Model(&models.TopicProgress{}).
				Where("user_id = ? AND topic_id = ?", userID, tid).
				Update("is_weak", false); res.Error == nil && res.RowsAffected > 0 {
				adjustments = append(adjustments, TopicAdjustment{TopicID: tid, Title: title, Action: "cleared_weak"})
			}
		}
		adjBytes, _ := json.Marshal(adjustments)
		evalRec.TopicAdjustmentsJSON = string(adjBytes)

		// 2. Persist evaluation history record
		if err := tx.Create(evalRec).Error; err != nil {
			return err
		}

		// 3. Dynamically update the user's live profile in user_preferences
		if err := tx.Model(&models.UserPreference{}).Where("user_id = ?", userID).Updates(map[string]any{
			"preparation_stage":         stage,
			"revision_intervals_json":   string(intervalsBytes),
			"ai_readiness_score":        score,
			"ai_profile_summary":        evalRec.Summary,
			"ai_strengths_json":         string(strengthsBytes),
			"ai_weaknesses_json":        string(weaknessesBytes),
			"ai_recommended_focus_json": string(focusBytes),
			"ai_evaluation_model":       s.provider.ModelName(),
			"ai_last_evaluated_at":      now,
		}).Error; err != nil {
			return err
		}

		// 4. Create dynamic AI-authored notification
		if strings.TrimSpace(parsed.NotificationMessage) != "" {
			nTitle := strings.TrimSpace(parsed.NotificationTitle)
			if nTitle == "" {
				nTitle = "AI Profile Evaluation Updated"
			}
			_ = notifications.CreateIdempotent(
				tx, userID, "milestone",
				nTitle,
				strings.TrimSpace(parsed.NotificationMessage),
				"/dashboard",
				fmt.Sprintf("ai_eval:%s", evalRec.ID),
			)
		}

		// 5. Audit log
		metaBytes, _ := json.Marshal(map[string]any{
			"trigger":         trigger,
			"model":           s.provider.ModelName(),
			"readiness_score": score,
			"stage":           stage,
			"adjustments":     len(adjustments),
		})
		return tx.Create(&models.AuditLog{
			ID:           models.NewUUID(),
			UserID:       &userID,
			Action:       "ai_profile_evaluated",
			EntityType:   "user_preference",
			EntityID:     userID,
			MetadataJSON: string(metaBytes),
		}).Error
	})
	if err != nil {
		s.logRun(userID, "profile_evaluation", trigger, raw, "error", err.Error(), latency)
		return nil, err
	}

	s.logRun(userID, "profile_evaluation", trigger, raw, "success", "", latency)
	slog.Info("AI profile evaluation completed and applied",
		"user_id", userID,
		"trigger", trigger,
		"model", s.provider.ModelName(),
		"readiness_score", score,
		"stage", stage,
		"latency_ms", latency,
	)
	return evalRec, nil
}

func (s *Service) GetProfileEvaluation(userID string) (*ProfileEvaluationResponse, error) {
	var pref models.UserPreference
	if err := s.db.Where("user_id = ?", userID).First(&pref).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "preferences_not_found", "User preferences not found")
	}
	var history []models.AIProfileEvaluation
	_ = s.db.Where("user_id = ?", userID).Order("created_at DESC").Limit(15).Find(&history).Error

	resp := &ProfileEvaluationResponse{
		History: history,
	}
	if len(history) > 0 {
		latest := history[0]
		resp.Latest = &latest
	}
	resp.Profile.PreparationStage = pref.PreparationStage
	resp.Profile.AIReadinessScore = pref.AIReadinessScore
	resp.Profile.AIProfileSummary = pref.AIProfileSummary
	resp.Profile.EvaluationModel = pref.AIEvaluationModel
	resp.Profile.LastEvaluatedAt = pref.AILastEvaluatedAt
	_ = json.Unmarshal([]byte(pref.AIStrengthsJSON), &resp.Profile.Strengths)
	_ = json.Unmarshal([]byte(pref.AIWeaknessesJSON), &resp.Profile.Weaknesses)
	_ = json.Unmarshal([]byte(pref.AIRecommendedFocusJSON), &resp.Profile.RecommendedFocus)
	_ = json.Unmarshal([]byte(pref.RevisionIntervalsJSON), &resp.Profile.RevisionIntervals)
	if resp.Profile.Strengths == nil {
		resp.Profile.Strengths = []string{}
	}
	if resp.Profile.Weaknesses == nil {
		resp.Profile.Weaknesses = []string{}
	}
	if resp.Profile.RecommendedFocus == nil {
		resp.Profile.RecommendedFocus = []string{}
	}
	if resp.Profile.RevisionIntervals == nil {
		resp.Profile.RevisionIntervals = []int{1, 7, 21, 45, 90}
	}
	return resp, nil
}

func (s *Service) collectLiveUserSnapshot(userID string) (map[string]any, []map[string]any) {
	var user models.User
	_ = s.db.Where("id = ?", userID).First(&user).Error

	var goal models.ExamGoal
	_ = s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error

	var streak models.UserStreak
	_ = s.db.Where("user_id = ?", userID).First(&streak).Error

	var totalTopics int64
	_ = s.db.Model(&models.SyllabusTopic{}).Count(&totalTopics).Error

	var progs []models.TopicProgress
	_ = s.db.Where("user_id = ?", userID).Order("updated_at DESC").Find(&progs).Error

	completedCount, weakCount, masteredCount := 0, 0, 0
	tids := make([]string, 0, len(progs))
	for _, p := range progs {
		tids = append(tids, p.TopicID)
		if p.Status == "read" || p.Status == "notes_ready" || p.Status == "practiced" || p.Status == "mastered" || p.CompletionPercent >= 100 {
			completedCount++
		}
		if p.IsWeak {
			weakCount++
		}
		if p.Status == "mastered" {
			masteredCount++
		}
	}

	topicTitleMap := make(map[string]string)
	if len(tids) > 0 {
		var topics []models.SyllabusTopic
		_ = s.db.Where("id IN ?", tids).Find(&topics).Error
		for _, t := range topics {
			topicTitleMap[t.ID] = t.Title
		}
	}

	tracked := make([]map[string]any, 0, len(progs))
	for i, p := range progs {
		if i >= 20 {
			break
		}
		tracked = append(tracked, map[string]any{
			"id":                 p.TopicID,
			"title":              topicTitleMap[p.TopicID],
			"status":             p.Status,
			"completion_percent": p.CompletionPercent,
			"confidence_rating":  p.ConfidenceRating,
			"is_weak":            p.IsWeak,
			"study_minutes":      p.TotalStudyMinutes,
		})
	}

	// Study sessions
	var sessions []models.StudySession
	_ = s.db.Where("user_id = ? AND status = 'completed'", userID).Find(&sessions).Error
	totalSecs := 0
	last7Secs := 0
	weekAgo := time.Now().UTC().AddDate(0, 0, -7)
	for _, ss := range sessions {
		totalSecs += ss.AccumulatedSeconds
		if !ss.StartedAt.Before(weekAgo) {
			last7Secs += ss.AccumulatedSeconds
		}
	}

	// Quizzes
	var quizzes []models.QuizAttempt
	_ = s.db.Where("user_id = ? AND status = 'submitted'", userID).Order("submitted_at DESC").Limit(15).Find(&quizzes).Error
	avgAcc := 0.0
	if len(quizzes) > 0 {
		sum := 0.0
		for _, q := range quizzes {
			sum += q.AccuracyPercent
		}
		avgAcc = math.Round((sum/float64(len(quizzes)))*10) / 10
	}

	// Revisions
	var dueRevs, overdueRevs, completedRevs int64
	_ = s.db.Model(&models.RevisionSchedule{}).Where("user_id = ? AND status = 'due'", userID).Count(&dueRevs).Error
	_ = s.db.Model(&models.RevisionSchedule{}).Where("user_id = ? AND status = 'overdue'", userID).Count(&overdueRevs).Error
	_ = s.db.Model(&models.RevisionHistory{}).Where("user_id = ?", userID).Count(&completedRevs).Error

	// Plan tasks
	today := time.Now().UTC().Format("2006-01-02")
	var overdueTasks, completedTasks, pendingToday int64
	_ = s.db.Model(&models.PlanTask{}).Where("user_id = ? AND (status = 'overdue' OR (status = 'pending' AND scheduled_date < ?))", userID, today).Count(&overdueTasks).Error
	_ = s.db.Model(&models.PlanTask{}).Where("user_id = ? AND status = 'completed'", userID).Count(&completedTasks).Error
	_ = s.db.Model(&models.PlanTask{}).Where("user_id = ? AND status = 'pending' AND scheduled_date = ?", userID, today).Count(&pendingToday).Error

	// Mains answers
	var evals []models.AnswerEvaluation
	var subs []models.AnswerSubmission
	_ = s.db.Where("user_id = ?", userID).Find(&subs).Error
	if len(subs) > 0 {
		sids := make([]string, 0, len(subs))
		for _, sb := range subs {
			sids = append(sids, sb.ID)
		}
		_ = s.db.Where("submission_id IN ?", sids).Find(&evals).Error
	}
	avgAnsScore := 0.0
	if len(evals) > 0 {
		sum := 0.0
		for _, e := range evals {
			sum += e.OverallScore
		}
		avgAnsScore = math.Round((sum/float64(len(evals)))*10) / 10
	}

	coverage := 0.0
	if totalTopics > 0 {
		coverage = math.Round((float64(completedCount)*100.0/float64(totalTopics))*10) / 10
	}

	snap := map[string]any{
		"name":                 user.FullName,
		"target_attempt":       goal.TargetAttempt,
		"target_exam_date":     goal.TargetExamDate,
		"daily_hours_goal":     goal.DailyHours,
		"total_topics":         totalTopics,
		"completed_topics":     completedCount,
		"coverage_percent":     coverage,
		"mastered_topics":      masteredCount,
		"weak_topics_count":    weakCount,
		"current_streak_days":  streak.CurrentStreak,
		"longest_streak_days":  streak.LongestStreak,
		"total_study_minutes":  totalSecs / 60,
		"last_7d_study_mins":   last7Secs / 60,
		"quizzes_submitted":    len(quizzes),
		"avg_mcq_accuracy_pct": avgAcc,
		"revisions_due":        dueRevs,
		"revisions_overdue":    overdueRevs,
		"revisions_completed":  completedRevs,
		"tasks_overdue":        overdueTasks,
		"tasks_completed":      completedTasks,
		"tasks_pending_today":  pendingToday,
		"answers_submitted":    len(subs),
		"avg_answer_score_10":  avgAnsScore,
		"tracked_topics":       tracked,
	}
	return snap, tracked
}

func sanitizeIntervals(raw []int) []int {
	if len(raw) == 0 {
		return []int{1, 7, 21, 45, 90}
	}
	out := make([]int, 0, 5)
	last := 0
	for _, v := range raw {
		if v < 1 {
			v = 1
		}
		if v > 180 {
			v = 180
		}
		if v <= last {
			v = last + 1
		}
		out = append(out, v)
		last = v
		if len(out) == 5 {
			break
		}
	}
	if len(out) == 0 {
		return []int{1, 7, 21, 45, 90}
	}
	return out
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
