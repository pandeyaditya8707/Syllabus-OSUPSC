package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func NewUUID() string {
	return uuid.NewString()
}

func normalizeDateStr(s string) string {
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	return s
}

type User struct {
	ID                  string     `gorm:"primaryKey;type:text" json:"id"`
	Email               string     `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash        string     `gorm:"not null" json:"-"`
	FullName            string     `gorm:"not null" json:"full_name"`
	Role                string     `gorm:"not null;default:aspirant" json:"role"`
	IsActive            bool       `gorm:"not null;default:true" json:"is_active"`
	OnboardingCompleted bool       `gorm:"not null;default:false" json:"onboarding_completed"`
	LastLoginAt         *time.Time `json:"last_login_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = NewUUID()
	}
	return nil
}

type RefreshToken struct {
	ID         string     `gorm:"primaryKey;type:text" json:"id"`
	UserID     string     `gorm:"not null;index" json:"user_id"`
	TokenHash  string     `gorm:"uniqueIndex;not null" json:"-"`
	FamilyID   string     `gorm:"not null;index" json:"family_id"`
	ExpiresAt  time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	ReplacedBy *string    `json:"replaced_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (r *RefreshToken) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = NewUUID()
	}
	return nil
}

type UserPreference struct {
	ID                     string     `gorm:"primaryKey;type:text" json:"id"`
	UserID                 string     `gorm:"uniqueIndex;not null" json:"user_id"`
	Theme                  string     `gorm:"not null;default:light" json:"theme"`
	DailyStudyHours        float64    `gorm:"not null;default:6.0" json:"daily_study_hours"`
	WeeklyAvailabilityJSON string     `gorm:"not null" json:"weekly_availability_json"`
	PreferredSchedule      string     `gorm:"not null;default:morning" json:"preferred_schedule"`
	PreparationStage       string     `gorm:"not null;default:beginner" json:"preparation_stage"`
	PreferredResourcesJSON string     `gorm:"not null;default:'[]'" json:"preferred_resources_json"`
	RevisionIntervalsJSON  string     `gorm:"not null;default:'[1,7,21,45,90]'" json:"revision_intervals_json"`
	BufferDayOfWeek        int        `gorm:"not null;default:0" json:"buffer_day_of_week"`
	AIReadinessScore       float64    `gorm:"column:ai_readiness_score;not null;default:0" json:"ai_readiness_score"`
	AIProfileSummary       string     `gorm:"column:ai_profile_summary;not null;default:''" json:"ai_profile_summary"`
	AIStrengthsJSON        string     `gorm:"column:ai_strengths_json;not null;default:'[]'" json:"ai_strengths_json"`
	AIWeaknessesJSON       string     `gorm:"column:ai_weaknesses_json;not null;default:'[]'" json:"ai_weaknesses_json"`
	AIRecommendedFocusJSON string     `gorm:"column:ai_recommended_focus_json;not null;default:'[]'" json:"ai_recommended_focus_json"`
	AIEvaluationModel      string     `gorm:"column:ai_evaluation_model;not null;default:''" json:"ai_evaluation_model"`
	AILastEvaluatedAt      *time.Time `gorm:"column:ai_last_evaluated_at" json:"ai_last_evaluated_at,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

func (p *UserPreference) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = NewUUID()
	}
	return nil
}

type ExamGoal struct {
	ID              string     `gorm:"primaryKey;type:text" json:"id"`
	UserID          string     `gorm:"not null;index" json:"user_id"`
	TargetAttempt   string     `gorm:"not null" json:"target_attempt"`
	TargetExamDate  string     `gorm:"not null" json:"target_exam_date"`
	PrelimsDate     *string    `json:"prelims_date,omitempty"`
	MainsDate       *string    `json:"mains_date,omitempty"`
	OptionalSubject string     `gorm:"not null;default:''" json:"optional_subject"`
	DailyHours      float64    `gorm:"not null;default:6.0" json:"daily_hours"`
	WeeklyHours     float64    `gorm:"not null;default:40.0" json:"weekly_hours"`
	IsCurrent       bool       `gorm:"not null;default:true" json:"is_current"`
	Notes           string     `gorm:"not null;default:''" json:"notes"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (g *ExamGoal) BeforeCreate(tx *gorm.DB) error {
	if g.ID == "" {
		g.ID = NewUUID()
	}
	return nil
}

func (g *ExamGoal) AfterFind(tx *gorm.DB) error {
	g.TargetExamDate = normalizeDateStr(g.TargetExamDate)
	if g.PrelimsDate != nil {
		v := normalizeDateStr(*g.PrelimsDate)
		g.PrelimsDate = &v
	}
	if g.MainsDate != nil {
		v := normalizeDateStr(*g.MainsDate)
		g.MainsDate = &v
	}
	return nil
}

type SyllabusVersion struct {
	ID              string     `gorm:"primaryKey;type:text" json:"id"`
	Code            string     `gorm:"uniqueIndex;not null" json:"code"`
	Title           string     `gorm:"not null" json:"title"`
	SourceReference string     `gorm:"not null" json:"source_reference"`
	IsActive        bool       `gorm:"not null;default:true" json:"is_active"`
	PublishedAt     *time.Time `json:"published_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type ExaminationStage struct {
	ID          string    `gorm:"primaryKey;type:text" json:"id"`
	VersionID   string    `gorm:"not null;index" json:"version_id"`
	Code        string    `gorm:"not null" json:"code"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `gorm:"not null;default:''" json:"description"`
	SortOrder   int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SyllabusPaper struct {
	ID           string    `gorm:"primaryKey;type:text" json:"id"`
	StageID      string    `gorm:"not null;index" json:"stage_id"`
	Code         string    `gorm:"not null" json:"code"`
	Name         string    `gorm:"not null" json:"name"`
	Description  string    `gorm:"not null;default:''" json:"description"`
	IsQualifying bool      `gorm:"not null;default:false" json:"is_qualifying"`
	IsOptional   bool      `gorm:"not null;default:false" json:"is_optional"`
	MaxMarks     int       `gorm:"not null;default:250" json:"max_marks"`
	SortOrder    int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SyllabusSubject struct {
	ID          string    `gorm:"primaryKey;type:text" json:"id"`
	Code        string    `gorm:"uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `gorm:"not null;default:''" json:"description"`
	Category    string    `gorm:"not null;default:general_studies" json:"category"`
	IsOptional  bool      `gorm:"not null;default:false" json:"is_optional"`
	SortOrder   int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SyllabusTopic struct {
	ID              string    `gorm:"primaryKey;type:text" json:"id"`
	SubjectID       string    `gorm:"not null;index" json:"subject_id"`
	ParentTopicID   *string   `gorm:"index" json:"parent_topic_id,omitempty"`
	Code            string    `gorm:"not null" json:"code"`
	Title           string    `gorm:"not null" json:"title"`
	Description     string    `gorm:"not null;default:''" json:"description"`
	NodeType        string    `gorm:"not null;default:topic" json:"node_type"`
	Difficulty      string    `gorm:"not null;default:medium" json:"difficulty"`
	EstimatedHours  float64   `gorm:"not null;default:2.0" json:"estimated_hours"`
	PriorityWeight  int       `gorm:"not null;default:5" json:"priority_weight"`
	SourceReference string    `gorm:"not null;default:UPSC CSE Official Notification" json:"source_reference"`
	SortOrder       int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type TopicPaperMapping struct {
	ID        string    `gorm:"primaryKey;type:text" json:"id"`
	TopicID   string    `gorm:"not null;index" json:"topic_id"`
	PaperID   string    `gorm:"not null;index" json:"paper_id"`
	Weightage string    `gorm:"not null;default:medium" json:"weightage"`
	CreatedAt time.Time `json:"created_at"`
}

type TopicPrerequisite struct {
	ID                  string    `gorm:"primaryKey;type:text" json:"id"`
	TopicID             string    `gorm:"not null;index" json:"topic_id"`
	PrerequisiteTopicID string    `gorm:"not null" json:"prerequisite_topic_id"`
	CreatedAt           time.Time `json:"created_at"`
}

type Chapter struct {
	ID                           string    `gorm:"primaryKey;type:text" json:"id"`
	TopicID                      string    `gorm:"uniqueIndex;not null" json:"topic_id"`
	Slug                         string    `gorm:"uniqueIndex;not null" json:"slug"`
	Title                        string    `gorm:"not null" json:"title"`
	ShortIntro                   string    `gorm:"not null;default:''" json:"short_intro"`
	HistoricalBackground         string    `gorm:"not null;default:''" json:"historical_background"`
	ConceptualExplanation        string    `gorm:"not null;default:''" json:"conceptual_explanation"`
	LearningObjectivesJSON       string    `gorm:"not null;default:'[]'" json:"learning_objectives_json"`
	DefinitionsJSON              string    `gorm:"not null;default:'[]'" json:"definitions_json"`
	ConstitutionalProvisionsJSON string    `gorm:"not null;default:'[]'" json:"constitutional_provisions_json"`
	ImportantArticlesJSON        string    `gorm:"not null;default:'[]'" json:"important_articles_json"`
	LandmarkJudgmentsJSON        string    `gorm:"not null;default:'[]'" json:"landmark_judgments_json"`
	ImportantCommitteesJSON      string    `gorm:"not null;default:'[]'" json:"important_committees_json"`
	ImportantPersonalitiesJSON   string    `gorm:"not null;default:'[]'" json:"important_personalities_json"`
	RelatedTopicsJSON            string    `gorm:"not null;default:'[]'" json:"related_topics_json"`
	PrelimsNotes                 string    `gorm:"not null;default:''" json:"prelims_notes"`
	MainsDimensions              string    `gorm:"not null;default:''" json:"mains_dimensions"`
	RelevantPYQsJSON             string    `gorm:"column:relevant_pyqs_json;not null;default:'[]'" json:"relevant_pyqs_json"`
	SuggestedBooksJSON           string    `gorm:"not null;default:'[]'" json:"suggested_books_json"`
	Difficulty                   string    `gorm:"not null;default:medium" json:"difficulty"`
	EstimatedMinutes             int       `gorm:"not null;default:120" json:"estimated_minutes"`
	IsPublished                  bool      `gorm:"not null;default:true" json:"is_published"`
	ContentVersionID             *string   `json:"content_version_id,omitempty"`
	CreatedAt                    time.Time `json:"created_at"`
	UpdatedAt                    time.Time `json:"updated_at"`
}

type ChapterSection struct {
	ID               string    `gorm:"primaryKey;type:text" json:"id"`
	ChapterID        string    `gorm:"not null;index" json:"chapter_id"`
	Title            string    `gorm:"not null" json:"title"`
	SectionType      string    `gorm:"not null;default:concept" json:"section_type"`
	ContentMarkdown  string    `gorm:"not null;default:''" json:"content_markdown"`
	SortOrder        int       `gorm:"not null;default:0" json:"sort_order"`
	EstimatedMinutes int       `gorm:"not null;default:15" json:"estimated_minutes"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type LearningResource struct {
	ID             string    `gorm:"primaryKey;type:text" json:"id"`
	UserID         *string   `json:"user_id,omitempty"`
	Title          string    `gorm:"not null" json:"title"`
	ResourceType   string    `gorm:"not null;default:standard_book" json:"resource_type"`
	AuthorOrSource string    `gorm:"not null;default:''" json:"author_or_source"`
	URL            string    `gorm:"not null;default:''" json:"url"`
	Description    string    `gorm:"not null;default:''" json:"description"`
	IsOfficial     bool      `gorm:"not null;default:true" json:"is_official"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type TopicResourceMapping struct {
	ID         string    `gorm:"primaryKey;type:text" json:"id"`
	TopicID    string    `gorm:"not null;index" json:"topic_id"`
	ResourceID string    `gorm:"not null;index" json:"resource_id"`
	Priority   int       `gorm:"not null;default:1" json:"priority"`
	CreatedAt  time.Time `json:"created_at"`
}

type TopicProgress struct {
	ID                    string     `gorm:"primaryKey;type:text" json:"id"`
	UserID                string     `gorm:"not null;index" json:"user_id"`
	TopicID               string     `gorm:"not null;index" json:"topic_id"`
	Status                string     `gorm:"not null;default:not_started" json:"status"`
	CompletionPercent     int        `gorm:"not null;default:0" json:"completion_percent"`
	ConfidenceRating      int        `gorm:"not null;default:0" json:"confidence_rating"`
	CompletedSectionsJSON string     `gorm:"not null;default:'[]'" json:"completed_sections_json"`
	HighlightsJSON        string     `gorm:"not null;default:'[]'" json:"highlights_json"`
	IsWeak                bool       `gorm:"not null;default:false" json:"is_weak"`
	TotalStudyMinutes     int        `gorm:"not null;default:0" json:"total_study_minutes"`
	LastStudiedAt         *time.Time `json:"last_studied_at,omitempty"`
	CompletedAt           *time.Time `json:"completed_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

func (tp *TopicProgress) BeforeCreate(tx *gorm.DB) error {
	if tp.ID == "" {
		tp.ID = NewUUID()
	}
	return nil
}

func (TopicProgress) TableName() string {
	return "topic_progress"
}

type ProgressHistory struct {
	ID               string    `gorm:"primaryKey;type:text" json:"id"`
	UserID           string    `gorm:"not null;index" json:"user_id"`
	TopicID          string    `gorm:"not null;index" json:"topic_id"`
	PreviousStatus   string    `gorm:"not null" json:"previous_status"`
	NewStatus        string    `gorm:"not null" json:"new_status"`
	PreviousPercent  int       `gorm:"not null;default:0" json:"previous_percent"`
	NewPercent       int       `gorm:"not null;default:0" json:"new_percent"`
	ConfidenceRating int       `gorm:"not null;default:0" json:"confidence_rating"`
	Reason           string    `gorm:"not null;default:''" json:"reason"`
	CreatedAt        time.Time `json:"created_at"`
}

func (ph *ProgressHistory) BeforeCreate(tx *gorm.DB) error {
	if ph.ID == "" {
		ph.ID = NewUUID()
	}
	return nil
}

func (ProgressHistory) TableName() string {
	return "progress_history"
}

type StudySession struct {
	ID                 string     `gorm:"primaryKey;type:text" json:"id"`
	UserID             string     `gorm:"not null;index" json:"user_id"`
	TopicID            *string    `json:"topic_id,omitempty"`
	ChapterID          *string    `json:"chapter_id,omitempty"`
	PlanTaskID         *string    `json:"plan_task_id,omitempty"`
	Category           string     `gorm:"not null;default:reading" json:"category"`
	Status             string     `gorm:"not null;default:active" json:"status"`
	StartedAt          time.Time  `gorm:"not null" json:"started_at"`
	PausedAt           *time.Time `json:"paused_at,omitempty"`
	EndedAt            *time.Time `json:"ended_at,omitempty"`
	AccumulatedSeconds int        `gorm:"not null;default:0" json:"accumulated_seconds"`
	PlannedMinutes     int        `gorm:"not null;default:0" json:"planned_minutes"`
	Notes              string     `gorm:"not null;default:''" json:"notes"`
	ClientSessionKey   *string    `json:"client_session_key,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func (ss *StudySession) BeforeCreate(tx *gorm.DB) error {
	if ss.ID == "" {
		ss.ID = NewUUID()
	}
	return nil
}

type StudyPlan struct {
	ID             string    `gorm:"primaryKey;type:text" json:"id"`
	UserID         string    `gorm:"not null;index" json:"user_id"`
	GoalID         string    `gorm:"not null" json:"goal_id"`
	Title          string    `gorm:"not null" json:"title"`
	Status         string    `gorm:"not null;default:active" json:"status"`
	CurrentVersion int       `gorm:"not null;default:1" json:"current_version"`
	StartDate      string    `gorm:"not null" json:"start_date"`
	EndDate        string    `gorm:"not null" json:"end_date"`
	IsCurrent      bool      `gorm:"not null;default:true" json:"is_current"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (sp *StudyPlan) BeforeCreate(tx *gorm.DB) error {
	if sp.ID == "" {
		sp.ID = NewUUID()
	}
	return nil
}

func (sp *StudyPlan) AfterFind(tx *gorm.DB) error {
	sp.StartDate = normalizeDateStr(sp.StartDate)
	sp.EndDate = normalizeDateStr(sp.EndDate)
	return nil
}

type PlanTask struct {
	ID               string     `gorm:"primaryKey;type:text" json:"id"`
	PlanID           string     `gorm:"not null;index" json:"plan_id"`
	PlanVersion      int        `gorm:"not null;default:1" json:"plan_version"`
	UserID           string     `gorm:"not null;index" json:"user_id"`
	TopicID          *string    `json:"topic_id,omitempty"`
	PaperID          *string    `json:"paper_id,omitempty"`
	Title            string     `gorm:"not null" json:"title"`
	ActivityType     string     `gorm:"not null;default:reading" json:"activity_type"`
	ScheduledDate    string     `gorm:"not null;index" json:"scheduled_date"`
	EstimatedMinutes int        `gorm:"not null;default:60" json:"estimated_minutes"`
	ActualMinutes    int        `gorm:"not null;default:0" json:"actual_minutes"`
	Priority         int        `gorm:"not null;default:2" json:"priority"`
	Status           string     `gorm:"not null;default:pending" json:"status"`
	IsPersonal       bool       `gorm:"not null;default:false" json:"is_personal"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	Notes            string     `gorm:"not null;default:''" json:"notes"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (pt *PlanTask) BeforeCreate(tx *gorm.DB) error {
	if pt.ID == "" {
		pt.ID = NewUUID()
	}
	return nil
}

func (pt *PlanTask) AfterFind(tx *gorm.DB) error {
	pt.ScheduledDate = normalizeDateStr(pt.ScheduledDate)
	return nil
}

type PlanVersion struct {
	ID                   string     `gorm:"primaryKey;type:text" json:"id"`
	PlanID               string     `gorm:"not null;index" json:"plan_id"`
	VersionNumber        int        `gorm:"not null" json:"version_number"`
	Reason               string     `gorm:"not null" json:"reason"`
	Status               string     `gorm:"not null;default:approved" json:"status"`
	SnapshotJSON         string     `gorm:"not null" json:"snapshot_json"`
	AIRecommendationJSON string     `gorm:"not null;default:'{}'" json:"ai_recommendation_json"`
	AIUsed               bool       `gorm:"not null;default:false" json:"ai_used"`
	ApprovedAt           *time.Time `json:"approved_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
}

func (pv *PlanVersion) BeforeCreate(tx *gorm.DB) error {
	if pv.ID == "" {
		pv.ID = NewUUID()
	}
	return nil
}

type PlanChange struct {
	ID          string    `gorm:"primaryKey;type:text" json:"id"`
	PlanID      string    `gorm:"not null;index" json:"plan_id"`
	FromVersion int       `gorm:"not null" json:"from_version"`
	ToVersion   int       `gorm:"not null" json:"to_version"`
	ChangeType  string    `gorm:"not null" json:"change_type"`
	TaskID      *string   `json:"task_id,omitempty"`
	TopicID     *string   `json:"topic_id,omitempty"`
	OldDate     string    `gorm:"not null;default:''" json:"old_date"`
	NewDate     string    `gorm:"not null;default:''" json:"new_date"`
	Explanation string    `gorm:"not null" json:"explanation"`
	CreatedAt   time.Time `json:"created_at"`
}

func (pc *PlanChange) BeforeCreate(tx *gorm.DB) error {
	if pc.ID == "" {
		pc.ID = NewUUID()
	}
	return nil
}

type RevisionSchedule struct {
	ID                  string    `gorm:"primaryKey;type:text" json:"id"`
	UserID              string    `gorm:"not null;index" json:"user_id"`
	TopicID             string    `gorm:"not null;index" json:"topic_id"`
	OriginalStudyDate   string    `gorm:"not null" json:"original_study_date"`
	ScheduledDate       string    `gorm:"not null;index" json:"scheduled_date"`
	ActualRevisionDate  *string   `json:"actual_revision_date,omitempty"`
	RevisionNumber      int       `gorm:"not null;default:1" json:"revision_number"`
	IntervalDays        int       `gorm:"not null;default:1" json:"interval_days"`
	Status              string    `gorm:"not null;default:scheduled" json:"status"`
	LastQuizAccuracy    *float64  `json:"last_quiz_accuracy,omitempty"`
	ConfidenceScore     int       `gorm:"not null;default:0" json:"confidence_score"`
	NextRecommendedDate *string   `json:"next_recommended_date,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func (rs *RevisionSchedule) BeforeCreate(tx *gorm.DB) error {
	if rs.ID == "" {
		rs.ID = NewUUID()
	}
	return nil
}

func (rs *RevisionSchedule) AfterFind(tx *gorm.DB) error {
	rs.OriginalStudyDate = normalizeDateStr(rs.OriginalStudyDate)
	rs.ScheduledDate = normalizeDateStr(rs.ScheduledDate)
	if rs.ActualRevisionDate != nil {
		v := normalizeDateStr(*rs.ActualRevisionDate)
		rs.ActualRevisionDate = &v
	}
	if rs.NextRecommendedDate != nil {
		v := normalizeDateStr(*rs.NextRecommendedDate)
		rs.NextRecommendedDate = &v
	}
	return nil
}

type RevisionHistory struct {
	ID                   string    `gorm:"primaryKey;type:text" json:"id"`
	RevisionScheduleID   string    `gorm:"not null" json:"revision_schedule_id"`
	UserID               string    `gorm:"not null;index" json:"user_id"`
	TopicID              string    `gorm:"not null" json:"topic_id"`
	RevisionNumber       int       `gorm:"not null" json:"revision_number"`
	CompletedAt          time.Time `gorm:"not null" json:"completed_at"`
	TimeSpentMinutes     int       `gorm:"not null;default:0" json:"time_spent_minutes"`
	QuizAccuracy         *float64  `json:"quiz_accuracy,omitempty"`
	ConfidenceLevel      int       `gorm:"not null;default:3" json:"confidence_level"`
	NeedsAnotherRevision bool      `gorm:"not null;default:false" json:"needs_another_revision"`
	NextIntervalDays     int       `gorm:"not null;default:7" json:"next_interval_days"`
	Notes                string    `gorm:"not null;default:''" json:"notes"`
	CreatedAt            time.Time `json:"created_at"`
}

func (rh *RevisionHistory) BeforeCreate(tx *gorm.DB) error {
	if rh.ID == "" {
		rh.ID = NewUUID()
	}
	return nil
}

func (RevisionHistory) TableName() string {
	return "revision_history"
}

type Question struct {
	ID              string    `gorm:"primaryKey;type:text" json:"id"`
	QuestionType    string    `gorm:"not null;default:single_choice" json:"question_type"`
	Prompt          string    `gorm:"not null" json:"prompt"`
	AssertionText   string    `gorm:"not null;default:''" json:"assertion_text"`
	ReasonText      string    `gorm:"not null;default:''" json:"reason_text"`
	Explanation     string    `gorm:"not null" json:"explanation"`
	Difficulty      string    `gorm:"not null;default:medium" json:"difficulty"`
	ExamStage       string    `gorm:"not null;default:prelims" json:"exam_stage"`
	IsPYQ           bool      `gorm:"column:is_pyq;not null;default:false" json:"is_pyq"`
	PYQYear         *int      `gorm:"column:pyq_year" json:"pyq_year,omitempty"`
	SourceReference string    `gorm:"not null;default:''" json:"source_reference"`
	Marks           float64   `gorm:"not null;default:2.0" json:"marks"`
	NegativeMarks   float64   `gorm:"not null;default:0.66" json:"negative_marks"`
	IsPublished     bool      `gorm:"not null;default:true" json:"is_published"`
	CreatedBy       *string   `json:"created_by,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (q *Question) BeforeCreate(tx *gorm.DB) error {
	if q.ID == "" {
		q.ID = NewUUID()
	}
	return nil
}

type QuestionOption struct {
	ID          string `gorm:"primaryKey;type:text" json:"id"`
	QuestionID  string `gorm:"not null;index" json:"question_id"`
	OptionLabel string `gorm:"not null" json:"option_label"`
	OptionText  string `gorm:"not null" json:"option_text"`
	IsCorrect   bool   `gorm:"not null;default:false" json:"is_correct"`
	SortOrder   int    `gorm:"not null;default:0" json:"sort_order"`
}

func (qo *QuestionOption) BeforeCreate(tx *gorm.DB) error {
	if qo.ID == "" {
		qo.ID = NewUUID()
	}
	return nil
}

type QuestionTopicMapping struct {
	ID         string `gorm:"primaryKey;type:text" json:"id"`
	QuestionID string `gorm:"not null;index" json:"question_id"`
	TopicID    string `gorm:"not null;index" json:"topic_id"`
}

type QuizAttempt struct {
	ID               string     `gorm:"primaryKey;type:text" json:"id"`
	UserID           string     `gorm:"not null;index" json:"user_id"`
	Title            string     `gorm:"not null" json:"title"`
	Mode             string     `gorm:"not null;default:practice" json:"mode"`
	SubjectID        *string    `json:"subject_id,omitempty"`
	TopicID          *string    `json:"topic_id,omitempty"`
	TotalQuestions   int        `gorm:"not null;default:0" json:"total_questions"`
	CorrectCount     int        `gorm:"not null;default:0" json:"correct_count"`
	IncorrectCount   int        `gorm:"not null;default:0" json:"incorrect_count"`
	UnattemptedCount int        `gorm:"not null;default:0" json:"unattempted_count"`
	Score            float64    `gorm:"not null;default:0" json:"score"`
	MaxScore         float64    `gorm:"not null;default:0" json:"max_score"`
	AccuracyPercent  float64    `gorm:"not null;default:0" json:"accuracy_percent"`
	TimeLimitSeconds int        `gorm:"not null;default:0" json:"time_limit_seconds"`
	TimeTakenSeconds int        `gorm:"not null;default:0" json:"time_taken_seconds"`
	Status           string     `gorm:"not null;default:in_progress" json:"status"`
	StartedAt        time.Time  `gorm:"not null" json:"started_at"`
	SubmittedAt      *time.Time `json:"submitted_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

func (qa *QuizAttempt) BeforeCreate(tx *gorm.DB) error {
	if qa.ID == "" {
		qa.ID = NewUUID()
	}
	return nil
}

type QuizResponse struct {
	ID                    string    `gorm:"primaryKey;type:text" json:"id"`
	QuizAttemptID         string    `gorm:"not null;index" json:"quiz_attempt_id"`
	QuestionID            string    `gorm:"not null" json:"question_id"`
	SelectedOptionIDsJSON string    `gorm:"not null;default:'[]'" json:"selected_option_ids_json"`
	IsCorrect             bool      `gorm:"not null;default:false" json:"is_correct"`
	IsAttempted           bool      `gorm:"not null;default:false" json:"is_attempted"`
	IsBookmarked          bool      `gorm:"not null;default:false" json:"is_bookmarked"`
	TimeSpentSeconds      int       `gorm:"not null;default:0" json:"time_spent_seconds"`
	CreatedAt             time.Time `json:"created_at"`
}

func (qr *QuizResponse) BeforeCreate(tx *gorm.DB) error {
	if qr.ID == "" {
		qr.ID = NewUUID()
	}
	return nil
}

type MockTest struct {
	ID              string    `gorm:"primaryKey;type:text" json:"id"`
	UserID          *string   `json:"user_id,omitempty"`
	Title           string    `gorm:"not null" json:"title"`
	Description     string    `gorm:"not null;default:''" json:"description"`
	ExamStage       string    `gorm:"not null;default:prelims" json:"exam_stage"`
	PaperID         *string   `json:"paper_id,omitempty"`
	DurationMinutes int       `gorm:"not null;default:120" json:"duration_minutes"`
	TotalQuestions  int       `gorm:"not null;default:0" json:"total_questions"`
	QuestionIDsJSON string    `gorm:"not null;default:'[]'" json:"question_ids_json"`
	IsPublic        bool      `gorm:"not null;default:true" json:"is_public"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (mt *MockTest) BeforeCreate(tx *gorm.DB) error {
	if mt.ID == "" {
		mt.ID = NewUUID()
	}
	return nil
}

type MockTestAttempt struct {
	ID              string     `gorm:"primaryKey;type:text" json:"id"`
	MockTestID      string     `gorm:"not null" json:"mock_test_id"`
	UserID          string     `gorm:"not null;index" json:"user_id"`
	QuizAttemptID   *string    `json:"quiz_attempt_id,omitempty"`
	Status          string     `gorm:"not null;default:in_progress" json:"status"`
	Score           float64    `gorm:"not null;default:0" json:"score"`
	MaxScore        float64    `gorm:"not null;default:0" json:"max_score"`
	AccuracyPercent float64    `gorm:"not null;default:0" json:"accuracy_percent"`
	StartedAt       time.Time  `gorm:"not null" json:"started_at"`
	ExpiresAt       time.Time  `gorm:"not null" json:"expires_at"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (mta *MockTestAttempt) BeforeCreate(tx *gorm.DB) error {
	if mta.ID == "" {
		mta.ID = NewUUID()
	}
	return nil
}

type AnswerSubmission struct {
	ID               string     `gorm:"primaryKey;type:text" json:"id"`
	UserID           string     `gorm:"not null;index" json:"user_id"`
	PaperID          *string    `json:"paper_id,omitempty"`
	TopicID          *string    `json:"topic_id,omitempty"`
	QuestionText     string     `gorm:"not null" json:"question_text"`
	AnswerText       string     `gorm:"not null;default:''" json:"answer_text"`
	WordCount        int        `gorm:"not null;default:0" json:"word_count"`
	TimeSpentSeconds int        `gorm:"not null;default:0" json:"time_spent_seconds"`
	Status           string     `gorm:"not null;default:draft" json:"status"`
	SubmittedAt      *time.Time `json:"submitted_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (as *AnswerSubmission) BeforeCreate(tx *gorm.DB) error {
	if as.ID == "" {
		as.ID = NewUUID()
	}
	return nil
}

type AnswerEvaluation struct {
	ID                string    `gorm:"primaryKey;type:text" json:"id"`
	SubmissionID      string    `gorm:"uniqueIndex;not null" json:"submission_id"`
	EvaluatorType     string    `gorm:"not null;default:deterministic" json:"evaluator_type"`
	OverallScore      float64   `gorm:"not null;default:0" json:"overall_score"`
	MaxScore          float64   `gorm:"not null;default:10" json:"max_score"`
	RelevanceScore    float64   `gorm:"not null;default:0" json:"relevance_score"`
	StructureScore    float64   `gorm:"not null;default:0" json:"structure_score"`
	ContentDepthScore float64   `gorm:"not null;default:0" json:"content_depth_score"`
	FeedbackJSON      string    `gorm:"not null;default:'{}'" json:"feedback_json"`
	Disclaimer        string    `gorm:"not null" json:"disclaimer"`
	CreatedAt         time.Time `json:"created_at"`
}

func (ae *AnswerEvaluation) BeforeCreate(tx *gorm.DB) error {
	if ae.ID == "" {
		ae.ID = NewUUID()
	}
	return nil
}

type UserNote struct {
	ID              string    `gorm:"primaryKey;type:text" json:"id"`
	UserID          string    `gorm:"not null;index" json:"user_id"`
	TopicID         *string   `json:"topic_id,omitempty"`
	ChapterID       *string   `json:"chapter_id,omitempty"`
	Title           string    `gorm:"not null" json:"title"`
	ContentMarkdown string    `gorm:"not null;default:''" json:"content_markdown"`
	Category        string    `gorm:"not null;default:personal_notes" json:"category"`
	TagsJSON        string    `gorm:"not null;default:'[]'" json:"tags_json"`
	IsPinned        bool      `gorm:"not null;default:false" json:"is_pinned"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (un *UserNote) BeforeCreate(tx *gorm.DB) error {
	if un.ID == "" {
		un.ID = NewUUID()
	}
	return nil
}

type Bookmark struct {
	ID         string    `gorm:"primaryKey;type:text" json:"id"`
	UserID     string    `gorm:"not null;index" json:"user_id"`
	EntityType string    `gorm:"not null" json:"entity_type"`
	EntityID   string    `gorm:"not null" json:"entity_id"`
	Label      string    `gorm:"not null;default:''" json:"label"`
	CreatedAt  time.Time `json:"created_at"`
}

func (b *Bookmark) BeforeCreate(tx *gorm.DB) error {
	if b.ID == "" {
		b.ID = NewUUID()
	}
	return nil
}

type Notification struct {
	ID               string     `gorm:"primaryKey;type:text" json:"id"`
	UserID           string     `gorm:"not null;index" json:"user_id"`
	NotificationType string     `gorm:"not null" json:"notification_type"`
	Title            string     `gorm:"not null" json:"title"`
	Message          string     `gorm:"not null" json:"message"`
	LinkURL          string     `gorm:"not null;default:''" json:"link_url"`
	IsRead           bool       `gorm:"not null;default:false" json:"is_read"`
	DedupeKey        *string    `json:"dedupe_key,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	ReadAt           *time.Time `json:"read_at,omitempty"`
}

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == "" {
		n.ID = NewUUID()
	}
	return nil
}

type UserStreak struct {
	ID              string    `gorm:"primaryKey;type:text" json:"id"`
	UserID          string    `gorm:"uniqueIndex;not null" json:"user_id"`
	CurrentStreak   int       `gorm:"not null;default:0" json:"current_streak"`
	LongestStreak   int       `gorm:"not null;default:0" json:"longest_streak"`
	LastActiveDate  *string   `json:"last_active_date,omitempty"`
	TotalActiveDays int       `gorm:"not null;default:0" json:"total_active_days"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (us *UserStreak) BeforeCreate(tx *gorm.DB) error {
	if us.ID == "" {
		us.ID = NewUUID()
	}
	return nil
}

func (us *UserStreak) AfterFind(tx *gorm.DB) error {
	if us.LastActiveDate != nil {
		v := normalizeDateStr(*us.LastActiveDate)
		us.LastActiveDate = &v
	}
	return nil
}

type AIRun struct {
	ID            string    `gorm:"primaryKey;type:text" json:"id"`
	UserID        *string   `json:"user_id,omitempty"`
	RunType       string    `gorm:"not null" json:"run_type"`
	Provider      string    `gorm:"not null;default:ollama" json:"provider"`
	ModelName     string    `gorm:"not null;default:''" json:"model_name"`
	PromptSummary string    `gorm:"not null;default:''" json:"prompt_summary"`
	ResponseJSON  string    `gorm:"not null;default:'{}'" json:"response_json"`
	Status        string    `gorm:"not null;default:success" json:"status"`
	ErrorMessage  string    `gorm:"not null;default:''" json:"error_message"`
	LatencyMs     int64     `gorm:"not null;default:0" json:"latency_ms"`
	CreatedAt     time.Time `json:"created_at"`
}

func (ar *AIRun) BeforeCreate(tx *gorm.DB) error {
	if ar.ID == "" {
		ar.ID = NewUUID()
	}
	return nil
}

type AIProfileEvaluation struct {
	ID                    string    `gorm:"primaryKey;type:text" json:"id"`
	UserID                string    `gorm:"not null;index" json:"user_id"`
	TriggerEvent          string    `gorm:"not null" json:"trigger_event"`
	ModelName             string    `gorm:"not null" json:"model_name"`
	ReadinessScore        float64   `gorm:"not null" json:"readiness_score"`
	EvaluatedStage        string    `gorm:"not null" json:"evaluated_stage"`
	Summary               string    `gorm:"not null" json:"summary"`
	StrengthsJSON         string    `gorm:"not null;default:'[]'" json:"strengths_json"`
	WeaknessesJSON        string    `gorm:"not null;default:'[]'" json:"weaknesses_json"`
	RecommendedFocusJSON  string    `gorm:"not null;default:'[]'" json:"recommended_focus_json"`
	RevisionIntervalsJSON string    `gorm:"not null;default:'[1,7,21,45,90]'" json:"revision_intervals_json"`
	TopicAdjustmentsJSON  string    `gorm:"not null;default:'[]'" json:"topic_adjustments_json"`
	ContextSnapshotJSON   string    `gorm:"not null;default:'{}'" json:"context_snapshot_json"`
	ProfileUpdated        bool      `gorm:"not null;default:true" json:"profile_updated"`
	LatencyMs             int64     `gorm:"not null;default:0" json:"latency_ms"`
	CreatedAt             time.Time `json:"created_at"`
}

func (e *AIProfileEvaluation) BeforeCreate(tx *gorm.DB) error {
	if e.ID == "" {
		e.ID = NewUUID()
	}
	return nil
}

func (AIProfileEvaluation) TableName() string {
	return "ai_profile_evaluations"
}

type ContentVersion struct {
	ID            string    `gorm:"primaryKey;type:text" json:"id"`
	EntityType    string    `gorm:"not null" json:"entity_type"`
	EntityID      string    `gorm:"not null" json:"entity_id"`
	VersionNumber int       `gorm:"not null;default:1" json:"version_number"`
	Status        string    `gorm:"not null;default:published" json:"status"`
	ChangedBy     *string   `json:"changed_by,omitempty"`
	ChangeSummary string    `gorm:"not null;default:''" json:"change_summary"`
	CreatedAt     time.Time `json:"created_at"`
}

func (cv *ContentVersion) BeforeCreate(tx *gorm.DB) error {
	if cv.ID == "" {
		cv.ID = NewUUID()
	}
	return nil
}

type UploadedFile struct {
	ID               string    `gorm:"primaryKey;type:text" json:"id"`
	UserID           string    `gorm:"not null;index" json:"user_id"`
	TopicID          *string   `json:"topic_id,omitempty"`
	OriginalFilename string    `gorm:"not null" json:"original_filename"`
	StoredFilename   string    `gorm:"uniqueIndex;not null" json:"stored_filename"`
	MimeType         string    `gorm:"not null" json:"mime_type"`
	SizeBytes        int64     `gorm:"not null" json:"size_bytes"`
	Category         string    `gorm:"not null;default:personal_notes" json:"category"`
	CreatedAt        time.Time `json:"created_at"`
}

func (uf *UploadedFile) BeforeCreate(tx *gorm.DB) error {
	if uf.ID == "" {
		uf.ID = NewUUID()
	}
	return nil
}

type AuditLog struct {
	ID           string    `gorm:"primaryKey;type:text" json:"id"`
	UserID       *string   `json:"user_id,omitempty"`
	Action       string    `gorm:"not null" json:"action"`
	EntityType   string    `gorm:"not null;default:''" json:"entity_type"`
	EntityID     string    `gorm:"not null;default:''" json:"entity_id"`
	MetadataJSON string    `gorm:"not null;default:'{}'" json:"metadata_json"`
	IPAddress    string    `gorm:"not null;default:''" json:"ip_address"`
	CreatedAt    time.Time `json:"created_at"`
}

func (al *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if al.ID == "" {
		al.ID = NewUUID()
	}
	return nil
}

type SchedulerJobRun struct {
	ID        string    `gorm:"primaryKey;type:text" json:"id"`
	JobName   string    `gorm:"not null" json:"job_name"`
	RunDate   string    `gorm:"not null" json:"run_date"`
	Status    string    `gorm:"not null;default:completed" json:"status"`
	Details   string    `gorm:"not null;default:''" json:"details"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *SchedulerJobRun) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = NewUUID()
	}
	return nil
}

func (s *SchedulerJobRun) AfterFind(tx *gorm.DB) error {
	s.RunDate = normalizeDateStr(s.RunDate)
	return nil
}
