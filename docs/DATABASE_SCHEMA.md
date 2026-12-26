# SyllabusOS — Database Schema

All 40+ tables are defined explicitly in `backend/migrations/001_init.sql` using UUID primary keys, `created_at`/`updated_at` timestamps, foreign key constraints, and indexes.

## Table Groups

### Users, Auth & Goals
- `users`, `refresh_tokens`, `user_preferences`, `exam_goals`, `user_streaks`, `audit_logs`

### Syllabus & Chapters
- `syllabus_versions`, `examination_stages`, `syllabus_papers`, `syllabus_subjects`, `syllabus_topics` (hierarchical via `parent_topic_id`), `topic_paper_mappings` (many-to-many), `topic_prerequisites`
- `chapters`, `chapter_sections`, `learning_resources`, `topic_resource_mappings`, `content_versions`

### Progress & Sessions
- `topic_progress`, `progress_history`, `study_sessions`

### Adaptive Planner
- `study_plans`, `plan_tasks`, `plan_versions`, `plan_changes`

### Revision Engine
- `revision_schedules`, `revision_history`

### Practice, Mock Tests & Mains Answers
- `questions`, `question_options`, `question_topic_mappings`, `quiz_attempts`, `quiz_responses`, `mock_tests`, `mock_test_attempts`, `answer_submissions`, `answer_evaluations`

### Notes, Files, AI & System
- `user_notes`, `bookmarks`, `uploaded_files`, `notifications`, `ai_runs`, `scheduler_job_runs`
