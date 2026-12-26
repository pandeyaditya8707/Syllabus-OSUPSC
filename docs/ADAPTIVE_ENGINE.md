# SyllabusOS — Adaptive Scheduling & Revision Engine

## 1. Deterministic Study Planner (`internal/planner`)
1. **Inputs**: Target exam date, daily available study hours, buffer day of week, completed vs pending topics, topic priority weights, weak-topic flags, and due revisions.
2. **Feasibility Check**: Rejects past deadlines (`400 infeasible_deadline`) and warns when pending hours exceed available capacity before target exam date.
3. **Allocation**:
   - Due revisions receive up to 35% of daily capacity first.
   - Pending syllabus topics fill remaining daily capacity without exceeding `daily_hours * 60`.
   - Weekly buffer day reserves consolidation & catch-up time.

## 2. Missed-Day Recovery & Versioning
When a student misses days:
1. Overdue tasks (`scheduled_date < today` and status `pending` or `overdue`) are detected.
2. Overdue tasks are boosted in priority (+1) and pooled with upcoming incomplete tasks.
3. Tasks are redistributed evenly across upcoming days within the daily hour cap (buffer days capped at 40% load) — never dumped all onto the next day.
4. A new `plan_versions` snapshot and `plan_changes` diff log are created as `proposed` (or `approved` if requested) without overwriting the prior version.

## 3. Optional Ollama AI Validation
When `use_ai=true` and Ollama is reachable:
- Ollama receives minimal user context (exam date, daily hours, overdue count, weak topic IDs) and returns structured JSON advice.
- All returned `priority_topic_ids` are validated against `syllabus_topics` in the database; unknown IDs are discarded.
- If Ollama is disabled, unreachable, times out, or returns invalid JSON, the engine falls back transparently to deterministic scheduling.

## 4. Revision Intelligence Engine (`internal/revision`)
- Completing a topic (`read`, `notes_ready`, `practiced`, `mastered`) automatically creates a Day 1 revision schedule.
- Default intervals: `[1, 7, 21, 45, 90]` days (user-configurable).
- After completing a revision:
  - Low confidence (`<= 2`), quiz accuracy `< 50%`, or `needs_another_revision` resets the next interval to `2` days and flags the topic as weak.
  - Accuracy `< 70%` halves the next interval.
  - High accuracy (`>= 85%`) and confidence (`>= 4`) scales the next interval by `1.2x`.
