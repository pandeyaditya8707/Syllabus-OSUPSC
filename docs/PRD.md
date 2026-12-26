# SyllabusOS — Product Requirements Document (PRD)

## 1. Vision & Philosophy
SyllabusOS is an adaptive UPSC Civil Services Examination (CSE) preparation and learning management platform inspired by LeetCode and GitHub contribution tracking.

Core philosophy:
> **A student should never have to manually rebuild their UPSC preparation strategy every time their schedule changes.**

## 2. Target Users
- **Aspirants**: Beginners, Intermediate, and Advanced UPSC CSE candidates preparing for Prelims, Mains, Optional, and Personality Test (Interview).
- **Administrators**: Curriculum curators who manage syllabus versions, chapter learning modules, verified PYQ banks, and bulk JSON/CSV imports.

## 3. Core Capabilities
1. **Structured UPSC Syllabus**: Hierarchical Examination -> Stage -> Paper -> Subject -> Chapter -> Topic -> Subtopic model with many-to-many paper mappings (e.g., Environment & Climate Change across Prelims GS I, Mains GS III, and Essay).
2. **Chapter Learning Workspace**: 20-part structured learning pages with section reading progress, bookmarking, highlights, personal notes, resource attachments, and confidence ratings.
3. **Guided Onboarding**: Captures target attempt, target exam date, daily/weekly hours, preparation stage, optional subject, previously completed topics, and initial plan confirmation.
4. **Adaptive Study Planner & Versioning**: Deterministic daily/weekly/monthly scheduling with buffer days, overdue/missed-day detection, non-destructive plan versioning, explicit change logs, and optional Ollama AI recommendations.
5. **Revision Intelligence Engine**: Spaced-repetition cycles (1, 7, 21, 45, 90 days) tuned dynamically by quiz accuracy and confidence rating.
6. **Practice & Mock Arena**: Single-choice, multiple-choice, and assertion-reasoning questions, verified UPSC PYQs, UPSC negative marking (+2 / -0.66), timed mock tests, and scorecards.
7. **Mains Answer Writing**: Draft/submit/timer workspace with word count and rubric-based feedback (explicitly labeled as learning assistance).
8. **Analytics & Preparation Debt**: Real DB-backed GitHub-style activity heatmap, coverage vs mastery vs retention metrics, and preparation debt reduction.
9. **AI Study Assistant**: Context-aware Ollama assistant with strict user isolation and deterministic fallback when AI is unavailable.
