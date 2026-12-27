-- Migration 002: Live AI Profile Evaluation Engine columns and history table (PostgreSQL / Neon)

ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_readiness_score DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_profile_summary TEXT NOT NULL DEFAULT '';
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_strengths_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_weaknesses_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_recommended_focus_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_evaluation_model TEXT NOT NULL DEFAULT '';
ALTER TABLE user_preferences ADD COLUMN IF NOT EXISTS ai_last_evaluated_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS ai_profile_evaluations (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    trigger_event TEXT NOT NULL,
    model_name TEXT NOT NULL,
    readiness_score DOUBLE PRECISION NOT NULL,
    evaluated_stage TEXT NOT NULL CHECK (evaluated_stage IN ('beginner', 'intermediate', 'advanced')),
    summary TEXT NOT NULL,
    strengths_json TEXT NOT NULL DEFAULT '[]',
    weaknesses_json TEXT NOT NULL DEFAULT '[]',
    recommended_focus_json TEXT NOT NULL DEFAULT '[]',
    revision_intervals_json TEXT NOT NULL DEFAULT '[1,7,21,45,90]',
    topic_adjustments_json TEXT NOT NULL DEFAULT '[]',
    context_snapshot_json TEXT NOT NULL DEFAULT '{}',
    profile_updated BOOLEAN NOT NULL DEFAULT TRUE,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_ai_profile_evals_user ON ai_profile_evaluations(user_id, created_at);
