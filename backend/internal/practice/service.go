package practice

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"github.com/syllabusos/backend/internal/study_sessions"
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

type QuestionDTO struct {
	models.Question
	Options      []models.QuestionOption `json:"options"`
	TopicIDs     []string                `json:"topic_ids"`
	TopicTitles  []string                `json:"topic_titles"`
	SubjectNames []string                `json:"subject_names"`
}

type QuestionQuery struct {
	SubjectID string
	TopicID   string
	ExamStage string
	IsPYQ     string
	Limit     int
}

type CreateQuizInput struct {
	Title            string   `json:"title"`
	Mode             string   `json:"mode"` // subject, chapter, random, timed, pyq, practice
	SubjectID        *string  `json:"subject_id"`
	TopicID          *string  `json:"topic_id"`
	ExamStage        string   `json:"exam_stage"`
	Count            int      `json:"count"`
	TimeLimitSeconds int      `json:"time_limit_seconds"`
	QuestionIDs      []string `json:"question_ids"`
}

type QuizAttemptDetail struct {
	Attempt   models.QuizAttempt    `json:"attempt"`
	Questions []QuestionDTO         `json:"questions"`
	Responses []models.QuizResponse `json:"responses"`
}

type SubmitQuizItem struct {
	QuestionID        string   `json:"question_id"`
	SelectedOptionIDs []string `json:"selected_option_ids"`
	IsBookmarked      bool     `json:"is_bookmarked"`
	TimeSpentSeconds  int      `json:"time_spent_seconds"`
}

type SubmitQuizInput struct {
	Responses        []SubmitQuizItem `json:"responses"`
	TimeTakenSeconds int              `json:"time_taken_seconds"`
}

type QuizResultResponse struct {
	Attempt           models.QuizAttempt    `json:"attempt"`
	Responses         []models.QuizResponse `json:"responses"`
	Questions         []QuestionDTO         `json:"questions"`
	AvgTimePerQSec    float64               `json:"avg_time_per_question_sec"`
	TopicBreakdown    []TopicScore          `json:"topic_breakdown"`
}

type TopicScore struct {
	TopicID   string  `json:"topic_id"`
	Title     string  `json:"title"`
	Total     int     `json:"total"`
	Correct   int     `json:"correct"`
	Accuracy  float64 `json:"accuracy"`
}

type StartMockInput struct {
	MockTestID string `json:"mock_test_id"`
}

type CreateMockInput struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	ExamStage       string   `json:"exam_stage"`
	DurationMinutes int      `json:"duration_minutes"`
	SubjectID       string   `json:"subject_id"`
	QuestionCount   int      `json:"question_count"`
}

func (s *Service) ListQuestions(q QuestionQuery) ([]QuestionDTO, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}

	var questions []models.Question
	tx := s.db.Where("is_published = ?", true)
	if q.ExamStage != "" {
		tx = tx.Where("exam_stage = ?", q.ExamStage)
	}
	if q.IsPYQ == "true" {
		tx = tx.Where("is_pyq = ?", true)
	} else if q.IsPYQ == "false" {
		tx = tx.Where("is_pyq = ?", false)
	}

	if q.TopicID != "" || q.SubjectID != "" {
		var topicIDs []string
		if q.TopicID != "" {
			topicIDs = []string{q.TopicID}
		} else {
			var topics []models.SyllabusTopic
			_ = s.db.Select("id").Where("subject_id = ?", q.SubjectID).Find(&topics).Error
			for _, t := range topics {
				topicIDs = append(topicIDs, t.ID)
			}
		}
		if len(topicIDs) == 0 {
			return []QuestionDTO{}, nil
		}
		var qtm []models.QuestionTopicMapping
		_ = s.db.Where("topic_id IN ?", topicIDs).Find(&qtm).Error
		qids := make([]string, 0, len(qtm))
		for _, m := range qtm {
			qids = append(qids, m.QuestionID)
		}
		if len(qids) == 0 {
			return []QuestionDTO{}, nil
		}
		tx = tx.Where("id IN ?", qids)
	}

	if err := tx.Order("is_pyq DESC, pyq_year DESC, created_at DESC").Limit(q.Limit).Find(&questions).Error; err != nil {
		return nil, err
	}
	return s.enrichQuestions(questions, false), nil
}

func (s *Service) CreateQuiz(userID string, input CreateQuizInput) (*QuizAttemptDetail, error) {
	if input.Mode == "" {
		input.Mode = "practice"
	}
	if input.Count <= 0 || input.Count > 100 {
		input.Count = 10
	}

	var questions []models.Question
	if len(input.QuestionIDs) > 0 {
		if err := s.db.Where("id IN ? AND is_published = ?", input.QuestionIDs, true).Find(&questions).Error; err != nil {
			return nil, err
		}
	} else {
		q := QuestionQuery{
			ExamStage: input.ExamStage,
			Limit:     input.Count,
		}
		if input.SubjectID != nil {
			q.SubjectID = *input.SubjectID
		}
		if input.TopicID != nil {
			q.TopicID = *input.TopicID
		}
		if input.Mode == "pyq" {
			q.IsPYQ = "true"
		}
		dtos, err := s.ListQuestions(q)
		if err != nil {
			return nil, err
		}
		for _, d := range dtos {
			questions = append(questions, d.Question)
		}
	}

	if len(questions) == 0 {
		return nil, middleware.NewAppError(http.StatusNotFound, "no_questions", "No questions matched the selected criteria")
	}

	maxScore := 0.0
	for _, q := range questions {
		maxScore += q.Marks
	}

	title := input.Title
	if title == "" {
		title = fmt.Sprintf("%s Quiz (%d Qs)", capitalize(input.Mode), len(questions))
	}

	attempt := &models.QuizAttempt{
		ID:               models.NewUUID(),
		UserID:           userID,
		Title:            title,
		Mode:             input.Mode,
		SubjectID:        input.SubjectID,
		TopicID:          input.TopicID,
		TotalQuestions:   len(questions),
		UnattemptedCount: len(questions),
		MaxScore:         maxScore,
		TimeLimitSeconds: input.TimeLimitSeconds,
		Status:           "in_progress",
		StartedAt:        time.Now().UTC(),
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(attempt).Error; err != nil {
			return err
		}
		for _, q := range questions {
			resp := &models.QuizResponse{
				ID:                    models.NewUUID(),
				QuizAttemptID:         attempt.ID,
				QuestionID:            q.ID,
				SelectedOptionIDsJSON: "[]",
			}
			if err := tx.Create(resp).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	dtos := s.enrichQuestions(questions, true)
	var resps []models.QuizResponse
	_ = s.db.Where("quiz_attempt_id = ?", attempt.ID).Find(&resps).Error

	return &QuizAttemptDetail{
		Attempt:   *attempt,
		Questions: dtos,
		Responses: resps,
	}, nil
}

func (s *Service) SubmitQuiz(userID, attemptID string, input SubmitQuizInput) (*QuizResultResponse, error) {
	var attempt models.QuizAttempt
	if err := s.db.Where("id = ? AND user_id = ?", attemptID, userID).First(&attempt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "quiz_not_found", "Quiz attempt not found")
		}
		return nil, err
	}
	if attempt.Status == "submitted" {
		return s.GetQuizResult(userID, attemptID)
	}

	var existingResps []models.QuizResponse
	if err := s.db.Where("quiz_attempt_id = ?", attempt.ID).Find(&existingResps).Error; err != nil {
		return nil, err
	}

	inputByQ := make(map[string]SubmitQuizItem, len(input.Responses))
	qIDs := make([]string, 0, len(existingResps))
	for _, r := range existingResps {
		qIDs = append(qIDs, r.QuestionID)
	}
	for _, item := range input.Responses {
		inputByQ[item.QuestionID] = item
	}

	var questions []models.Question
	_ = s.db.Where("id IN ?", qIDs).Find(&questions).Error
	qMap := make(map[string]models.Question, len(questions))
	for _, q := range questions {
		qMap[q.ID] = q
	}

	var options []models.QuestionOption
	_ = s.db.Where("question_id IN ?", qIDs).Find(&options).Error
	correctOptsByQ := make(map[string]map[string]bool)
	for _, o := range options {
		if o.IsCorrect {
			if correctOptsByQ[o.QuestionID] == nil {
				correctOptsByQ[o.QuestionID] = make(map[string]bool)
			}
			correctOptsByQ[o.QuestionID][o.ID] = true
		}
	}

	now := time.Now().UTC()
	correctCount := 0
	incorrectCount := 0
	unattemptedCount := 0
	score := 0.0
	totalQTime := 0

	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, er := range existingResps {
			q := qMap[er.QuestionID]
			sub, hasSub := inputByQ[er.QuestionID]
			selected := []string{}
			isBookmarked := er.IsBookmarked
			tSpent := 0
			if hasSub {
				selected = sub.SelectedOptionIDs
				isBookmarked = sub.IsBookmarked
				tSpent = sub.TimeSpentSeconds
				totalQTime += tSpent
			}

			attempted := len(selected) > 0
			isCorrect := false
			if !attempted {
				unattemptedCount++
			} else {
				expected := correctOptsByQ[er.QuestionID]
				if len(selected) == len(expected) && len(expected) > 0 {
					allMatch := true
					for _, sid := range selected {
						if !expected[sid] {
							allMatch = false
							break
						}
					}
					isCorrect = allMatch
				}
				if isCorrect {
					correctCount++
					score += q.Marks
				} else {
					incorrectCount++
					score -= q.NegativeMarks
				}
			}

			selBytes, _ := json.Marshal(selected)
			if err := tx.Model(&er).Updates(map[string]any{
				"selected_option_ids_json": string(selBytes),
				"is_correct":               isCorrect,
				"is_attempted":             attempted,
				"is_bookmarked":            isBookmarked,
				"time_spent_seconds":       tSpent,
			}).Error; err != nil {
				return err
			}

			if isBookmarked {
				var cnt int64
				_ = tx.Model(&models.Bookmark{}).
					Where("user_id = ? AND entity_type = 'question' AND entity_id = ?", userID, er.QuestionID).
					Count(&cnt).Error
				if cnt == 0 {
					_ = tx.Create(&models.Bookmark{
						ID:         models.NewUUID(),
						UserID:     userID,
						EntityType: "question",
						EntityID:   er.QuestionID,
						Label:      truncateStr(q.Prompt, 80),
					}).Error
				}
			}
		}

		attemptedTotal := correctCount + incorrectCount
		accuracy := 0.0
		if attemptedTotal > 0 {
			accuracy = float64(correctCount) * 100.0 / float64(attemptedTotal)
		}
		timeTaken := input.TimeTakenSeconds
		if timeTaken <= 0 {
			timeTaken = totalQTime
		}

		if err := tx.Model(&attempt).Updates(map[string]any{
			"correct_count":      correctCount,
			"incorrect_count":    incorrectCount,
			"unattempted_count":  unattemptedCount,
			"score":              score,
			"accuracy_percent":   accuracy,
			"time_taken_seconds": timeTaken,
			"status":             "submitted",
			"submitted_at":       now,
		}).Error; err != nil {
			return err
		}

		// Update streak and flag weak topics if accuracy < 50%
		_ = study_sessions.UpdateUserStreak(tx, userID, now.Format("2006-01-02"))
		if attempt.TopicID != nil && *attempt.TopicID != "" && attemptedTotal > 0 {
			isWeak := accuracy < 50.0
			_ = tx.Model(&models.TopicProgress{}).
				Where("user_id = ? AND topic_id = ?", userID, *attempt.TopicID).
				Update("is_weak", isWeak).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.onEvent != nil {
		s.onEvent(userID, "quiz_submitted")
	}
	return s.GetQuizResult(userID, attemptID)
}

func (s *Service) GetQuizResult(userID, attemptID string) (*QuizResultResponse, error) {
	var attempt models.QuizAttempt
	if err := s.db.Where("id = ? AND user_id = ?", attemptID, userID).First(&attempt).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "quiz_not_found", "Quiz attempt not found")
	}
	var resps []models.QuizResponse
	_ = s.db.Where("quiz_attempt_id = ?", attempt.ID).Find(&resps).Error

	qids := make([]string, 0, len(resps))
	totalTime := 0
	for _, r := range resps {
		qids = append(qids, r.QuestionID)
		totalTime += r.TimeSpentSeconds
	}
	var questions []models.Question
	if len(qids) > 0 {
		_ = s.db.Where("id IN ?", qids).Find(&questions).Error
	}
	hideAnswers := attempt.Status != "submitted"
	dtos := s.enrichQuestions(questions, hideAnswers)

	avgTime := 0.0
	if len(resps) > 0 {
		if totalTime > 0 {
			avgTime = float64(totalTime) / float64(len(resps))
		} else if attempt.TimeTakenSeconds > 0 {
			avgTime = float64(attempt.TimeTakenSeconds) / float64(len(resps))
		}
	}

	// Topic breakdown
	var qtms []models.QuestionTopicMapping
	if len(qids) > 0 {
		_ = s.db.Where("question_id IN ?", qids).Find(&qtms).Error
	}
	qToTopics := make(map[string][]string)
	tIDSet := make(map[string]bool)
	for _, m := range qtms {
		qToTopics[m.QuestionID] = append(qToTopics[m.QuestionID], m.TopicID)
		tIDSet[m.TopicID] = true
	}
	var tIDs []string
	for tid := range tIDSet {
		tIDs = append(tIDs, tid)
	}
	tTitleMap := make(map[string]string)
	if len(tIDs) > 0 {
		var topics []models.SyllabusTopic
		_ = s.db.Where("id IN ?", tIDs).Find(&topics).Error
		for _, t := range topics {
			tTitleMap[t.ID] = t.Title
		}
	}

	stats := make(map[string]*TopicScore)
	for _, r := range resps {
		for _, tid := range qToTopics[r.QuestionID] {
			st, ok := stats[tid]
			if !ok {
				st = &TopicScore{TopicID: tid, Title: tTitleMap[tid]}
				stats[tid] = st
			}
			st.Total++
			if r.IsCorrect {
				st.Correct++
			}
		}
	}
	breakdown := make([]TopicScore, 0, len(stats))
	for _, st := range stats {
		if st.Total > 0 {
			st.Accuracy = float64(st.Correct) * 100.0 / float64(st.Total)
		}
		breakdown = append(breakdown, *st)
	}
	sort.Slice(breakdown, func(i, j int) bool { return breakdown[i].Title < breakdown[j].Title })

	return &QuizResultResponse{
		Attempt:        attempt,
		Responses:      resps,
		Questions:      dtos,
		AvgTimePerQSec: avgTime,
		TopicBreakdown: breakdown,
	}, nil
}

func (s *Service) History(userID string) ([]models.QuizAttempt, error) {
	var list []models.QuizAttempt
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Limit(50).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// Mock Tests
func (s *Service) ListMocks(userID string) ([]models.MockTest, error) {
	var list []models.MockTest
	if err := s.db.Where("is_public = ? OR user_id = ?", true, userID).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreateMock(userID string, input CreateMockInput) (*models.MockTest, error) {
	if input.Title == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_title", "Mock test title is required")
	}
	if input.DurationMinutes <= 0 {
		input.DurationMinutes = 60
	}
	if input.QuestionCount <= 0 || input.QuestionCount > 100 {
		input.QuestionCount = 15
	}
	dtos, err := s.ListQuestions(QuestionQuery{
		SubjectID: input.SubjectID,
		ExamStage: input.ExamStage,
		Limit:     input.QuestionCount,
	})
	if err != nil {
		return nil, err
	}
	if len(dtos) == 0 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "no_questions", "No questions found to build this mock test")
	}
	qids := make([]string, 0, len(dtos))
	for _, d := range dtos {
		qids = append(qids, d.ID)
	}
	rawIDs, _ := json.Marshal(qids)
	mt := &models.MockTest{
		ID:              models.NewUUID(),
		UserID:          &userID,
		Title:           input.Title,
		Description:     input.Description,
		ExamStage:       defaultStr(input.ExamStage, "prelims"),
		DurationMinutes: input.DurationMinutes,
		TotalQuestions:  len(qids),
		QuestionIDsJSON: string(rawIDs),
		IsPublic:        false,
	}
	if err := s.db.Create(mt).Error; err != nil {
		return nil, err
	}
	return mt, nil
}

func (s *Service) StartMock(userID, mockID string) (map[string]any, error) {
	var mt models.MockTest
	if err := s.db.Where("id = ? AND (is_public = ? OR user_id = ?)", mockID, true, userID).First(&mt).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "mock_not_found", "Mock test not found")
	}
	var qids []string
	_ = json.Unmarshal([]byte(mt.QuestionIDsJSON), &qids)

	quiz, err := s.CreateQuiz(userID, CreateQuizInput{
		Title:            mt.Title,
		Mode:             "timed",
		ExamStage:        mt.ExamStage,
		TimeLimitSeconds: mt.DurationMinutes * 60,
		QuestionIDs:      qids,
	})
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	mta := &models.MockTestAttempt{
		ID:            models.NewUUID(),
		MockTestID:    mt.ID,
		UserID:        userID,
		QuizAttemptID: &quiz.Attempt.ID,
		Status:        "in_progress",
		MaxScore:      quiz.Attempt.MaxScore,
		StartedAt:     now,
		ExpiresAt:     now.Add(time.Duration(mt.DurationMinutes) * time.Minute),
	}
	if err := s.db.Create(mta).Error; err != nil {
		return nil, err
	}
	return map[string]any{
		"mock_attempt": mta,
		"mock_test":    mt,
		"quiz":         quiz,
	}, nil
}

func (s *Service) SubmitMock(userID, mockAttemptID string, input SubmitQuizInput) (map[string]any, error) {
	var mta models.MockTestAttempt
	if err := s.db.Where("id = ? AND user_id = ?", mockAttemptID, userID).First(&mta).Error; err != nil {
		return nil, middleware.NewAppError(http.StatusNotFound, "mock_attempt_not_found", "Mock test attempt not found")
	}
	if mta.QuizAttemptID == nil {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_mock_attempt", "Missing linked quiz attempt")
	}
	res, err := s.SubmitQuiz(userID, *mta.QuizAttemptID, input)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	status := "submitted"
	if now.After(mta.ExpiresAt) {
		status = "auto_submitted"
	}
	_ = s.db.Model(&mta).Updates(map[string]any{
		"status":           status,
		"score":            res.Attempt.Score,
		"max_score":        res.Attempt.MaxScore,
		"accuracy_percent": res.Attempt.AccuracyPercent,
		"submitted_at":     now,
	}).Error
	_ = s.db.Where("id = ?", mta.ID).First(&mta).Error
	return map[string]any{
		"mock_attempt": mta,
		"result":       res,
	}, nil
}

func (s *Service) MockHistory(userID string) ([]models.MockTestAttempt, error) {
	var list []models.MockTestAttempt
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) enrichQuestions(questions []models.Question, hideCorrect bool) []QuestionDTO {
	if len(questions) == 0 {
		return []QuestionDTO{}
	}
	qids := make([]string, 0, len(questions))
	for _, q := range questions {
		qids = append(qids, q.ID)
	}
	var opts []models.QuestionOption
	_ = s.db.Where("question_id IN ?", qids).Order("sort_order ASC").Find(&opts).Error
	optsByQ := make(map[string][]models.QuestionOption)
	for _, o := range opts {
		if hideCorrect {
			o.IsCorrect = false
		}
		optsByQ[o.QuestionID] = append(optsByQ[o.QuestionID], o)
	}

	var qtms []models.QuestionTopicMapping
	_ = s.db.Where("question_id IN ?", qids).Find(&qtms).Error
	tidsByQ := make(map[string][]string)
	tset := make(map[string]bool)
	for _, m := range qtms {
		tidsByQ[m.QuestionID] = append(tidsByQ[m.QuestionID], m.TopicID)
		tset[m.TopicID] = true
	}

	var tids []string
	for tid := range tset {
		tids = append(tids, tid)
	}
	topicMap := make(map[string]models.SyllabusTopic)
	subjMap := make(map[string]models.SyllabusSubject)
	if len(tids) > 0 {
		var topics []models.SyllabusTopic
		_ = s.db.Where("id IN ?", tids).Find(&topics).Error
		var sids []string
		for _, t := range topics {
			topicMap[t.ID] = t
			sids = append(sids, t.SubjectID)
		}
		if len(sids) > 0 {
			var subs []models.SyllabusSubject
			_ = s.db.Where("id IN ?", sids).Find(&subs).Error
			for _, sb := range subs {
				subjMap[sb.ID] = sb
			}
		}
	}

	out := make([]QuestionDTO, 0, len(questions))
	for _, q := range questions {
		tids := tidsByQ[q.ID]
		titles := make([]string, 0, len(tids))
		snames := make([]string, 0, len(tids))
		for _, tid := range tids {
			if t, ok := topicMap[tid]; ok {
				titles = append(titles, t.Title)
				if sb, ok2 := subjMap[t.SubjectID]; ok2 {
					snames = append(snames, sb.Name)
				}
			}
		}
		dto := QuestionDTO{
			Question:     q,
			Options:      optsByQ[q.ID],
			TopicIDs:     tids,
			TopicTitles:  titles,
			SubjectNames: snames,
		}
		if hideCorrect {
			dto.Explanation = ""
		}
		out = append(out, dto)
	}
	return out
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-32) + s[1:]
}

func defaultStr(s, fb string) string {
	if s == "" {
		return fb
	}
	return s
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
