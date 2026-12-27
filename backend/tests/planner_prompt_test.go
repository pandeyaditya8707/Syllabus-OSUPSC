package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/syllabusos/backend/internal/models"
)

func TestPromptDrivenPlannerGeographyAndAllSubjectsDaily(t *testing.T) {
	srv, _, _ := setupTestServer(t, nil)
	codeReg, envReg := doReq(t, srv, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"full_name": "GeoDaily Aspirant",
		"email":     "geo.daily@test.in",
		"password":  "StrongPass@123",
	})
	if codeReg != http.StatusCreated {
		t.Fatalf("register failed: %d", codeReg)
	}
	var regRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(envReg.Data, &regRes)
	tok := regRes.AccessToken

	// Set future goal with 6 hrs/day
	futureDate := time.Now().UTC().AddDate(0, 6, 0).Format("2006-01-02")
	code, _ := doReq(t, srv, http.MethodPost, "/api/v1/goals", tok, map[string]any{
		"target_attempt":   "UPSC CSE 2027",
		"target_exam_date": futureDate,
		"daily_hours":      6.0,
	})
	if code != http.StatusCreated {
		t.Fatalf("create goal failed: %d", code)
	}

	// Exact messy user prompt with typos ("gerography", "dailly")
	code, env := doReq(t, srv, http.MethodPost, "/api/v1/plans/generate", tok, map[string]any{
		"prompt":       "i want to start with gerography and complete dailly all subjects",
		"horizon_days": 14,
		"auto_approve": true,
		"use_ai":       false,
	})
	if code != http.StatusCreated {
		t.Fatalf("generate plan with prompt failed: %d", code)
	}

	var pv struct {
		Plan struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"plan"`
		Tasks []struct {
			models.PlanTask
			SubjectName string `json:"subject_name"`
		} `json:"tasks"`
		LatestVersion *models.PlanVersion `json:"latest_version"`
	}
	if err := json.Unmarshal(env.Data, &pv); err != nil {
		t.Fatalf("decode plan view: %v", err)
	}
	if len(pv.Tasks) == 0 {
		t.Fatal("expected generated tasks")
	}
	if !strings.Contains(strings.ToLower(pv.Plan.Title), "geography") {
		t.Fatalf("expected plan title to mention Geography, got %q", pv.Plan.Title)
	}
	if pv.LatestVersion == nil || pv.LatestVersion.AIUsed {
		t.Fatalf("expected truthful ai_used=false when use_ai=false")
	}

	// Check Day 1 schedule
	day1 := time.Now().UTC().Format("2006-01-02")
	day1Subjects := make(map[string]bool)
	day1Minutes := 0
	firstStudySubject := ""

	for _, tk := range pv.Tasks {
		if tk.ScheduledDate != day1 {
			continue
		}
		day1Minutes += tk.EstimatedMinutes
		if tk.SubjectName != "" {
			day1Subjects[tk.SubjectName] = true
		}
		if firstStudySubject == "" && tk.ActivityType == "reading" {
			firstStudySubject = tk.SubjectName
		}
	}

	if !strings.Contains(strings.ToLower(firstStudySubject), "geography") {
		t.Fatalf("expected Day 1 first study block to be Geography, got %q", firstStudySubject)
	}
	if len(day1Subjects) < 4 {
		t.Fatalf("expected Day 1 to cover at least 4 distinct subjects in all-subjects-daily mode, got %d (%v)", len(day1Subjects), day1Subjects)
	}
	if day1Minutes > 360 {
		t.Fatalf("expected Day 1 total minutes <= 360 (6h cap), got %d", day1Minutes)
	}

	// Replan with new prompt: start with Polity & rotate all subjects daily (8h/day mentioned in prompt!)
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/plans/replan", tok, map[string]any{
		"prompt":       "Start with Polity and rotate all subjects daily 8 hours",
		"horizon_days": 14,
		"use_ai":       false,
		"auto_approve": false,
	})
	if code != http.StatusOK {
		t.Fatalf("replan with prompt failed: %d", code)
	}

	var rep struct {
		ProposedVersion *models.PlanVersion `json:"proposed_version"`
	}
	if err := json.Unmarshal(env.Data, &rep); err != nil {
		t.Fatalf("decode replan view: %v", err)
	}
	if rep.ProposedVersion == nil || rep.ProposedVersion.VersionNumber != 2 {
		t.Fatalf("expected proposed version 2, got %+v", rep.ProposedVersion)
	}

	var snapTasks []models.PlanTask
	if err := json.Unmarshal([]byte(rep.ProposedVersion.SnapshotJSON), &snapTasks); err != nil {
		t.Fatalf("decode proposed snapshot: %v", err)
	}
	if len(snapTasks) == 0 {
		t.Fatal("expected tasks in proposed v2 snapshot")
	}

	// Day 1 total load in v2 should stay <= 480m (8h cap parsed from prompt)
	day1V2Mins := 0
	for _, tk := range snapTasks {
		if tk.ScheduledDate == day1 {
			day1V2Mins += tk.EstimatedMinutes
		}
	}
	if day1V2Mins > 480 {
		t.Fatalf("expected Day 1 v2 load <= 480m (8h parsed from prompt), got %d", day1V2Mins)
	}

	// Approve v2 and confirm Polity appears FIRST on Day 1
	code, env = doReq(t, srv, http.MethodPost, "/api/v1/plans/"+pv.Plan.ID+"/approve", tok, map[string]any{
		"approve":        true,
		"version_number": 2,
	})
	if code != http.StatusOK {
		t.Fatalf("approve v2 failed: %d", code)
	}
	var approved struct {
		Tasks []struct {
			models.PlanTask
			SubjectName string `json:"subject_name"`
		} `json:"tasks"`
	}
	_ = json.Unmarshal(env.Data, &approved)

	foundFirstPolity := ""
	v2Day1Subs := make(map[string]bool)
	for _, tk := range approved.Tasks {
		if tk.ScheduledDate != day1 {
			continue
		}
		if tk.SubjectName != "" {
			v2Day1Subs[tk.SubjectName] = true
		}
		if foundFirstPolity == "" && tk.ActivityType == "reading" {
			foundFirstPolity = tk.SubjectName
		}
	}
	if !strings.Contains(strings.ToLower(foundFirstPolity), "polity") {
		t.Fatalf("expected Day 1 v2 first study block to be Polity, got %q", foundFirstPolity)
	}
	if len(v2Day1Subs) < 5 {
		t.Fatalf("expected Day 1 v2 with 8h/day to cover >= 5 subjects, got %d (%v)", len(v2Day1Subs), v2Day1Subs)
	}
}
