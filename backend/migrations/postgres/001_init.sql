-- Migration 001: Initial SyllabusOS schema (PostgreSQL / Neon)

-- 1. users
CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    full_name TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'aspirant' CHECK (role IN ('aspirant', 'admin')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    onboarding_completed BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_users_role ON users(role);

-- Refresh tokens (hashed, supports rotation and revocation)
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    family_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    replaced_by TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family_id ON refresh_tokens(family_id);

-- 2. user_preferences
CREATE TABLE IF NOT EXISTS user_preferences (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    theme TEXT NOT NULL DEFAULT 'light',
    daily_study_hours DOUBLE PRECISION NOT NULL DEFAULT 6.0,
    weekly_availability_json TEXT NOT NULL DEFAULT '{"mon":6,"tue":6,"wed":6,"thu":6,"fri":6,"sat":6,"sun":4}',
    preferred_schedule TEXT NOT NULL DEFAULT 'morning',
    preparation_stage TEXT NOT NULL DEFAULT 'beginner' CHECK (preparation_stage IN ('beginner', 'intermediate', 'advanced')),
    preferred_resources_json TEXT NOT NULL DEFAULT '[]',
    revision_intervals_json TEXT NOT NULL DEFAULT '[1,7,21,45,90]',
    buffer_day_of_week INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. exam_goals
CREATE TABLE IF NOT EXISTS exam_goals (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_attempt TEXT NOT NULL,
    target_exam_date DATE NOT NULL,
    prelims_date DATE,
    mains_date DATE,
    optional_subject TEXT NOT NULL DEFAULT '',
    daily_hours DOUBLE PRECISION NOT NULL DEFAULT 6.0,
    weekly_hours DOUBLE PRECISION NOT NULL DEFAULT 40.0,
    is_current BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_exam_goals_user_current ON exam_goals(user_id, is_current);

-- 4. syllabus_versions
CREATE TABLE IF NOT EXISTS syllabus_versions (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    source_reference TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. examination_stages
CREATE TABLE IF NOT EXISTS examination_stages (
    id TEXT PRIMARY KEY,
    version_id TEXT NOT NULL REFERENCES syllabus_versions(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(version_id, code)
);
CREATE INDEX IF NOT EXISTS idx_exam_stages_version ON examination_stages(version_id);

-- 6. syllabus_papers
CREATE TABLE IF NOT EXISTS syllabus_papers (
    id TEXT PRIMARY KEY,
    stage_id TEXT NOT NULL REFERENCES examination_stages(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_qualifying BOOLEAN NOT NULL DEFAULT FALSE,
    is_optional BOOLEAN NOT NULL DEFAULT FALSE,
    max_marks INTEGER NOT NULL DEFAULT 250,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(stage_id, code)
);
CREATE INDEX IF NOT EXISTS idx_syllabus_papers_stage ON syllabus_papers(stage_id);

-- 7. syllabus_subjects
CREATE TABLE IF NOT EXISTS syllabus_subjects (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'general_studies',
    is_optional BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8. syllabus_topics (supports Chapter -> Topic -> Subtopic hierarchy via parent_topic_id & node_type)
CREATE TABLE IF NOT EXISTS syllabus_topics (
    id TEXT PRIMARY KEY,
    subject_id TEXT NOT NULL REFERENCES syllabus_subjects(id) ON DELETE CASCADE,
    parent_topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    node_type TEXT NOT NULL DEFAULT 'topic' CHECK (node_type IN ('chapter', 'topic', 'subtopic')),
    difficulty TEXT NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('easy', 'medium', 'hard')),
    estimated_hours DOUBLE PRECISION NOT NULL DEFAULT 2.0,
    priority_weight INTEGER NOT NULL DEFAULT 5,
    source_reference TEXT NOT NULL DEFAULT 'UPSC CSE Official Notification',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(subject_id, code)
);
CREATE INDEX IF NOT EXISTS idx_syllabus_topics_subject ON syllabus_topics(subject_id);
CREATE INDEX IF NOT EXISTS idx_syllabus_topics_parent ON syllabus_topics(parent_topic_id);

-- 9. topic_paper_mappings (many-to-many across Prelims, Mains, Essay, etc.)
CREATE TABLE IF NOT EXISTS topic_paper_mappings (
    id TEXT PRIMARY KEY,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    paper_id TEXT NOT NULL REFERENCES syllabus_papers(id) ON DELETE CASCADE,
    weightage TEXT NOT NULL DEFAULT 'medium',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(topic_id, paper_id)
);
CREATE INDEX IF NOT EXISTS idx_tpm_topic ON topic_paper_mappings(topic_id);
CREATE INDEX IF NOT EXISTS idx_tpm_paper ON topic_paper_mappings(paper_id);

-- 10. topic_prerequisites
CREATE TABLE IF NOT EXISTS topic_prerequisites (
    id TEXT PRIMARY KEY,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    prerequisite_topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(topic_id, prerequisite_topic_id)
);
CREATE INDEX IF NOT EXISTS idx_topic_prereq_topic ON topic_prerequisites(topic_id);

-- 11. chapters (detailed learning module linked to a syllabus topic)
CREATE TABLE IF NOT EXISTS chapters (
    id TEXT PRIMARY KEY,
    topic_id TEXT NOT NULL UNIQUE REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    short_intro TEXT NOT NULL DEFAULT '',
    historical_background TEXT NOT NULL DEFAULT '',
    conceptual_explanation TEXT NOT NULL DEFAULT '',
    learning_objectives_json TEXT NOT NULL DEFAULT '[]',
    definitions_json TEXT NOT NULL DEFAULT '[]',
    constitutional_provisions_json TEXT NOT NULL DEFAULT '[]',
    important_articles_json TEXT NOT NULL DEFAULT '[]',
    landmark_judgments_json TEXT NOT NULL DEFAULT '[]',
    important_committees_json TEXT NOT NULL DEFAULT '[]',
    important_personalities_json TEXT NOT NULL DEFAULT '[]',
    related_topics_json TEXT NOT NULL DEFAULT '[]',
    prelims_notes TEXT NOT NULL DEFAULT '',
    mains_dimensions TEXT NOT NULL DEFAULT '',
    relevant_pyqs_json TEXT NOT NULL DEFAULT '[]',
    suggested_books_json TEXT NOT NULL DEFAULT '[]',
    difficulty TEXT NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('easy', 'medium', 'hard')),
    estimated_minutes INTEGER NOT NULL DEFAULT 120,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    content_version_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_chapters_topic ON chapters(topic_id);

-- 12. chapter_sections
CREATE TABLE IF NOT EXISTS chapter_sections (
    id TEXT PRIMARY KEY,
    chapter_id TEXT NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    section_type TEXT NOT NULL DEFAULT 'concept',
    content_markdown TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    estimated_minutes INTEGER NOT NULL DEFAULT 15,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_chapter_sections_chapter ON chapter_sections(chapter_id);

-- 13. learning_resources
CREATE TABLE IF NOT EXISTS learning_resources (
    id TEXT PRIMARY KEY,
    user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    resource_type TEXT NOT NULL DEFAULT 'standard_book' CHECK (resource_type IN ('ncert', 'standard_book', 'government_report', 'newspaper', 'personal_notes', 'coaching_reference', 'external_link')),
    author_or_source TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    is_official BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 14. topic_resource_mappings
CREATE TABLE IF NOT EXISTS topic_resource_mappings (
    id TEXT PRIMARY KEY,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    resource_id TEXT NOT NULL REFERENCES learning_resources(id) ON DELETE CASCADE,
    priority INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(topic_id, resource_id)
);

-- 15. topic_progress
CREATE TABLE IF NOT EXISTS topic_progress (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'not_started' CHECK (status IN ('not_started', 'reading', 'read', 'notes_ready', 'practiced', 'revision_due', 'mastered')),
    completion_percent INTEGER NOT NULL DEFAULT 0 CHECK (completion_percent >= 0 AND completion_percent <= 100),
    confidence_rating INTEGER NOT NULL DEFAULT 0 CHECK (confidence_rating >= 0 AND confidence_rating <= 5),
    completed_sections_json TEXT NOT NULL DEFAULT '[]',
    highlights_json TEXT NOT NULL DEFAULT '[]',
    is_weak BOOLEAN NOT NULL DEFAULT FALSE,
    total_study_minutes INTEGER NOT NULL DEFAULT 0,
    last_studied_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id, topic_id)
);
CREATE INDEX IF NOT EXISTS idx_topic_progress_user ON topic_progress(user_id);
CREATE INDEX IF NOT EXISTS idx_topic_progress_status ON topic_progress(user_id, status);

-- 16. progress_history
CREATE TABLE IF NOT EXISTS progress_history (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    previous_status TEXT NOT NULL,
    new_status TEXT NOT NULL,
    previous_percent INTEGER NOT NULL DEFAULT 0,
    new_percent INTEGER NOT NULL DEFAULT 0,
    confidence_rating INTEGER NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_progress_history_user_topic ON progress_history(user_id, topic_id);

-- 17. study_sessions
CREATE TABLE IF NOT EXISTS study_sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    chapter_id TEXT REFERENCES chapters(id) ON DELETE SET NULL,
    plan_task_id TEXT,
    category TEXT NOT NULL DEFAULT 'reading' CHECK (category IN ('reading', 'note_making', 'revision', 'mcq_practice', 'answer_writing', 'mock_test')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'completed', 'cancelled')),
    started_at TIMESTAMPTZ NOT NULL,
    paused_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    accumulated_seconds INTEGER NOT NULL DEFAULT 0,
    planned_minutes INTEGER NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    client_session_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_study_sessions_user_status ON study_sessions(user_id, status);
CREATE INDEX IF NOT EXISTS idx_study_sessions_user_started ON study_sessions(user_id, started_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_study_sessions_client_key ON study_sessions(user_id, client_session_key) WHERE client_session_key IS NOT NULL AND client_session_key != '';

-- 18. study_plans
CREATE TABLE IF NOT EXISTS study_plans (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    goal_id TEXT NOT NULL REFERENCES exam_goals(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('proposed', 'active', 'superseded', 'archived')),
    current_version INTEGER NOT NULL DEFAULT 1,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    is_current BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_study_plans_user_current ON study_plans(user_id, is_current);

-- 19. plan_tasks
CREATE TABLE IF NOT EXISTS plan_tasks (
    id TEXT PRIMARY KEY,
    plan_id TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
    plan_version INTEGER NOT NULL DEFAULT 1,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    paper_id TEXT REFERENCES syllabus_papers(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    activity_type TEXT NOT NULL DEFAULT 'reading' CHECK (activity_type IN ('reading', 'note_making', 'revision', 'mcq_practice', 'answer_writing', 'mock_test', 'buffer', 'personal')),
    scheduled_date DATE NOT NULL,
    estimated_minutes INTEGER NOT NULL DEFAULT 60,
    actual_minutes INTEGER NOT NULL DEFAULT 0,
    priority INTEGER NOT NULL DEFAULT 2 CHECK (priority >= 1 AND priority <= 5),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_progress', 'completed', 'skipped', 'overdue', 'rescheduled')),
    is_personal BOOLEAN NOT NULL DEFAULT FALSE,
    completed_at TIMESTAMPTZ,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_plan_tasks_plan_date ON plan_tasks(plan_id, scheduled_date);
CREATE INDEX IF NOT EXISTS idx_plan_tasks_user_date_status ON plan_tasks(user_id, scheduled_date, status);

-- 20. plan_versions
CREATE TABLE IF NOT EXISTS plan_versions (
    id TEXT PRIMARY KEY,
    plan_id TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
    version_number INTEGER NOT NULL,
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'approved' CHECK (status IN ('proposed', 'approved', 'rejected', 'superseded')),
    snapshot_json TEXT NOT NULL,
    ai_recommendation_json TEXT NOT NULL DEFAULT '{}',
    ai_used BOOLEAN NOT NULL DEFAULT FALSE,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(plan_id, version_number)
);
CREATE INDEX IF NOT EXISTS idx_plan_versions_plan ON plan_versions(plan_id);

-- 21. plan_changes
CREATE TABLE IF NOT EXISTS plan_changes (
    id TEXT PRIMARY KEY,
    plan_id TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
    from_version INTEGER NOT NULL,
    to_version INTEGER NOT NULL,
    change_type TEXT NOT NULL,
    task_id TEXT,
    topic_id TEXT,
    old_date TEXT NOT NULL DEFAULT '',
    new_date TEXT NOT NULL DEFAULT '',
    explanation TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_plan_changes_plan ON plan_changes(plan_id);

-- 22. revision_schedules
CREATE TABLE IF NOT EXISTS revision_schedules (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    original_study_date DATE NOT NULL,
    scheduled_date DATE NOT NULL,
    actual_revision_date DATE,
    revision_number INTEGER NOT NULL DEFAULT 1,
    interval_days INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'due', 'overdue', 'completed', 'skipped')),
    last_quiz_accuracy DOUBLE PRECISION,
    confidence_score INTEGER NOT NULL DEFAULT 0,
    next_recommended_date DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_revision_schedules_user_date ON revision_schedules(user_id, scheduled_date, status);
CREATE INDEX IF NOT EXISTS idx_revision_schedules_user_topic ON revision_schedules(user_id, topic_id);

-- 23. revision_history
CREATE TABLE IF NOT EXISTS revision_history (
    id TEXT PRIMARY KEY,
    revision_schedule_id TEXT NOT NULL REFERENCES revision_schedules(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    revision_number INTEGER NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL,
    time_spent_minutes INTEGER NOT NULL DEFAULT 0,
    quiz_accuracy DOUBLE PRECISION,
    confidence_level INTEGER NOT NULL DEFAULT 3,
    needs_another_revision BOOLEAN NOT NULL DEFAULT FALSE,
    next_interval_days INTEGER NOT NULL DEFAULT 7,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_revision_history_user ON revision_history(user_id);

-- 24. questions
CREATE TABLE IF NOT EXISTS questions (
    id TEXT PRIMARY KEY,
    question_type TEXT NOT NULL DEFAULT 'single_choice' CHECK (question_type IN ('single_choice', 'multiple_choice', 'assertion_reasoning')),
    prompt TEXT NOT NULL,
    assertion_text TEXT NOT NULL DEFAULT '',
    reason_text TEXT NOT NULL DEFAULT '',
    explanation TEXT NOT NULL,
    difficulty TEXT NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('easy', 'medium', 'hard')),
    exam_stage TEXT NOT NULL DEFAULT 'prelims' CHECK (exam_stage IN ('prelims', 'mains', 'csat')),
    is_pyq BOOLEAN NOT NULL DEFAULT FALSE,
    pyq_year INTEGER,
    source_reference TEXT NOT NULL DEFAULT '',
    marks DOUBLE PRECISION NOT NULL DEFAULT 2.0,
    negative_marks DOUBLE PRECISION NOT NULL DEFAULT 0.66,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_questions_stage_pyq ON questions(exam_stage, is_pyq, pyq_year);

-- 25. question_options
CREATE TABLE IF NOT EXISTS question_options (
    id TEXT PRIMARY KEY,
    question_id TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    option_label TEXT NOT NULL,
    option_text TEXT NOT NULL,
    is_correct BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_question_options_q ON question_options(question_id);

-- 26. question_topic_mappings
CREATE TABLE IF NOT EXISTS question_topic_mappings (
    id TEXT PRIMARY KEY,
    question_id TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    topic_id TEXT NOT NULL REFERENCES syllabus_topics(id) ON DELETE CASCADE,
    UNIQUE(question_id, topic_id)
);
CREATE INDEX IF NOT EXISTS idx_qtm_topic ON question_topic_mappings(topic_id);

-- 27. quiz_attempts
CREATE TABLE IF NOT EXISTS quiz_attempts (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'practice' CHECK (mode IN ('subject', 'chapter', 'random', 'timed', 'pyq', 'practice')),
    subject_id TEXT REFERENCES syllabus_subjects(id) ON DELETE SET NULL,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    total_questions INTEGER NOT NULL DEFAULT 0,
    correct_count INTEGER NOT NULL DEFAULT 0,
    incorrect_count INTEGER NOT NULL DEFAULT 0,
    unattempted_count INTEGER NOT NULL DEFAULT 0,
    score DOUBLE PRECISION NOT NULL DEFAULT 0,
    max_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    accuracy_percent DOUBLE PRECISION NOT NULL DEFAULT 0,
    time_limit_seconds INTEGER NOT NULL DEFAULT 0,
    time_taken_seconds INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'submitted')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_quiz_attempts_user ON quiz_attempts(user_id, created_at);

-- 28. quiz_responses
CREATE TABLE IF NOT EXISTS quiz_responses (
    id TEXT PRIMARY KEY,
    quiz_attempt_id TEXT NOT NULL REFERENCES quiz_attempts(id) ON DELETE CASCADE,
    question_id TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    selected_option_ids_json TEXT NOT NULL DEFAULT '[]',
    is_correct BOOLEAN NOT NULL DEFAULT FALSE,
    is_attempted BOOLEAN NOT NULL DEFAULT FALSE,
    is_bookmarked BOOLEAN NOT NULL DEFAULT FALSE,
    time_spent_seconds INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(quiz_attempt_id, question_id)
);
CREATE INDEX IF NOT EXISTS idx_quiz_responses_attempt ON quiz_responses(quiz_attempt_id);

-- 29. mock_tests
CREATE TABLE IF NOT EXISTS mock_tests (
    id TEXT PRIMARY KEY,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    exam_stage TEXT NOT NULL DEFAULT 'prelims',
    paper_id TEXT REFERENCES syllabus_papers(id) ON DELETE SET NULL,
    duration_minutes INTEGER NOT NULL DEFAULT 120,
    total_questions INTEGER NOT NULL DEFAULT 0,
    question_ids_json TEXT NOT NULL DEFAULT '[]',
    is_public BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 30. mock_test_attempts
CREATE TABLE IF NOT EXISTS mock_test_attempts (
    id TEXT PRIMARY KEY,
    mock_test_id TEXT NOT NULL REFERENCES mock_tests(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    quiz_attempt_id TEXT REFERENCES quiz_attempts(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'submitted', 'auto_submitted')),
    score DOUBLE PRECISION NOT NULL DEFAULT 0,
    max_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    accuracy_percent DOUBLE PRECISION NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL,
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_mock_attempts_user ON mock_test_attempts(user_id);

-- 31. answer_submissions
CREATE TABLE IF NOT EXISTS answer_submissions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    paper_id TEXT REFERENCES syllabus_papers(id) ON DELETE SET NULL,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    question_text TEXT NOT NULL,
    answer_text TEXT NOT NULL DEFAULT '',
    word_count INTEGER NOT NULL DEFAULT 0,
    time_spent_seconds INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'evaluated')),
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_answer_submissions_user ON answer_submissions(user_id);

-- 32. answer_evaluations
CREATE TABLE IF NOT EXISTS answer_evaluations (
    id TEXT PRIMARY KEY,
    submission_id TEXT NOT NULL UNIQUE REFERENCES answer_submissions(id) ON DELETE CASCADE,
    evaluator_type TEXT NOT NULL DEFAULT 'deterministic' CHECK (evaluator_type IN ('ollama_ai', 'deterministic', 'mentor')),
    overall_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    max_score DOUBLE PRECISION NOT NULL DEFAULT 10,
    relevance_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    structure_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    content_depth_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    feedback_json TEXT NOT NULL DEFAULT '{}',
    disclaimer TEXT NOT NULL DEFAULT 'AI/automated feedback is for learning assistance only, not official UPSC marking.',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 33. user_notes
CREATE TABLE IF NOT EXISTS user_notes (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    chapter_id TEXT REFERENCES chapters(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    content_markdown TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'personal_notes',
    tags_json TEXT NOT NULL DEFAULT '[]',
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_user_notes_user ON user_notes(user_id);
CREATE INDEX IF NOT EXISTS idx_user_notes_topic ON user_notes(user_id, topic_id);

-- 34. bookmarks
CREATE TABLE IF NOT EXISTS bookmarks (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('chapter', 'section', 'topic', 'question', 'resource', 'note')),
    entity_id TEXT NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id, entity_type, entity_id)
);
CREATE INDEX IF NOT EXISTS idx_bookmarks_user ON bookmarks(user_id);

-- 35. notifications
CREATE TABLE IF NOT EXISTS notifications (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notification_type TEXT NOT NULL CHECK (notification_type IN ('revision_due', 'overdue_chapter', 'upcoming_test', 'missed_study_day', 'daily_plan_complete', 'milestone', 'system')),
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    link_url TEXT NOT NULL DEFAULT '',
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    dedupe_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    read_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_read ON notifications(user_id, is_read);
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_dedupe ON notifications(user_id, dedupe_key) WHERE dedupe_key IS NOT NULL AND dedupe_key != '';

-- 36. user_streaks
CREATE TABLE IF NOT EXISTS user_streaks (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    current_streak INTEGER NOT NULL DEFAULT 0,
    longest_streak INTEGER NOT NULL DEFAULT 0,
    last_active_date DATE,
    total_active_days INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 37. ai_runs
CREATE TABLE IF NOT EXISTS ai_runs (
    id TEXT PRIMARY KEY,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    run_type TEXT NOT NULL,
    provider TEXT NOT NULL DEFAULT 'ollama',
    model_name TEXT NOT NULL DEFAULT '',
    prompt_summary TEXT NOT NULL DEFAULT '',
    response_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'success' CHECK (status IN ('success', 'fallback', 'error', 'timeout')),
    error_message TEXT NOT NULL DEFAULT '',
    latency_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_ai_runs_user ON ai_runs(user_id, created_at);

-- 38. content_versions
CREATE TABLE IF NOT EXISTS content_versions (
    id TEXT PRIMARY KEY,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    version_number INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'reviewed', 'published', 'archived')),
    changed_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    change_summary TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_content_versions_entity ON content_versions(entity_type, entity_id);

-- 39. uploaded_files
CREATE TABLE IF NOT EXISTS uploaded_files (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id TEXT REFERENCES syllabus_topics(id) ON DELETE SET NULL,
    original_filename TEXT NOT NULL,
    stored_filename TEXT NOT NULL UNIQUE,
    mime_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    category TEXT NOT NULL DEFAULT 'personal_notes',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_uploaded_files_user ON uploaded_files(user_id);

-- 40. audit_logs
CREATE TABLE IF NOT EXISTS audit_logs (
    id TEXT PRIMARY KEY,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL DEFAULT '',
    entity_id TEXT NOT NULL DEFAULT '',
    metadata_json TEXT NOT NULL DEFAULT '{}',
    ip_address TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_user ON audit_logs(user_id, created_at);

-- Background job execution log for idempotency
CREATE TABLE IF NOT EXISTS scheduler_job_runs (
    id TEXT PRIMARY KEY,
    job_name TEXT NOT NULL,
    run_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'completed',
    details TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(job_name, run_date)
);
