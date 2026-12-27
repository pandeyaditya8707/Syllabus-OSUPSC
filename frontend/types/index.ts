export interface User {
  id: string;
  email: string;
  full_name: string;
  role: 'aspirant' | 'admin';
  is_active: boolean;
  onboarding_completed: boolean;
  last_login_at?: string;
  created_at: string;
}

export interface UserPreference {
  id: string;
  user_id: string;
  theme: 'dark' | 'light';
  daily_study_hours: number;
  weekly_availability_json: string;
  preferred_schedule: string;
  preparation_stage: 'beginner' | 'intermediate' | 'advanced';
  preferred_resources_json: string;
  revision_intervals_json: string;
  buffer_day_of_week: number;
  ai_readiness_score?: number;
  ai_profile_summary?: string;
  ai_strengths_json?: string;
  ai_weaknesses_json?: string;
  ai_recommended_focus_json?: string;
  ai_evaluation_model?: string;
  ai_last_evaluated_at?: string;
}

export interface AIProfileEvaluation {
  id: string;
  user_id: string;
  trigger_event: string;
  model_name: string;
  readiness_score: number;
  evaluated_stage: 'beginner' | 'intermediate' | 'advanced';
  summary: string;
  strengths_json: string;
  weaknesses_json: string;
  recommended_focus_json: string;
  revision_intervals_json: string;
  topic_adjustments_json: string;
  profile_updated: boolean;
  latency_ms: number;
  created_at: string;
}

export interface AIProfileEvalResponse {
  latest?: AIProfileEvaluation;
  history: AIProfileEvaluation[];
  profile: {
    preparation_stage: 'beginner' | 'intermediate' | 'advanced';
    ai_readiness_score: number;
    ai_profile_summary: string;
    strengths: string[];
    weaknesses: string[];
    recommended_focus: string[];
    revision_intervals: number[];
    ai_evaluation_model: string;
    ai_last_evaluated_at?: string;
  };
}

export interface AIRun {
  id: string;
  run_type: string;
  provider: string;
  model_name: string;
  prompt_summary: string;
  status: string;
  error_message: string;
  latency_ms: number;
  created_at: string;
}

export interface ExamGoal {
  id: string;
  user_id: string;
  target_attempt: string;
  target_exam_date: string;
  prelims_date?: string;
  mains_date?: string;
  optional_subject: string;
  daily_hours: number;
  weekly_hours: number;
  is_current: boolean;
  notes: string;
}

export interface UserStreak {
  id: string;
  user_id: string;
  current_streak: number;
  longest_streak: number;
  last_active_date?: string;
  total_active_days: number;
}

export interface ProfileResponse {
  user: User;
  preferences: UserPreference;
  current_goal?: ExamGoal;
  streak?: UserStreak;
}

export interface AuthResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
  user: User;
}

export type TopicStatus =
  | 'not_started'
  | 'reading'
  | 'read'
  | 'notes_ready'
  | 'practiced'
  | 'revision_due'
  | 'mastered';

export interface TopicProgress {
  id: string;
  user_id: string;
  topic_id: string;
  status: TopicStatus;
  completion_percent: number;
  confidence_rating: number;
  completed_sections_json: string;
  highlights_json: string;
  is_weak: boolean;
  total_study_minutes: number;
  last_studied_at?: string;
  completed_at?: string;
}

export interface TopicNode {
  id: string;
  subject_id: string;
  parent_topic_id?: string;
  code: string;
  title: string;
  description: string;
  node_type: 'chapter' | 'topic' | 'subtopic';
  difficulty: 'easy' | 'medium' | 'hard';
  estimated_hours: number;
  priority_weight: number;
  source_reference: string;
  paper_ids: string[];
  paper_codes: string[];
  subject_name: string;
  has_chapter: boolean;
  chapter_slug?: string;
  progress?: TopicProgress;
  children?: TopicNode[];
  prerequisite_ids?: string[];
}

export interface SubjectNode {
  id: string;
  code: string;
  name: string;
  description: string;
  category: string;
  is_optional: boolean;
  total_topics: number;
  completed_topics: number;
  progress_percent: number;
  topics: TopicNode[];
}

export interface PaperNode {
  id: string;
  stage_id: string;
  code: string;
  name: string;
  description: string;
  is_qualifying: boolean;
  is_optional: boolean;
  max_marks: number;
  stage_code: string;
  stage_name: string;
  total_topics: number;
  completed_topics: number;
  progress_percent: number;
}

export interface StageNode {
  id: string;
  code: string;
  name: string;
  description: string;
  papers: PaperNode[];
}

export interface SyllabusTreeResponse {
  version: {
    id: string;
    code: string;
    title: string;
    source_reference: string;
  };
  stages: StageNode[];
  subjects: SubjectNode[];
}

export interface ChapterSection {
  id: string;
  chapter_id: string;
  title: string;
  section_type: string;
  content_markdown: string;
  sort_order: number;
  estimated_minutes: number;
}

export interface ChapterDetailResponse {
  chapter: {
    id: string;
    topic_id: string;
    slug: string;
    title: string;
    short_intro: string;
    historical_background: string;
    conceptual_explanation: string;
    learning_objectives_json: string;
    definitions_json: string;
    constitutional_provisions_json: string;
    important_articles_json: string;
    landmark_judgments_json: string;
    important_committees_json: string;
    important_personalities_json: string;
    related_topics_json: string;
    prelims_notes: string;
    mains_dimensions: string;
    relevant_pyqs_json: string;
    suggested_books_json: string;
    difficulty: string;
    estimated_minutes: number;
  };
  topic: TopicNode;
  subject: { id: string; code: string; name: string };
  papers: { id: string; code: string; name: string }[];
  sections: ChapterSection[];
  resources: {
    id: string;
    title: string;
    resource_type: string;
    author_or_source: string;
    url: string;
    description: string;
    is_official: boolean;
  }[];
  progress?: TopicProgress;
  revision_history: {
    id: string;
    revision_number: number;
    completed_at: string;
    time_spent_minutes: number;
    quiz_accuracy?: number;
    confidence_level: number;
    next_interval_days: number;
    notes: string;
  }[];
  personal_notes: UserNote[];
  practice_questions: QuestionDTO[];
  bookmarked_ids: string[];
}

export interface StudySession {
  id: string;
  user_id: string;
  topic_id?: string;
  chapter_id?: string;
  plan_task_id?: string;
  category: 'reading' | 'note_making' | 'revision' | 'mcq_practice' | 'answer_writing' | 'mock_test';
  status: 'active' | 'paused' | 'completed' | 'cancelled';
  started_at: string;
  paused_at?: string;
  ended_at?: string;
  accumulated_seconds: number;
  planned_minutes: number;
  notes: string;
}

export interface PlanTask {
  id: string;
  plan_id: string;
  plan_version: number;
  topic_id?: string;
  paper_id?: string;
  title: string;
  activity_type: string;
  scheduled_date: string;
  estimated_minutes: number;
  actual_minutes: number;
  priority: number;
  status: 'pending' | 'in_progress' | 'completed' | 'skipped' | 'overdue' | 'rescheduled';
  is_personal: boolean;
  notes: string;
  topic_title?: string;
  subject_name?: string;
  chapter_slug?: string;
}

export interface PlanVersion {
  id: string;
  plan_id: string;
  version_number: number;
  reason: string;
  status: 'proposed' | 'approved' | 'rejected' | 'superseded';
  snapshot_json: string;
  ai_recommendation_json: string;
  ai_used: boolean;
  approved_at?: string;
  created_at: string;
}

export interface PlanView {
  plan: {
    id: string;
    title: string;
    status: string;
    current_version: number;
    start_date: string;
    end_date: string;
  };
  tasks: PlanTask[];
  latest_version?: PlanVersion;
  proposed_version?: PlanVersion;
  missed_tasks_count: number;
  feasibility_note: string;
  health_score: number;
}

export interface RevisionItem {
  id: string;
  topic_id: string;
  original_study_date: string;
  scheduled_date: string;
  actual_revision_date?: string;
  revision_number: number;
  interval_days: number;
  status: 'scheduled' | 'due' | 'overdue' | 'completed' | 'skipped';
  last_quiz_accuracy?: number;
  confidence_score: number;
  topic_title: string;
  topic_code: string;
  subject_name: string;
  difficulty: string;
  is_weak: boolean;
  chapter_slug?: string;
}

export interface RevisionCenterResponse {
  due_today: RevisionItem[];
  overdue: RevisionItem[];
  upcoming: RevisionItem[];
  recently_completed: {
    id: string;
    topic_id: string;
    revision_number: number;
    completed_at: string;
    time_spent_minutes: number;
    quiz_accuracy?: number;
    confidence_level: number;
    next_interval_days: number;
    notes: string;
  }[];
  weak_topics: RevisionItem[];
}

export interface QuestionOption {
  id: string;
  question_id: string;
  option_label: string;
  option_text: string;
  is_correct: boolean;
  sort_order: number;
}

export interface QuestionDTO {
  id: string;
  question_type: 'single_choice' | 'multiple_choice' | 'assertion_reasoning';
  prompt: string;
  assertion_text: string;
  reason_text: string;
  explanation: string;
  difficulty: string;
  exam_stage: string;
  is_pyq: boolean;
  pyq_year?: number;
  source_reference: string;
  marks: number;
  negative_marks: number;
  options: QuestionOption[];
  topic_ids: string[];
  topic_titles: string[];
  subject_names: string[];
}

export interface QuizAttempt {
  id: string;
  title: string;
  mode: string;
  total_questions: number;
  correct_count: number;
  incorrect_count: number;
  unattempted_count: number;
  score: number;
  max_score: number;
  accuracy_percent: number;
  time_limit_seconds: number;
  time_taken_seconds: number;
  status: 'in_progress' | 'submitted';
  started_at: string;
  submitted_at?: string;
}

export interface UserNote {
  id: string;
  topic_id?: string;
  chapter_id?: string;
  title: string;
  content_markdown: string;
  category: string;
  tags_json: string;
  is_pinned: boolean;
  created_at: string;
  updated_at: string;
}

export interface AnalyticsOverview {
  overall_coverage_percent: number;
  prelims_coverage_percent: number;
  csat_coverage_percent: number;
  mains_coverage_percent: number;
  completed_topics: number;
  total_topics: number;
  mastered_topics: number;
  weak_topics_count: number;
  total_study_hours: number;
  avg_daily_study_minutes: number;
  weekly_study_hours: number;
  current_streak: number;
  longest_streak: number;
  revisions_due_count: number;
  revisions_overdue_count: number;
  revisions_completed: number;
  revision_completion_rate: number;
  mcq_accuracy_percent: number;
  quizzes_completed: number;
  missed_tasks_count: number;
  plan_health_score: number;
  preparation_debt_minutes: number;
  debt_breakdown: {
    missed_tasks: number;
    overdue_revisions: number;
    weak_topics: number;
    unpracticed_topics: number;
    suggestions: string[];
  };
  upcoming_milestone: string;
  days_to_exam: number;
}

export interface DailyActivity {
  date: string;
  study_minutes: number;
  completed_tasks: number;
  revisions_count: number;
  quizzes_count: number;
  intensity_level: number;
}

export interface SubjectAnalytics {
  subject_id: string;
  subject_name: string;
  total_topics: number;
  completed_topics: number;
  coverage_percent: number;
  weak_topics: number;
  mcq_accuracy: number;
  study_minutes: number;
}

export interface NotificationItem {
  id: string;
  notification_type: string;
  title: string;
  message: string;
  link_url: string;
  is_read: boolean;
  created_at: string;
}

export interface AdminUserSummary {
  id: string;
  email: string;
  full_name: string;
  role: 'aspirant' | 'admin';
  is_active: boolean;
  onboarding_completed: boolean;
  last_login_at?: string;
  last_logout_at?: string;
  login_count: number;
  created_at: string;
}

export interface AdminUsersResponse {
  users: AdminUserSummary[];
  total: number;
}

export interface AdminAuditLogEntry {
  id: string;
  user_id?: string;
  user_email?: string;
  user_name?: string;
  action: string;
  entity_type: string;
  entity_id: string;
  metadata_json: string;
  ip_address: string;
  created_at: string;
}

export interface AdminActivityResponse {
  logs: AdminAuditLogEntry[];
  total: number;
}
