package analytics

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/progress"
	"gorm.io/gorm"
)

type Service struct {
	db          *gorm.DB
	progressSvc *progress.Service
}

func NewService(db *gorm.DB, progressSvc *progress.Service) *Service {
	return &Service{db: db, progressSvc: progressSvc}
}

type OverviewMetrics struct {
	OverallCoveragePercent float64 `json:"overall_coverage_percent"`
	PrelimsCoveragePercent float64 `json:"prelims_coverage_percent"`
	CSATCoveragePercent    float64 `json:"csat_coverage_percent"`
	MainsCoveragePercent   float64 `json:"mains_coverage_percent"`
	CompletedTopics        int     `json:"completed_topics"`
	TotalTopics            int     `json:"total_topics"`
	MasteredTopics         int     `json:"mastered_topics"`
	WeakTopicsCount        int     `json:"weak_topics_count"`

	TotalStudyHours        float64 `json:"total_study_hours"`
	AvgDailyStudyMinutes   float64 `json:"avg_daily_study_minutes"`
	WeeklyStudyHours       float64 `json:"weekly_study_hours"`
	CurrentStreak          int     `json:"current_streak"`
	LongestStreak          int     `json:"longest_streak"`

	RevisionsDueCount      int64   `json:"revisions_due_count"`
	RevisionsOverdueCount  int64   `json:"revisions_overdue_count"`
	RevisionsCompleted     int64   `json:"revisions_completed"`
	RevisionCompletionRate float64 `json:"revision_completion_rate"`

	MCQAccuracyPercent     float64 `json:"mcq_accuracy_percent"`
	QuizzesCompleted       int64   `json:"quizzes_completed"`

	MissedTasksCount       int64   `json:"missed_tasks_count"`
	PlanHealthScore        int     `json:"plan_health_score"`
	PreparationDebtMinutes int     `json:"preparation_debt_minutes"`
	DebtBreakdown          DebtBreakdown `json:"debt_breakdown"`
	UpcomingMilestone      string  `json:"upcoming_milestone"`
	DaysToExam             int     `json:"days_to_exam"`
}

type DebtBreakdown struct {
	MissedTasks       int64    `json:"missed_tasks"`
	OverdueRevisions  int64    `json:"overdue_revisions"`
	WeakTopics        int      `json:"weak_topics"`
	UnpracticedTopics int      `json:"unpracticed_topics"`
	Suggestions       []string `json:"suggestions"`
}

type DailyActivity struct {
	Date           string `json:"date"`
	StudyMinutes   int    `json:"study_minutes"`
	CompletedTasks int    `json:"completed_tasks"`
	RevisionsCount int    `json:"revisions_count"`
	QuizzesCount   int    `json:"quizzes_count"`
	IntensityLevel int    `json:"intensity_level"` // 0..4 for GitHub-style heatmap
}

type SubjectAnalytics struct {
	SubjectID       string  `json:"subject_id"`
	SubjectName     string  `json:"subject_name"`
	TotalTopics     int     `json:"total_topics"`
	CompletedTopics int     `json:"completed_topics"`
	CoveragePercent float64 `json:"coverage_percent"`
	WeakTopics      int     `json:"weak_topics"`
	MCQAccuracy     float64 `json:"mcq_accuracy"`
	StudyMinutes    int     `json:"study_minutes"`
}

type PerformancePoint struct {
	Date     string  `json:"date"`
	Title    string  `json:"title"`
	Accuracy float64 `json:"accuracy"`
	Score    float64 `json:"score"`
	MaxScore float64 `json:"max_score"`
}

func (s *Service) GetOverview(userID string) (*OverviewMetrics, error) {
	progOv, err := s.progressSvc.GetOverview(userID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	sevenDaysAgo := now.AddDate(0, 0, -6)

	var sessions []models.StudySession
	_ = s.db.Where("user_id = ? AND status = 'completed'", userID).Find(&sessions).Error
	totalSecs := 0
	weeklySecs := 0
	activeDays := make(map[string]bool)
	for _, ss := range sessions {
		totalSecs += ss.AccumulatedSeconds
		d := ss.StartedAt.Format("2006-01-02")
		activeDays[d] = true
		if !ss.StartedAt.Before(sevenDaysAgo) {
			weeklySecs += ss.AccumulatedSeconds
		}
	}

	avgDailyMin := 0.0
	if len(activeDays) > 0 {
		avgDailyMin = (float64(totalSecs) / 60.0) / float64(len(activeDays))
	}

	var streak models.UserStreak
	_ = s.db.Where("user_id = ?", userID).First(&streak).Error

	var revDue, revOverdue, revComp int64
	_ = s.db.Model(&models.RevisionSchedule{}).Where("user_id = ? AND status = 'due' OR (user_id = ? AND status = 'scheduled' AND scheduled_date = ?)", userID, userID, today).Count(&revDue).Error
	_ = s.db.Model(&models.RevisionSchedule{}).Where("user_id = ? AND (status = 'overdue' OR (status IN ('scheduled', 'due') AND scheduled_date < ?))", userID, today).Count(&revOverdue).Error
	_ = s.db.Model(&models.RevisionHistory{}).Where("user_id = ?", userID).Count(&revComp).Error

	revRate := 0.0
	if revComp+revDue+revOverdue > 0 {
		revRate = float64(revComp) * 100.0 / float64(revComp+revDue+revOverdue)
	}

	var quizzes []models.QuizAttempt
	_ = s.db.Where("user_id = ? AND status = 'submitted'", userID).Find(&quizzes).Error
	accSum := 0.0
	for _, q := range quizzes {
		accSum += q.AccuracyPercent
	}
	mcqAcc := 0.0
	if len(quizzes) > 0 {
		mcqAcc = accSum / float64(len(quizzes))
	}

	var missedTasks int64
	_ = s.db.Model(&models.PlanTask{}).Where("user_id = ? AND (status = 'overdue' OR (status = 'pending' AND scheduled_date < ?))", userID, today).Count(&missedTasks).Error

	var unpracticed int
	var progs []models.TopicProgress
	_ = s.db.Where("user_id = ?", userID).Find(&progs).Error
	for _, p := range progs {
		if (p.Status == "read" || p.Status == "notes_ready") && p.Status != "practiced" && p.Status != "mastered" {
			unpracticed++
		}
	}

	debtMins := int(missedTasks)*60 + int(revOverdue)*30 + progOv.WeakTopicsCount*45
	health := 100 - int(missedTasks)*8 - int(revOverdue)*6
	if health < 15 {
		health = 15
	}

	suggestions := []string{}
	if revOverdue > 0 {
		suggestions = append(suggestions, fmt.Sprintf("Clear %d overdue revision(s) in 20-minute sprint blocks first.", revOverdue))
	}
	if missedTasks > 0 {
		suggestions = append(suggestions, fmt.Sprintf("Run Adaptive Replan to redistribute %d overdue task(s) across the next 10 days.", missedTasks))
	}
	if progOv.WeakTopicsCount > 0 {
		suggestions = append(suggestions, fmt.Sprintf("Schedule targeted MCQ drills on %d weak topic(s).", progOv.WeakTopicsCount))
	}
	if len(suggestions) == 0 {
		suggestions = append(suggestions, "Preparation debt is low. Maintain daily consistency and weekly mock practice.")
	}

	milestone := "Configure your exam goal to track countdown"
	daysToExam := 0
	var goal models.ExamGoal
	if err := s.db.Where("user_id = ? AND is_current = ?", userID, true).First(&goal).Error; err == nil {
		dateStr := goal.TargetExamDate
		if len(dateStr) >= 10 {
			dateStr = dateStr[:10]
		}
		if exDate, err := time.Parse("2006-01-02", dateStr); err == nil {
			daysToExam = int(math.Ceil(exDate.Sub(now).Hours() / 24))
			milestone = fmt.Sprintf("%s (%s)", goal.TargetAttempt, dateStr)
		}
	}

	return &OverviewMetrics{
		OverallCoveragePercent: progOv.OverallCoveragePercent,
		PrelimsCoveragePercent: progOv.PrelimsCoveragePercent,
		CSATCoveragePercent:    progOv.CSATCoveragePercent,
		MainsCoveragePercent:   progOv.MainsCoveragePercent,
		CompletedTopics:        progOv.CompletedTopics,
		TotalTopics:            progOv.TotalTopics,
		MasteredTopics:         progOv.MasteredTopicsCount,
		WeakTopicsCount:        progOv.WeakTopicsCount,
		TotalStudyHours:        math.Round((float64(totalSecs)/3600.0)*10) / 10,
		AvgDailyStudyMinutes:   math.Round(avgDailyMin*10) / 10,
		WeeklyStudyHours:       math.Round((float64(weeklySecs)/3600.0)*10) / 10,
		CurrentStreak:          streak.CurrentStreak,
		LongestStreak:          streak.LongestStreak,
		RevisionsDueCount:      revDue,
		RevisionsOverdueCount:  revOverdue,
		RevisionsCompleted:     revComp,
		RevisionCompletionRate: math.Round(revRate*10) / 10,
		MCQAccuracyPercent:     math.Round(mcqAcc*10) / 10,
		QuizzesCompleted:       int64(len(quizzes)),
		MissedTasksCount:       missedTasks,
		PlanHealthScore:        health,
		PreparationDebtMinutes: debtMins,
		DebtBreakdown: DebtBreakdown{
			MissedTasks:       missedTasks,
			OverdueRevisions:  revOverdue,
			WeakTopics:        progOv.WeakTopicsCount,
			UnpracticedTopics: unpracticed,
			Suggestions:       suggestions,
		},
		UpcomingMilestone: milestone,
		DaysToExam:        daysToExam,
	}, nil
}

func (s *Service) GetSubjects(userID string) ([]SubjectAnalytics, error) {
	progOv, err := s.progressSvc.GetOverview(userID)
	if err != nil {
		return nil, err
	}

	// Study minutes per subject
	var sessions []models.StudySession
	_ = s.db.Where("user_id = ? AND status = 'completed' AND topic_id IS NOT NULL", userID).Find(&sessions).Error
	var topics []models.SyllabusTopic
	_ = s.db.Find(&topics).Error
	topicSubj := make(map[string]string, len(topics))
	for _, t := range topics {
		topicSubj[t.ID] = t.SubjectID
	}
	subjMinutes := make(map[string]int)
	for _, ss := range sessions {
		if ss.TopicID != nil {
			sid := topicSubj[*ss.TopicID]
			subjMinutes[sid] += (ss.AccumulatedSeconds + 59) / 60
		}
	}

	// Quiz accuracy per subject
	var quizzes []models.QuizAttempt
	_ = s.db.Where("user_id = ? AND status = 'submitted' AND subject_id IS NOT NULL", userID).Find(&quizzes).Error
	subjAccSum := make(map[string]float64)
	subjAccCnt := make(map[string]int)
	for _, q := range quizzes {
		if q.SubjectID != nil {
			subjAccSum[*q.SubjectID] += q.AccuracyPercent
			subjAccCnt[*q.SubjectID]++
		}
	}

	out := make([]SubjectAnalytics, 0, len(progOv.Subjects))
	for _, sb := range progOv.Subjects {
		acc := 0.0
		if subjAccCnt[sb.SubjectID] > 0 {
			acc = math.Round((subjAccSum[sb.SubjectID]/float64(subjAccCnt[sb.SubjectID]))*10) / 10
		}
		out = append(out, SubjectAnalytics{
			SubjectID:       sb.SubjectID,
			SubjectName:     sb.SubjectName,
			TotalTopics:     sb.TotalTopics,
			CompletedTopics: sb.CompletedTopics,
			CoveragePercent: math.Round(sb.CoveragePercent*10) / 10,
			WeakTopics:      sb.WeakTopics,
			MCQAccuracy:     acc,
			StudyMinutes:    subjMinutes[sb.SubjectID],
		})
	}
	return out, nil
}

func (s *Service) GetActivityHeatmap(userID string, days int) ([]DailyActivity, error) {
	if days <= 0 || days > 365 {
		days = 180
	}
	now := time.Now().UTC().Truncate(24 * time.Hour)
	start := now.AddDate(0, 0, -(days - 1))

	byDate := make(map[string]*DailyActivity, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		byDate[d] = &DailyActivity{Date: d}
	}

	var sessions []models.StudySession
	_ = s.db.Where("user_id = ? AND status = 'completed' AND started_at >= ?", userID, start).Find(&sessions).Error
	for _, ss := range sessions {
		d := ss.StartedAt.Format("2006-01-02")
		if act, ok := byDate[d]; ok {
			act.StudyMinutes += (ss.AccumulatedSeconds + 59) / 60
		}
	}

	var tasks []models.PlanTask
	_ = s.db.Where("user_id = ? AND status = 'completed' AND completed_at >= ?", userID, start).Find(&tasks).Error
	for _, t := range tasks {
		if t.CompletedAt != nil {
			d := t.CompletedAt.Format("2006-01-02")
			if act, ok := byDate[d]; ok {
				act.CompletedTasks++
			}
		}
	}

	var revs []models.RevisionHistory
	_ = s.db.Where("user_id = ? AND completed_at >= ?", userID, start).Find(&revs).Error
	for _, r := range revs {
		d := r.CompletedAt.Format("2006-01-02")
		if act, ok := byDate[d]; ok {
			act.RevisionsCount++
		}
	}

	var quizzes []models.QuizAttempt
	_ = s.db.Where("user_id = ? AND status = 'submitted' AND submitted_at >= ?", userID, start).Find(&quizzes).Error
	for _, q := range quizzes {
		if q.SubmittedAt != nil {
			d := q.SubmittedAt.Format("2006-01-02")
			if act, ok := byDate[d]; ok {
				act.QuizzesCount++
			}
		}
	}

	out := make([]DailyActivity, 0, days)
	for _, act := range byDate {
		score := act.StudyMinutes + act.CompletedTasks*30 + act.RevisionsCount*25 + act.QuizzesCount*25
		switch {
		case score == 0:
			act.IntensityLevel = 0
		case score < 60:
			act.IntensityLevel = 1
		case score < 150:
			act.IntensityLevel = 2
		case score < 270:
			act.IntensityLevel = 3
		default:
			act.IntensityLevel = 4
		}
		out = append(out, *act)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

func (s *Service) GetPerformance(userID string) ([]PerformancePoint, error) {
	var quizzes []models.QuizAttempt
	if err := s.db.Where("user_id = ? AND status = 'submitted'", userID).Order("submitted_at ASC").Limit(30).Find(&quizzes).Error; err != nil {
		return nil, err
	}
	out := make([]PerformancePoint, 0, len(quizzes))
	for _, q := range quizzes {
		d := q.StartedAt.Format("2006-01-02")
		if q.SubmittedAt != nil {
			d = q.SubmittedAt.Format("2006-01-02")
		}
		out = append(out, PerformancePoint{
			Date:     d,
			Title:    q.Title,
			Accuracy: math.Round(q.AccuracyPercent*10) / 10,
			Score:    math.Round(q.Score*100) / 100,
			MaxScore: q.MaxScore,
		})
	}
	return out, nil
}
