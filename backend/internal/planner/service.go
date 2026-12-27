package planner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/syllabusos/backend/internal/ai"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db    *gorm.DB
	aiSvc *ai.Service
}

func NewService(db *gorm.DB, aiSvc *ai.Service) *Service {
	return &Service{db: db, aiSvc: aiSvc}
}

type GeneratePlanInput struct {
	Title              string   `json:"title"`
	Prompt             string   `json:"prompt"`
	StartDate          string   `json:"start_date"`
	DailyHours         *float64 `json:"daily_hours"`
	HorizonDays        int      `json:"horizon_days"`
	IncludeStages      []string `json:"include_stages"`
	PrioritySubjectIDs []string `json:"priority_subject_ids"`
	AllSubjectsDaily   *bool    `json:"all_subjects_daily"`
	UseAI              bool     `json:"use_ai"`
	AutoApprove        *bool    `json:"auto_approve"`
}

type ReplanInput struct {
	Reason             string   `json:"reason"`
	Prompt             string   `json:"prompt"`
	UseAI              bool     `json:"use_ai"`
	AutoApprove        bool     `json:"auto_approve"`
	HorizonDays        int      `json:"horizon_days"`
	DailyHours         *float64 `json:"daily_hours"`
	PrioritySubjectIDs []string `json:"priority_subject_ids"`
	AllSubjectsDaily   *bool    `json:"all_subjects_daily"`
}

type UpdateTaskInput struct {
	Status           *string `json:"status"`
	ScheduledDate    *string `json:"scheduled_date"`
	EstimatedMinutes *int    `json:"estimated_minutes"`
	Priority         *int    `json:"priority"`
	Title            *string `json:"title"`
	Notes            *string `json:"notes"`
}

type CreatePersonalTaskInput struct {
	Title            string  `json:"title"`
	TopicID          *string `json:"topic_id"`
	ScheduledDate    string  `json:"scheduled_date"`
	EstimatedMinutes int     `json:"estimated_minutes"`
	ActivityType     string  `json:"activity_type"`
	Priority         int     `json:"priority"`
}

type PlanView struct {
	Plan             models.StudyPlan     `json:"plan"`
	Tasks            []PlanTaskEnriched   `json:"tasks"`
	LatestVersion    *models.PlanVersion  `json:"latest_version,omitempty"`
	ProposedVersion  *models.PlanVersion  `json:"proposed_version,omitempty"`
	MissedTasksCount int                  `json:"missed_tasks_count"`
	FeasibilityNote  string               `json:"feasibility_note"`
	HealthScore      int                  `json:"health_score"`
}

type PlanTaskEnriched struct {
	models.PlanTask
	TopicTitle  string `json:"topic_title,omitempty"`
	SubjectName string `json:"subject_name,omitempty"`
	PaperCode   string `json:"paper_code,omitempty"`
	ChapterSlug string `json:"chapter_slug,omitempty"`
}

type PlanHistoryResponse struct {
	Plans    []models.StudyPlan   `json:"plans"`
	Versions []models.PlanVersion `json:"versions"`
	Changes  []models.PlanChange  `json:"changes"`
}

func (s *Service) Generate(ctx context.Context, userID string, input GeneratePlanInput) (*PlanView, error) {
	var goal models.ExamGoal
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusBadRequest, "missing_goal", "Please configure an examination goal before generating a study plan")
		}
		return nil, err
	}

	var pref models.UserPreference
	_ = s.db.Where("user_id = ?", userID).First(&pref).Error

	var subjects []models.SyllabusSubject
	_ = s.db.Order("sort_order ASC, name ASC").Find(&subjects).Error
	subNameByID := make(map[string]string, len(subjects))
	for _, sb := range subjects {
		subNameByID[sb.ID] = sb.Name
	}

	parsedPrompt := parsePlanPrompt(input.Prompt, subjects)

	// Optional AI advice when prompt is supplied and AI requested
	var aiAdvice *ai.AIPlanAdvice
	aiUsed := false
	if input.UseAI && strings.TrimSpace(input.Prompt) != "" && s.aiSvc != nil {
		if adv, advErr := s.aiSvc.RecommendPlan(ctx, userID, input.Prompt); advErr == nil && adv != nil {
			aiAdvice = adv
			aiUsed = adv.UsedAI
		}
	}

	dailyHours := goal.DailyHours
	if input.DailyHours != nil && *input.DailyHours > 0 {
		dailyHours = *input.DailyHours
	} else if parsedPrompt.DailyHours > 0 {
		dailyHours = parsedPrompt.DailyHours
	}
	if dailyHours <= 0 {
		dailyHours = 6.0
	}
	if dailyHours > 16 {
		dailyHours = 16
	}
	dailyCapMinutes := int(math.Round(dailyHours * 60))
	if dailyCapMinutes < 60 {
		dailyCapMinutes = 60
	}

	var aiPrioSubs []string
	aiAllDaily := false
	if aiAdvice != nil {
		aiPrioSubs = aiAdvice.PrioritySubjectIDs
		aiAllDaily = aiAdvice.AllSubjectsDaily
	}
	prioritySubjectIDs := mergeUniqueIDs(input.PrioritySubjectIDs, parsedPrompt.PrioritySubjectIDs, aiPrioSubs)
	allSubjectsDaily := parsedPrompt.AllSubjectsDaily || aiAllDaily
	if input.AllSubjectsDaily != nil {
		allSubjectsDaily = *input.AllSubjectsDaily
	}
	priorityNames := make([]string, 0, len(prioritySubjectIDs))
	for _, sid := range prioritySubjectIDs {
		if nm, ok := subNameByID[sid]; ok {
			priorityNames = append(priorityNames, nm)
		}
	}

	startDate := time.Now().UTC().Truncate(24 * time.Hour)
	if input.StartDate != "" {
		if parsed, err := time.Parse("2006-01-02", input.StartDate); err == nil {
			startDate = parsed
		}
	}

	examDate, err := parseDateFlexible(goal.TargetExamDate)
	if err != nil {
		examDate = startDate.AddDate(0, 6, 0)
	}

	remainingDays := int(examDate.Sub(startDate).Hours() / 24)
	if remainingDays < 1 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "infeasible_deadline", "Target examination date is in the past; please update your exam goal date")
	}

	horizon := input.HorizonDays
	if horizon <= 0 {
		horizon = 30
	}
	if horizon > remainingDays {
		horizon = remainingDays
	}

	// Fetch candidate topics excluding already completed ones
	var topics []models.SyllabusTopic
	if err := s.db.Order("priority_weight DESC, sort_order ASC").Find(&topics).Error; err != nil {
		return nil, err
	}

	var progs []models.TopicProgress
	_ = s.db.Where("user_id = ?", userID).Find(&progs).Error
	completedSet := make(map[string]bool)
	weakSet := make(map[string]bool)
	for _, p := range progs {
		if p.Status == "read" || p.Status == "notes_ready" || p.Status == "practiced" || p.Status == "mastered" || p.CompletionPercent >= 100 {
			completedSet[p.TopicID] = true
		}
		if p.IsWeak {
			weakSet[p.TopicID] = true
		}
	}

	// Sort pending topics respecting prerequisites and priority
	var prereqs []models.TopicPrerequisite
	_ = s.db.Find(&prereqs).Error
	prereqMap := make(map[string][]string)
	for _, pr := range prereqs {
		prereqMap[pr.TopicID] = append(prereqMap[pr.TopicID], pr.PrerequisiteTopicID)
	}

	pendingTopics := make([]models.SyllabusTopic, 0)
	totalPendingHours := 0.0
	for _, t := range topics {
		if !completedSet[t.ID] && t.NodeType != "subtopic" {
			pendingTopics = append(pendingTopics, t)
			totalPendingHours += t.EstimatedHours
		}
	}

	// Due revisions first
	var dueRevs []models.RevisionSchedule
	_ = s.db.Where("user_id = ? AND status IN ('scheduled', 'due', 'overdue')", userID).
		Order("scheduled_date ASC").Find(&dueRevs).Error

	// Feasibility check across entire remaining window
	totalAvailableHours := float64(remainingDays) * dailyHours * 0.85 // accounting for buffer days
	feasibilityNote := fmt.Sprintf("Schedule feasible: ~%.0f hrs pending vs ~%.0f hrs available over %d days.", totalPendingHours, totalAvailableHours, remainingDays)
	if totalPendingHours > totalAvailableHours {
		feasibilityNote = fmt.Sprintf("Tight deadline warning: ~%.0f hrs of pending topics vs ~%.0f hrs available before %s. High-priority GS topics are prioritized.", totalPendingHours, totalAvailableHours, goal.TargetExamDate)
	}

	// Build tasks deterministically across horizon days (honoring prompt subject order & all-subjects-daily mode)
	endDate := startDate.AddDate(0, 0, horizon-1)
	title := strings.TrimSpace(input.Title)
	if title == "" {
		if len(priorityNames) > 0 && allSubjectsDaily {
			title = fmt.Sprintf("%s — %s First (All Subjects Daily)", goal.TargetAttempt, priorityNames[0])
		} else if len(priorityNames) > 0 {
			title = fmt.Sprintf("%s — %s Focus Plan", goal.TargetAttempt, priorityNames[0])
		} else if allSubjectsDaily {
			title = fmt.Sprintf("%s — All Subjects Daily Plan", goal.TargetAttempt)
		} else {
			title = fmt.Sprintf("%s Adaptive Plan", goal.TargetAttempt)
		}
	}

	planID := models.NewUUID()
	var tasks []models.PlanTask
	blockMins := 0
	activeSubjects := 0
	if len(prioritySubjectIDs) > 0 || allSubjectsDaily {
		tasks, blockMins, activeSubjects = buildMultiSubjectTasks(
			planID, 1, userID, startDate, horizon, dailyCapMinutes, pref.BufferDayOfWeek,
			pendingTopics, dueRevs, weakSet, prioritySubjectIDs, allSubjectsDaily, s.db,
		)
	} else {
		tasks = buildDeterministicTasks(planID, 1, userID, startDate, horizon, dailyCapMinutes, pref.BufferDayOfWeek, pendingTopics, dueRevs, weakSet, prereqMap, s.db)
	}

	strategyNote := buildStrategyNote(priorityNames, allSubjectsDaily, blockMins, activeSubjects, dailyHours, aiUsed, input.Prompt)
	if strategyNote != "" {
		feasibilityNote = strategyNote + " " + feasibilityNote
	}

	verReason := "Initial study plan generation"
	if p := strings.TrimSpace(input.Prompt); p != "" {
		verReason = fmt.Sprintf("Generated from prompt: %s", p)
	}

	aiRecObj := map[string]any{}
	if aiAdvice != nil {
		aiRecObj["summary"] = aiAdvice.Summary
		aiRecObj["tradeoffs"] = aiAdvice.Tradeoffs
		aiRecObj["suggested_strategy"] = aiAdvice.SuggestedStrategy
		aiRecObj["fallback_reason"] = aiAdvice.FallbackReason
		aiRecObj["priority_subject_ids"] = prioritySubjectIDs
		aiRecObj["all_subjects_daily"] = allSubjectsDaily
	}
	if strategyNote != "" {
		if existing, _ := aiRecObj["summary"].(string); existing == "" {
			aiRecObj["summary"] = strategyNote
		}
		aiRecObj["priority_subject_ids"] = prioritySubjectIDs
		aiRecObj["all_subjects_daily"] = allSubjectsDaily
	}
	aiRecBytes, _ := json.Marshal(aiRecObj)
	aiRecJSON := string(aiRecBytes)

	autoApprove := true
	if input.AutoApprove != nil {
		autoApprove = *input.AutoApprove
	}
	planStatus := "active"
	verStatus := "approved"
	now := time.Now().UTC()
	var approvedAt *time.Time
	if autoApprove {
		approvedAt = &now
	} else {
		planStatus = "proposed"
		verStatus = "proposed"
	}

	snapBytes, _ := json.Marshal(tasks)

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if autoApprove {
			if err := tx.Model(&models.StudyPlan{}).Where("user_id = ? AND is_current = ?", userID, true).
				Updates(map[string]any{"is_current": false, "status": "superseded"}).Error; err != nil {
				return err
			}
		}

		plan := &models.StudyPlan{
			ID:             planID,
			UserID:         userID,
			GoalID:         goal.ID,
			Title:          title,
			Status:         planStatus,
			CurrentVersion: 1,
			StartDate:      startDate.Format("2006-01-02"),
			EndDate:        endDate.Format("2006-01-02"),
			IsCurrent:      autoApprove,
		}
		if err := tx.Create(plan).Error; err != nil {
			return err
		}

		for i := range tasks {
			if err := tx.Create(&tasks[i]).Error; err != nil {
				return err
			}
		}

		pv := &models.PlanVersion{
			ID:                   models.NewUUID(),
			PlanID:               planID,
			VersionNumber:        1,
			Reason:               verReason,
			Status:               verStatus,
			SnapshotJSON:         string(snapBytes),
			AIRecommendationJSON: aiRecJSON,
			AIUsed:               aiUsed,
			ApprovedAt:           approvedAt,
		}
		return tx.Create(pv).Error
	})
	if err != nil {
		return nil, err
	}

	view, err := s.GetPlanByID(userID, planID)
	if err != nil {
		return nil, err
	}
	view.FeasibilityNote = feasibilityNote
	return view, nil
}

func (s *Service) GetCurrent(userID string) (*PlanView, error) {
	var plan models.StudyPlan
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).Order("created_at DESC").First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "plan_not_found", "No active study plan found")
		}
		return nil, err
	}
	return s.GetPlanByID(userID, plan.ID)
}

func (s *Service) GetPlanByID(userID, planID string) (*PlanView, error) {
	var plan models.StudyPlan
	if err := s.db.Where("id = ? AND user_id = ?", planID, userID).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "plan_not_found", "Study plan not found")
		}
		return nil, err
	}

	// Mark overdue tasks dynamically
	today := time.Now().UTC().Format("2006-01-02")
	_ = s.db.Model(&models.PlanTask{}).
		Where("plan_id = ? AND plan_version = ? AND scheduled_date < ? AND status = 'pending'", plan.ID, plan.CurrentVersion, today).
		Update("status", "overdue").Error

	var tasks []models.PlanTask
	if err := s.db.Where("plan_id = ? AND plan_version = ?", plan.ID, plan.CurrentVersion).
		Order("scheduled_date ASC, priority DESC").Find(&tasks).Error; err != nil {
		return nil, err
	}

	enriched := s.enrichTasks(tasks)

	var latestVer models.PlanVersion
	var latestPtr *models.PlanVersion
	if err := s.db.Where("plan_id = ? AND version_number = ?", plan.ID, plan.CurrentVersion).First(&latestVer).Error; err == nil {
		latestPtr = &latestVer
	}

	var propVer models.PlanVersion
	var propPtr *models.PlanVersion
	if err := s.db.Where("plan_id = ? AND status = 'proposed'", plan.ID).Order("version_number DESC").First(&propVer).Error; err == nil {
		propPtr = &propVer
	}

	missed := 0
	completed := 0
	for _, t := range tasks {
		if t.Status == "overdue" || (t.ScheduledDate < today && t.Status == "pending") {
			missed++
		}
		if t.Status == "completed" {
			completed++
		}
	}

	health := 100
	if len(tasks) > 0 {
		health = 100 - (missed * 10)
		if health < 15 {
			health = 15
		}
	}

	feasibility := "On track with current daily study budget."
	if missed > 0 {
		feasibility = fmt.Sprintf("%d overdue task(s) detected. Use Adaptive Replan to redistribute workload safely.", missed)
	}

	return &PlanView{
		Plan:             plan,
		Tasks:            enriched,
		LatestVersion:    latestPtr,
		ProposedVersion:  propPtr,
		MissedTasksCount: missed,
		FeasibilityNote:  feasibility,
		HealthScore:      health,
	}, nil
}

// Replan detects missed/overdue tasks and creates a new plan version (proposed or approved).
func (s *Service) Replan(ctx context.Context, userID string, input ReplanInput) (*PlanView, error) {
	var plan models.StudyPlan
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "plan_not_found", "No active study plan to replan")
		}
		return nil, err
	}

	var goal models.ExamGoal
	_ = s.db.Where("id = ?", plan.GoalID).First(&goal).Error
	var pref models.UserPreference
	_ = s.db.Where("user_id = ?", userID).First(&pref).Error

	var subjects []models.SyllabusSubject
	_ = s.db.Order("sort_order ASC, name ASC").Find(&subjects).Error
	subNameByID := make(map[string]string, len(subjects))
	for _, sb := range subjects {
		subNameByID[sb.ID] = sb.Name
	}

	combinedPrompt := strings.TrimSpace(input.Prompt)
	if combinedPrompt == "" {
		combinedPrompt = strings.TrimSpace(input.Reason)
	} else if r := strings.TrimSpace(input.Reason); r != "" && r != combinedPrompt {
		combinedPrompt = combinedPrompt + " | " + r
	}
	parsedPrompt := parsePlanPrompt(combinedPrompt, subjects)

	dailyHours := goal.DailyHours
	if input.DailyHours != nil && *input.DailyHours > 0 {
		dailyHours = *input.DailyHours
	} else if parsedPrompt.DailyHours > 0 {
		dailyHours = parsedPrompt.DailyHours
	}
	if dailyHours <= 0 {
		dailyHours = pref.DailyStudyHours
	}
	if dailyHours <= 0 {
		dailyHours = 6.0
	}
	if dailyHours > 16 {
		dailyHours = 16
	}
	dailyCapMinutes := int(math.Round(dailyHours * 60))

	today := time.Now().UTC().Truncate(24 * time.Hour)
	todayStr := today.Format("2006-01-02")

	var oldTasks []models.PlanTask
	if err := s.db.Where("plan_id = ? AND plan_version = ?", plan.ID, plan.CurrentVersion).
		Order("scheduled_date ASC, priority DESC").Find(&oldTasks).Error; err != nil {
		return nil, err
	}

	// Collect overdue tasks and upcoming incomplete tasks
	var overdueTasks []models.PlanTask
	var futureTasks []models.PlanTask
	var pastCompleted []models.PlanTask

	for _, t := range oldTasks {
		if t.Status == "completed" || t.Status == "skipped" {
			pastCompleted = append(pastCompleted, t)
			continue
		}
		if t.ScheduledDate < todayStr || t.Status == "overdue" {
			overdueTasks = append(overdueTasks, t)
		} else {
			futureTasks = append(futureTasks, t)
		}
	}

	// Optional AI recommendation
	var aiAdvice *ai.AIPlanAdvice
	aiRecJSON := "{}"
	aiUsed := false
	if input.UseAI && s.aiSvc != nil {
		adv, err := s.aiSvc.RecommendPlan(ctx, userID, combinedPrompt)
		if err == nil && adv != nil {
			aiAdvice = adv
			aiUsed = adv.UsedAI
		}
	}

	var aiPrioSubs []string
	aiAllDaily := false
	if aiAdvice != nil {
		aiPrioSubs = aiAdvice.PrioritySubjectIDs
		aiAllDaily = aiAdvice.AllSubjectsDaily
	}
	prioritySubjectIDs := mergeUniqueIDs(input.PrioritySubjectIDs, parsedPrompt.PrioritySubjectIDs, aiPrioSubs)
	allSubjectsDaily := parsedPrompt.AllSubjectsDaily || aiAllDaily
	if input.AllSubjectsDaily != nil {
		allSubjectsDaily = *input.AllSubjectsDaily
	}
	priorityNames := make([]string, 0, len(prioritySubjectIDs))
	for _, sid := range prioritySubjectIDs {
		if nm, ok := subNameByID[sid]; ok {
			priorityNames = append(priorityNames, nm)
		}
	}

	priorityBoost := make(map[string]bool)
	if aiAdvice != nil {
		for _, tid := range aiAdvice.PriorityTopicIDs {
			priorityBoost[tid] = true
		}
	}

	horizon := input.HorizonDays
	if horizon <= 0 {
		horizon = 30
	}
	examDate, err := parseDateFlexible(goal.TargetExamDate)
	if err == nil {
		rem := int(examDate.Sub(today).Hours() / 24)
		if rem > 0 && horizon > rem {
			horizon = rem
		}
	}

	newVersion := plan.CurrentVersion + 1
	var maxExistingVer int
	_ = s.db.Model(&models.PlanVersion{}).Where("plan_id = ?", plan.ID).Select("COALESCE(MAX(version_number), 0)").Scan(&maxExistingVer).Error
	if maxExistingVer >= newVersion {
		newVersion = maxExistingVer + 1
	}

	reallocated := make([]models.PlanTask, 0)
	changes := make([]models.PlanChange, 0)
	strategyNote := ""

	// If user asked for specific starting subject(s) or daily all-subject rotation, rebuild incomplete schedule cleanly!
	if len(prioritySubjectIDs) > 0 || allSubjectsDaily {
		var topics []models.SyllabusTopic
		_ = s.db.Order("priority_weight DESC, sort_order ASC").Find(&topics).Error

		var progs []models.TopicProgress
		_ = s.db.Where("user_id = ?", userID).Find(&progs).Error
		completedSet := make(map[string]bool)
		weakSet := make(map[string]bool)
		for _, p := range progs {
			if p.Status == "read" || p.Status == "notes_ready" || p.Status == "practiced" || p.Status == "mastered" || p.CompletionPercent >= 100 {
				completedSet[p.TopicID] = true
			}
			if p.IsWeak {
				weakSet[p.TopicID] = true
			}
		}
		for tid := range priorityBoost {
			weakSet[tid] = true
		}

		pendingTopics := make([]models.SyllabusTopic, 0)
		for _, t := range topics {
			if !completedSet[t.ID] && t.NodeType != "subtopic" {
				pendingTopics = append(pendingTopics, t)
			}
		}

		var dueRevs []models.RevisionSchedule
		_ = s.db.Where("user_id = ? AND status IN ('scheduled', 'due', 'overdue')", userID).
			Order("scheduled_date ASC").Find(&dueRevs).Error

		var blockMins, activeSubjects int
		reallocated, blockMins, activeSubjects = buildMultiSubjectTasks(
			plan.ID, newVersion, userID, today, horizon, dailyCapMinutes, pref.BufferDayOfWeek,
			pendingTopics, dueRevs, weakSet, prioritySubjectIDs, allSubjectsDaily, s.db,
		)
		strategyNote = buildStrategyNote(priorityNames, allSubjectsDaily, blockMins, activeSubjects, dailyHours, aiUsed, combinedPrompt)
		changes = append(changes, models.PlanChange{
			ID:          models.NewUUID(),
			PlanID:      plan.ID,
			FromVersion: plan.CurrentVersion,
			ToVersion:   newVersion,
			ChangeType:  "rebalanced",
			OldDate:     todayStr,
			NewDate:     today.AddDate(0, 0, horizon-1).Format("2006-01-02"),
			Explanation: strategyNote,
		})
	} else {
		// Combine overdue + future incomplete tasks, avoiding dumping everything onto Day +1
		pool := make([]models.PlanTask, 0, len(overdueTasks)+len(futureTasks))
		for _, t := range overdueTasks {
			t.Priority = minInt(5, t.Priority+1)
			if t.TopicID != nil && priorityBoost[*t.TopicID] {
				t.Priority = 5
			}
			pool = append(pool, t)
		}
		for _, t := range futureTasks {
			if t.TopicID != nil && priorityBoost[*t.TopicID] {
				t.Priority = minInt(5, t.Priority+1)
			}
			pool = append(pool, t)
		}

		sort.SliceStable(pool, func(i, j int) bool {
			if pool[i].Priority != pool[j].Priority {
				return pool[i].Priority > pool[j].Priority
			}
			return pool[i].ScheduledDate < pool[j].ScheduledDate
		})

		dayLoad := make(map[string]int)
		seenKey := make(map[string]bool)

		for _, t := range pool {
			if t.TopicID != nil && *t.TopicID != "" {
				k := *t.TopicID + ":" + t.ActivityType
				if seenKey[k] {
					continue
				}
				seenKey[k] = true
			}

			placed := false
			for offset := 0; offset < horizon; offset++ {
				d := today.AddDate(0, 0, offset)
				capMins := dailyCapMinutes
				if int(d.Weekday()) == pref.BufferDayOfWeek {
					capMins = int(float64(dailyCapMinutes) * 0.4)
				}
				dStr := d.Format("2006-01-02")
				if dayLoad[dStr]+t.EstimatedMinutes <= capMins {
					oldDate := t.ScheduledDate
					newTask := t
					newTask.ID = models.NewUUID()
					newTask.PlanVersion = newVersion
					newTask.ScheduledDate = dStr
					newTask.Status = "pending"
					reallocated = append(reallocated, newTask)
					dayLoad[dStr] += t.EstimatedMinutes
					placed = true

					if oldDate != dStr || t.Status == "overdue" {
						changes = append(changes, models.PlanChange{
							ID:          models.NewUUID(),
							PlanID:      plan.ID,
							FromVersion: plan.CurrentVersion,
							ToVersion:   newVersion,
							ChangeType:  "rescheduled",
							TaskID:      &newTask.ID,
							TopicID:     t.TopicID,
							OldDate:     oldDate,
							NewDate:     dStr,
							Explanation: fmt.Sprintf("Redistributed %q from %s to %s within %.1f hr daily cap", t.Title, oldDate, dStr, dailyHours),
						})
					}
					break
				}
			}
			if !placed {
				changes = append(changes, models.PlanChange{
					ID:          models.NewUUID(),
					PlanID:      plan.ID,
					FromVersion: plan.CurrentVersion,
					ToVersion:   newVersion,
					ChangeType:  "deferred",
					TopicID:     t.TopicID,
					OldDate:     t.ScheduledDate,
					NewDate:     "",
					Explanation: fmt.Sprintf("Deferred %q beyond %d-day window to prevent daily overload", t.Title, horizon),
				})
			}
		}
	}

	aiRecObj := map[string]any{
		"priority_subject_ids": prioritySubjectIDs,
		"all_subjects_daily":   allSubjectsDaily,
	}
	if aiAdvice != nil {
		aiRecObj["summary"] = aiAdvice.Summary
		aiRecObj["tradeoffs"] = aiAdvice.Tradeoffs
		aiRecObj["suggested_strategy"] = aiAdvice.SuggestedStrategy
		aiRecObj["fallback_reason"] = aiAdvice.FallbackReason
	}
	if strategyNote != "" {
		if cur, _ := aiRecObj["summary"].(string); cur == "" {
			aiRecObj["summary"] = strategyNote
		}
	}
	if b, err := json.Marshal(aiRecObj); err == nil {
		aiRecJSON = string(b)
	}

	reason := combinedPrompt
	if reason == "" {
		reason = fmt.Sprintf("Adaptive recovery replan for %d overdue task(s)", len(overdueTasks))
	}

	allSnapshotTasks := append(pastCompleted, reallocated...)
	snapBytes, _ := json.Marshal(allSnapshotTasks)

	now := time.Now().UTC()
	verStatus := "proposed"
	var approvedAt *time.Time
	if input.AutoApprove {
		verStatus = "approved"
		approvedAt = &now
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Supersede any old unapproved proposals
		_ = tx.Model(&models.PlanVersion{}).
			Where("plan_id = ? AND status = 'proposed'", plan.ID).
			Update("status", "superseded").Error

		pv := &models.PlanVersion{
			ID:                   models.NewUUID(),
			PlanID:               plan.ID,
			VersionNumber:        newVersion,
			Reason:               reason,
			Status:               verStatus,
			SnapshotJSON:         string(snapBytes),
			AIRecommendationJSON: aiRecJSON,
			AIUsed:               aiUsed,
			ApprovedAt:           approvedAt,
		}
		if err := tx.Create(pv).Error; err != nil {
			return err
		}

		for i := range changes {
			if err := tx.Create(&changes[i]).Error; err != nil {
				return err
			}
		}

		if input.AutoApprove {
			for i := range reallocated {
				if err := tx.Create(&reallocated[i]).Error; err != nil {
					return err
				}
			}
			for _, pc := range pastCompleted {
				pc.ID = models.NewUUID()
				pc.PlanVersion = newVersion
				if err := tx.Create(&pc).Error; err != nil {
					return err
				}
			}
			if err := tx.Model(&plan).Updates(map[string]any{
				"current_version": newVersion,
				"end_date":        today.AddDate(0, 0, horizon-1).Format("2006-01-02"),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetPlanByID(userID, plan.ID)
}

func (s *Service) ApproveVersion(userID, planID string, approve bool, versionNum *int) (*PlanView, error) {
	var plan models.StudyPlan
	if err := s.db.Where("id = ? AND user_id = ?", planID, userID).First(&plan).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "plan_not_found", "Study plan not found")
	}

	var pv models.PlanVersion
	q := s.db.Where("plan_id = ?", plan.ID)
	if versionNum != nil && *versionNum > 0 {
		q = q.Where("version_number = ?", *versionNum)
	} else {
		q = q.Where("status = 'proposed'").Order("version_number DESC")
	}
	if err := q.First(&pv).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "version_not_found", "No proposed plan version found")
	}

	now := time.Now().UTC()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if !approve {
			return tx.Model(&pv).Update("status", "rejected").Error
		}
		var snapTasks []models.PlanTask
		if err := json.Unmarshal([]byte(pv.SnapshotJSON), &snapTasks); err != nil {
			return err
		}

		// Clear existing tasks for target version if re-approving
		_ = tx.Where("plan_id = ? AND plan_version = ?", plan.ID, pv.VersionNumber).Delete(&models.PlanTask{}).Error
		for i := range snapTasks {
			snapTasks[i].ID = models.NewUUID()
			snapTasks[i].PlanID = plan.ID
			snapTasks[i].PlanVersion = pv.VersionNumber
			if err := tx.Create(&snapTasks[i]).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&pv).Updates(map[string]any{"status": "approved", "approved_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.StudyPlan{}).Where("user_id = ? AND is_current = ? AND id != ?", userID, true, plan.ID).
			Updates(map[string]any{"is_current": false, "status": "superseded"}).Error; err != nil {
			return err
		}
		return tx.Model(&plan).Updates(map[string]any{
			"current_version": pv.VersionNumber,
			"status":          "active",
			"is_current":      true,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPlanByID(userID, plan.ID)
}

func (s *Service) UpdateTask(userID, taskID string, input UpdateTaskInput) (*models.PlanTask, error) {
	var task models.PlanTask
	if err := s.db.Where("id = ? AND user_id = ?", taskID, userID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "task_not_found", "Plan task not found")
		}
		return nil, err
	}
	updates := map[string]any{}
	if input.Status != nil {
		updates["status"] = *input.Status
		if *input.Status == "completed" {
			now := time.Now().UTC()
			updates["completed_at"] = now
		}
	}
	if input.ScheduledDate != nil {
		if _, err := time.Parse("2006-01-02", *input.ScheduledDate); err != nil {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_date", "Scheduled date must be YYYY-MM-DD")
		}
		updates["scheduled_date"] = *input.ScheduledDate
		if input.Status == nil && task.Status == "overdue" {
			updates["status"] = "pending"
		}
	}
	if input.EstimatedMinutes != nil && *input.EstimatedMinutes > 0 {
		updates["estimated_minutes"] = *input.EstimatedMinutes
	}
	if input.Priority != nil && *input.Priority >= 1 && *input.Priority <= 5 {
		updates["priority"] = *input.Priority
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		updates["title"] = strings.TrimSpace(*input.Title)
	}
	if input.Notes != nil {
		updates["notes"] = *input.Notes
	}

	if len(updates) > 0 {
		if err := s.db.Model(&task).Updates(updates).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("id = ?", task.ID).First(&task).Error
	}
	return &task, nil
}

func (s *Service) CreatePersonalTask(userID string, input CreatePersonalTaskInput) (*models.PlanTask, error) {
	if strings.TrimSpace(input.Title) == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_title", "Task title is required")
	}
	if input.ScheduledDate == "" {
		input.ScheduledDate = time.Now().UTC().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", input.ScheduledDate); err != nil {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_date", "Scheduled date must be YYYY-MM-DD")
	}
	if input.EstimatedMinutes <= 0 {
		input.EstimatedMinutes = 60
	}
	if input.ActivityType == "" {
		input.ActivityType = "personal"
	}
	if input.Priority < 1 || input.Priority > 5 {
		input.Priority = 3
	}

	var plan models.StudyPlan
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&plan).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_plan", "Generate a study plan before adding tasks")
	}

	task := &models.PlanTask{
		ID:               models.NewUUID(),
		PlanID:           plan.ID,
		PlanVersion:      plan.CurrentVersion,
		UserID:           userID,
		TopicID:          input.TopicID,
		Title:            strings.TrimSpace(input.Title),
		ActivityType:     input.ActivityType,
		ScheduledDate:    input.ScheduledDate,
		EstimatedMinutes: input.EstimatedMinutes,
		Priority:         input.Priority,
		Status:           "pending",
		IsPersonal:       true,
	}
	if err := s.db.Create(task).Error; err != nil {
		return nil, err
	}
	return task, nil
}

func (s *Service) History(userID string) (*PlanHistoryResponse, error) {
	var plans []models.StudyPlan
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&plans).Error; err != nil {
		return nil, err
	}
	planIDs := make([]string, 0, len(plans))
	for _, p := range plans {
		planIDs = append(planIDs, p.ID)
	}
	var versions []models.PlanVersion
	var changes []models.PlanChange
	if len(planIDs) > 0 {
		_ = s.db.Where("plan_id IN ?", planIDs).Order("version_number DESC").Find(&versions).Error
		_ = s.db.Where("plan_id IN ?", planIDs).Order("created_at DESC").Limit(100).Find(&changes).Error
	}
	return &PlanHistoryResponse{
		Plans:    plans,
		Versions: versions,
		Changes:  changes,
	}, nil
}

func (s *Service) enrichTasks(tasks []models.PlanTask) []PlanTaskEnriched {
	if len(tasks) == 0 {
		return []PlanTaskEnriched{}
	}
	topicIDs := make([]string, 0)
	for _, t := range tasks {
		if t.TopicID != nil && *t.TopicID != "" {
			topicIDs = append(topicIDs, *t.TopicID)
		}
	}
	topicMap := make(map[string]models.SyllabusTopic)
	subjMap := make(map[string]models.SyllabusSubject)
	slugMap := make(map[string]string)

	if len(topicIDs) > 0 {
		var topics []models.SyllabusTopic
		_ = s.db.Where("id IN ?", topicIDs).Find(&topics).Error
		var subIDs []string
		for _, tp := range topics {
			topicMap[tp.ID] = tp
			subIDs = append(subIDs, tp.SubjectID)
		}
		if len(subIDs) > 0 {
			var subs []models.SyllabusSubject
			_ = s.db.Where("id IN ?", subIDs).Find(&subs).Error
			for _, sb := range subs {
				subjMap[sb.ID] = sb
			}
		}
		var chaps []models.Chapter
		_ = s.db.Select("topic_id, slug").Where("topic_id IN ?", topicIDs).Find(&chaps).Error
		for _, ch := range chaps {
			slugMap[ch.TopicID] = ch.Slug
		}
	}

	out := make([]PlanTaskEnriched, 0, len(tasks))
	for _, t := range tasks {
		item := PlanTaskEnriched{PlanTask: t}
		if t.TopicID != nil {
			if tp, ok := topicMap[*t.TopicID]; ok {
				item.TopicTitle = tp.Title
				item.SubjectName = subjMap[tp.SubjectID].Name
				item.ChapterSlug = slugMap[tp.ID]
			}
		}
		out = append(out, item)
	}
	return out
}

func buildDeterministicTasks(
	planID string,
	version int,
	userID string,
	startDate time.Time,
	horizon int,
	dailyCapMinutes int,
	bufferDay int,
	pendingTopics []models.SyllabusTopic,
	dueRevs []models.RevisionSchedule,
	weakSet map[string]bool,
	prereqMap map[string][]string,
	db *gorm.DB,
) []models.PlanTask {
	tasks := make([]models.PlanTask, 0)
	dayLoad := make(map[string]int)

	// Schedule due revisions first (30% cap per day)
	revIdx := 0
	for offset := 0; offset < horizon && revIdx < len(dueRevs); offset++ {
		d := startDate.AddDate(0, 0, offset)
		dStr := d.Format("2006-01-02")
		revCap := int(float64(dailyCapMinutes) * 0.35)
		for revIdx < len(dueRevs) {
			rev := dueRevs[revIdx]
			if dayLoad[dStr]+45 > revCap {
				break
			}
			var t models.SyllabusTopic
			_ = db.Where("id = ?", rev.TopicID).First(&t).Error
			tid := rev.TopicID
			tasks = append(tasks, models.PlanTask{
				ID:               models.NewUUID(),
				PlanID:           planID,
				PlanVersion:      version,
				UserID:           userID,
				TopicID:          &tid,
				Title:            fmt.Sprintf("Revise: %s", t.Title),
				ActivityType:     "revision",
				ScheduledDate:    dStr,
				EstimatedMinutes: 45,
				Priority:         5,
				Status:           "pending",
			})
			dayLoad[dStr] += 45
			revIdx++
		}
	}

	// Schedule pending syllabus topics respecting daily cap and buffer day
	topicIdx := 0
	for offset := 0; offset < horizon; offset++ {
		d := startDate.AddDate(0, 0, offset)
		dStr := d.Format("2006-01-02")

		// Buffer / consolidation day
		if int(d.Weekday()) == bufferDay && offset > 0 {
			if dayLoad[dStr]+60 <= dailyCapMinutes {
				tasks = append(tasks, models.PlanTask{
					ID:               models.NewUUID(),
					PlanID:           planID,
					PlanVersion:      version,
					UserID:           userID,
					Title:            "Weekly Consolidation, MCQ Drill & Buffer Catch-up",
					ActivityType:     "buffer",
					ScheduledDate:    dStr,
					EstimatedMinutes: minInt(120, dailyCapMinutes-dayLoad[dStr]),
					Priority:         3,
					Status:           "pending",
				})
			}
			continue
		}

		for topicIdx < len(pendingTopics) {
			t := pendingTopics[topicIdx]
			mins := int(math.Round(t.EstimatedHours * 60))
			if mins < 45 {
				mins = 45
			}
			if mins > dailyCapMinutes {
				mins = dailyCapMinutes
			}
			if dayLoad[dStr]+mins > dailyCapMinutes {
				break
			}
			tid := t.ID
			prio := 3
			if weakSet[t.ID] || t.PriorityWeight >= 8 {
				prio = 5
			} else if t.PriorityWeight >= 6 {
				prio = 4
			}
			tasks = append(tasks, models.PlanTask{
				ID:               models.NewUUID(),
				PlanID:           planID,
				PlanVersion:      version,
				UserID:           userID,
				TopicID:          &tid,
				Title:            fmt.Sprintf("Study: %s", t.Title),
				ActivityType:     "reading",
				ScheduledDate:    dStr,
				EstimatedMinutes: mins,
				Priority:         prio,
				Status:           "pending",
			})
			dayLoad[dStr] += mins
			topicIdx++
		}
	}

	return tasks
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func parseDateFlexible(s string) (time.Time, error) {
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, nil
		}
	}
	return time.Parse(time.RFC3339, s)
}
