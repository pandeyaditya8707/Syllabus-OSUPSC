package planner

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type parsedPlanPrefs struct {
	PrioritySubjectIDs   []string
	PrioritySubjectNames []string
	AllSubjectsDaily     bool
	AllSubjectsExplicit  bool
	DailyHours           float64
}

var dailyAllRegex = regexp.MustCompile(`(?i)\b(all|every|each)\s+(the\s+)?subjects?\b|\bdail+y\s+all\b|\ball\s+dail+y\b|\brotate\s+subjects?\b|\bmultiple\s+subjects?\b|\bmulti[- ]subject\b`)
var hoursRegex = regexp.MustCompile(`(?i)\b(\d{1,2}(?:\.\d+)?)\s*(?:hours?|hrs?|h)(?:\s*/\s*day|\s+per\s+day|\s+dail+y)?\b`)

// subjectAliases maps lowercase tokens (including common abbreviations & typos) to syllabus_subjects.code.
var subjectAliases = map[string]string{
	"geography":             "SUB_GEO",
	"gerography":            "SUB_GEO",
	"geog":                  "SUB_GEO",
	"geo":                   "SUB_GEO",
	"climatology":           "SUB_GEO",
	"geomorphology":         "SUB_GEO",
	"polity":                "SUB_POLITY",
	"polty":                 "SUB_POLITY",
	"constitution":          "SUB_POLITY",
	"governance":            "SUB_POLITY",
	"laxmikanth":            "SUB_POLITY",
	"history":               "SUB_HISTORY",
	"histroy":               "SUB_HISTORY",
	"heritage":              "SUB_HISTORY",
	"ancient":               "SUB_HISTORY",
	"medieval":              "SUB_HISTORY",
	"modern india":          "SUB_HISTORY",
	"economy":               "SUB_ECO",
	"ecnomy":                "SUB_ECO",
	"economics":             "SUB_ECO",
	"economic":              "SUB_ECO",
	"budget":                "SUB_ECO",
	"environment":           "SUB_ENV",
	"enviroment":            "SUB_ENV",
	"ecology":               "SUB_ENV",
	"biodiversity":          "SUB_ENV",
	"disaster":              "SUB_ENV",
	"science and tech":      "SUB_SCITECH",
	"science & tech":        "SUB_SCITECH",
	"science":               "SUB_SCITECH",
	"scitech":               "SUB_SCITECH",
	"s&t":                   "SUB_SCITECH",
	"society":               "SUB_SOCIETY",
	"social justice":        "SUB_SOCIETY",
	"international":         "SUB_IR",
	"ir":                    "SUB_IR",
	"internal security":     "SUB_SECURITY",
	"security":              "SUB_SECURITY",
	"ethics":                "SUB_ETHICS",
	"integrity":             "SUB_ETHICS",
	"gs4":                   "SUB_ETHICS",
	"gs 4":                  "SUB_ETHICS",
	"gs iv":                 "SUB_ETHICS",
	"csat":                  "SUB_CSAT",
	"aptitude":              "SUB_CSAT",
	"numeracy":              "SUB_CSAT",
	"essay":                 "SUB_ESSAY",
	"current affairs":       "SUB_ESSAY",
	"optional":              "SUB_OPTIONAL",
	"language":              "SUB_QUAL_LANG",
	"interview":             "SUB_INTERVIEW",
	"daf":                   "SUB_INTERVIEW",
}

func parsePlanPrompt(prompt string, subjects []models.SyllabusSubject) parsedPlanPrefs {
	var out parsedPlanPrefs
	p := strings.ToLower(strings.TrimSpace(prompt))
	if p == "" {
		return out
	}

	if dailyAllRegex.MatchString(p) {
		out.AllSubjectsDaily = true
		out.AllSubjectsExplicit = true
	}

	if m := hoursRegex.FindStringSubmatch(p); len(m) >= 2 {
		if h, err := strconv.ParseFloat(m[1], 64); err == nil && h >= 1 && h <= 16 {
			out.DailyHours = h
		}
	}

	byCode := make(map[string]models.SyllabusSubject, len(subjects))
	for _, sb := range subjects {
		byCode[sb.Code] = sb
	}

	type match struct {
		pos int
		sub models.SyllabusSubject
	}
	found := make(map[string]match)

	record := func(sb models.SyllabusSubject, pos int) {
		if pos < 0 {
			return
		}
		if prev, exists := found[sb.ID]; !exists || pos < prev.pos {
			found[sb.ID] = match{pos: pos, sub: sb}
		}
	}

	// Match explicit subject names
	for _, sb := range subjects {
		nameLower := strings.ToLower(sb.Name)
		if idx := strings.Index(p, nameLower); idx >= 0 {
			record(sb, idx)
		}
	}

	// Match aliases with word boundaries so e.g. "ir" doesn't match "first"
	for alias, code := range subjectAliases {
		sb, ok := byCode[code]
		if !ok {
			continue
		}
		pat := regexp.MustCompile(`(?i)(?:^|[^a-z0-9])` + regexp.QuoteMeta(alias) + `(?:$|[^a-z0-9])`)
		if loc := pat.FindStringIndex(p); loc != nil {
			record(sb, loc[0])
		}
	}

	ordered := make([]match, 0, len(found))
	for _, m := range found {
		ordered = append(ordered, m)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].pos < ordered[j].pos
	})

	for _, m := range ordered {
		out.PrioritySubjectIDs = append(out.PrioritySubjectIDs, m.sub.ID)
		out.PrioritySubjectNames = append(out.PrioritySubjectNames, m.sub.Name)
	}
	return out
}

func mergeUniqueIDs(lists ...[]string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, list := range lists {
		for _, id := range list {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func buildStrategyNote(priorityNames []string, allSubjectsDaily bool, blockMins int, activeSubjects int, dailyHours float64, usedAI bool, prompt string) string {
	parts := make([]string, 0, 3)
	if len(priorityNames) > 0 {
		parts = append(parts, fmt.Sprintf("Starts with %s", strings.Join(priorityNames, ", ")))
	}
	if allSubjectsDaily {
		if blockMins > 0 {
			slots := int(math.Floor((dailyHours * 60) / float64(blockMins)))
			if slots > activeSubjects {
				slots = activeSubjects
			}
			if slots < 1 {
				slots = 1
			}
			parts = append(parts, fmt.Sprintf("daily multi-subject rotation (~%d subjects/day in %dm focused blocks across %d pending subjects)", slots, blockMins, activeSubjects))
		} else {
			parts = append(parts, "daily multi-subject rotation")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	mode := "Deterministic scheduler"
	if usedAI {
		mode = "AI-assisted adaptive scheduler"
	}
	note := fmt.Sprintf("%s: %s (%.1fh/day cap).", mode, strings.Join(parts, " · "), dailyHours)
	if p := strings.TrimSpace(prompt); p != "" {
		note = fmt.Sprintf("%s Applied instruction: %q.", note, p)
	}
	return note
}

func computeDailyBlockMinutes(dailyCapMinutes, numSubjects int) int {
	if numSubjects <= 1 {
		return minInt(90, dailyCapMinutes)
	}
	// Target fitting as many subjects as realistically possible with 30-90m blocks.
	targetSlots := numSubjects
	maxSlots := dailyCapMinutes / 35
	if maxSlots < 2 {
		maxSlots = 2
	}
	if targetSlots > maxSlots {
		targetSlots = maxSlots
	}
	raw := dailyCapMinutes / targetSlots
	// Round down to nearest 5 minutes for clean timer blocks
	block := (raw / 5) * 5
	if block < 30 {
		block = 30
	}
	if block > 90 {
		block = 90
	}
	if block > dailyCapMinutes {
		block = dailyCapMinutes
	}
	return block
}

// buildMultiSubjectTasks schedules topics starting with prioritySubjectIDs and,
// when allSubjectsDaily is true, rotates across all pending subjects every day
// by splitting multi-hour topics into clean focused study blocks.
func buildMultiSubjectTasks(
	planID string,
	version int,
	userID string,
	startDate time.Time,
	horizon int,
	dailyCapMinutes int,
	bufferDay int,
	pendingTopics []models.SyllabusTopic,
	dueRevs []models.RevisionSchedule,
	weakSet map[string]bool,
	prioritySubjectIDs []string,
	allSubjectsDaily bool,
	db *gorm.DB,
) ([]models.PlanTask, int, int) {
	tasks := make([]models.PlanTask, 0)
	dayLoad := make(map[string]int)

	// Schedule due revisions first (up to 25% of daily cap when rotating all subjects, 35% otherwise)
	revShare := 0.35
	if allSubjectsDaily {
		revShare = 0.25
	}
	revIdx := 0
	for offset := 0; offset < horizon && revIdx < len(dueRevs); offset++ {
		d := startDate.AddDate(0, 0, offset)
		dStr := d.Format("2006-01-02")
		revCap := int(float64(dailyCapMinutes) * revShare)
		if revCap < 45 && len(dueRevs) > 0 && dailyCapMinutes >= 60 {
			revCap = 45
		}
		for revIdx < len(dueRevs) {
			rev := dueRevs[revIdx]
			if dayLoad[dStr]+45 > revCap {
				break
			}
			var t models.SyllabusTopic
			_ = db.Where("id = ?", rev.TopicID).First(&t).Error
			tid := rev.TopicID
			tasks = append(tasks, models.PlanTask{
				ID:               models.NewUUID(),
				PlanID:           planID,
				PlanVersion:      version,
				UserID:           userID,
				TopicID:          &tid,
				Title:            fmt.Sprintf("Revise: %s", t.Title),
				ActivityType:     "revision",
				ScheduledDate:    dStr,
				EstimatedMinutes: 45,
				Priority:         5,
				Status:           "pending",
			})
			dayLoad[dStr] += 45
			revIdx++
		}
	}

	// Group pending topics by subject
	type topicChunk struct {
		topic     models.SyllabusTopic
		totalMins int
		remMins   int
		partIdx   int
		totalPart int
	}

	bySub := make(map[string][]*topicChunk)
	subWeight := make(map[string]int)
	subOrder := make([]string, 0)
	seenSub := make(map[string]bool)

	for _, t := range pendingTopics {
		mins := int(math.Round(t.EstimatedHours * 60))
		if mins < 45 {
			mins = 45
		}
		ch := &topicChunk{topic: t, totalMins: mins, remMins: mins}
		bySub[t.SubjectID] = append(bySub[t.SubjectID], ch)
		if t.PriorityWeight > subWeight[t.SubjectID] {
			subWeight[t.SubjectID] = t.PriorityWeight
		}
		if !seenSub[t.SubjectID] {
			seenSub[t.SubjectID] = true
			subOrder = append(subOrder, t.SubjectID)
		}
	}

	// Sort each subject's topics: weak first, then priority weight DESC, sort_order ASC
	for sid := range bySub {
		list := bySub[sid]
		sort.SliceStable(list, func(i, j int) bool {
			wi, wj := weakSet[list[i].topic.ID], weakSet[list[j].topic.ID]
			if wi != wj {
				return wi
			}
			if list[i].topic.PriorityWeight != list[j].topic.PriorityWeight {
				return list[i].topic.PriorityWeight > list[j].topic.PriorityWeight
			}
			return list[i].topic.SortOrder < list[j].topic.SortOrder
		})
	}

	// Order subjects: explicit prioritySubjectIDs first (in exact requested order), then remaining by weight DESC
	prioRank := make(map[string]int, len(prioritySubjectIDs))
	for i, sid := range prioritySubjectIDs {
		prioRank[sid] = i + 1
	}
	sort.SliceStable(subOrder, func(i, j int) bool {
		ri, rj := prioRank[subOrder[i]], prioRank[subOrder[j]]
		if ri > 0 && rj > 0 {
			return ri < rj
		}
		if ri > 0 {
			return true
		}
		if rj > 0 {
			return false
		}
		return subWeight[subOrder[i]] > subWeight[subOrder[j]]
	})

	activeSubjects := len(subOrder)
	if !allSubjectsDaily {
		// Priority subjects first, full topics (chunked at max 180m so a day stays balanced)
		ordered := make([]*topicChunk, 0, len(pendingTopics))
		for _, sid := range subOrder {
			ordered = append(ordered, bySub[sid]...)
		}
		maxBlock := minInt(180, dailyCapMinutes)
		if maxBlock < 45 {
			maxBlock = dailyCapMinutes
		}
		for _, ch := range ordered {
			if ch.totalMins > maxBlock {
				ch.totalPart = int(math.Ceil(float64(ch.totalMins) / float64(maxBlock)))
			} else {
				ch.totalPart = 1
			}
		}

		idx := 0
		for offset := 0; offset < horizon; offset++ {
			d := startDate.AddDate(0, 0, offset)
			dStr := d.Format("2006-01-02")
			if int(d.Weekday()) == bufferDay && offset > 0 {
				if dayLoad[dStr]+60 <= dailyCapMinutes {
					tasks = append(tasks, models.PlanTask{
						ID:               models.NewUUID(),
						PlanID:           planID,
						PlanVersion:      version,
						UserID:           userID,
						Title:            "Weekly Consolidation, MCQ Drill & Buffer Catch-up",
						ActivityType:     "buffer",
						ScheduledDate:    dStr,
						EstimatedMinutes: minInt(120, dailyCapMinutes-dayLoad[dStr]),
						Priority:         3,
						Status:           "pending",
					})
				}
				continue
			}

			for idx < len(ordered) && dayLoad[dStr] < dailyCapMinutes {
				ch := ordered[idx]
				avail := dailyCapMinutes - dayLoad[dStr]
				take := ch.remMins
				if take > maxBlock {
					take = maxBlock
				}
				if take > avail {
					if avail < 30 {
						break
					}
					take = avail
				}
				ch.partIdx++
				title := fmt.Sprintf("Study: %s", ch.topic.Title)
				if ch.totalPart > 1 || ch.remMins > take {
					title = fmt.Sprintf("Study: %s (Part %d)", ch.topic.Title, ch.partIdx)
				}
				tid := ch.topic.ID
				prio := 3
				if prioRank[ch.topic.SubjectID] > 0 || weakSet[tid] || ch.topic.PriorityWeight >= 8 {
					prio = 5
				} else if ch.topic.PriorityWeight >= 6 {
					prio = 4
				}
				tasks = append(tasks, models.PlanTask{
					ID:               models.NewUUID(),
					PlanID:           planID,
					PlanVersion:      version,
					UserID:           userID,
					TopicID:          &tid,
					Title:            title,
					ActivityType:     "reading",
					ScheduledDate:    dStr,
					EstimatedMinutes: take,
					Priority:         prio,
					Status:           "pending",
				})
				dayLoad[dStr] += take
				ch.remMins -= take
				if ch.remMins <= 0 {
					idx++
				}
			}
		}
		return tasks, 0, activeSubjects
	}

	// All-Subjects-Daily round-robin scheduling!
	blockMins := computeDailyBlockMinutes(dailyCapMinutes, activeSubjects)
	subHead := make(map[string]int, len(subOrder))
	cursor := 0 // rotates smoothly across days when total subjects exceed daily slots

	hasRemaining := func(sid string) bool {
		return subHead[sid] < len(bySub[sid])
	}
	anyRemaining := func() bool {
		for _, sid := range subOrder {
			if hasRemaining(sid) {
				return true
			}
		}
		return false
	}

	for offset := 0; offset < horizon && anyRemaining(); offset++ {
		d := startDate.AddDate(0, 0, offset)
		dStr := d.Format("2006-01-02")

		// Reserve buffer day lightly for consolidation (except Day 0 so the plan always starts immediately!)
		if int(d.Weekday()) == bufferDay && offset > 0 {
			if dayLoad[dStr]+60 <= dailyCapMinutes {
				tasks = append(tasks, models.PlanTask{
					ID:               models.NewUUID(),
					PlanID:           planID,
					PlanVersion:      version,
					UserID:           userID,
					Title:            "Weekly Consolidation, MCQ Drill & Buffer Catch-up",
					ActivityType:     "buffer",
					ScheduledDate:    dStr,
					EstimatedMinutes: minInt(120, dailyCapMinutes-dayLoad[dStr]),
					Priority:         3,
					Status:           "pending",
				})
			}
			continue
		}

		// Day 0 always starts right at prioritySubjectIDs[0] (e.g. Geography first!)
		usedToday := make(map[string]bool)
		placedInPass := 0
		for i := 0; i < len(subOrder); i++ {
			avail := dailyCapMinutes - dayLoad[dStr]
			if avail < 30 {
				break
			}
			idx := (cursor + i) % len(subOrder)
			sid := subOrder[idx]
			if usedToday[sid] || !hasRemaining(sid) {
				continue
			}

			ch := bySub[sid][subHead[sid]]
			take := blockMins
			if ch.remMins < take {
				take = ch.remMins
			}
			if take > avail {
				take = avail
			}
			if take < 30 && ch.remMins >= 30 {
				continue
			}

			ch.partIdx++
			totalParts := int(math.Ceil(float64(ch.totalMins) / float64(blockMins)))
			title := fmt.Sprintf("Study: %s", ch.topic.Title)
			if totalParts > 1 {
				title = fmt.Sprintf("Study: %s (Part %d/%d)", ch.topic.Title, ch.partIdx, totalParts)
			}
			tid := ch.topic.ID
			prio := 3
			if prioRank[sid] > 0 {
				prio = 5
			} else if weakSet[tid] || ch.topic.PriorityWeight >= 8 {
				prio = 5
			} else if ch.topic.PriorityWeight >= 6 {
				prio = 4
			}

			tasks = append(tasks, models.PlanTask{
				ID:               models.NewUUID(),
				PlanID:           planID,
				PlanVersion:      version,
				UserID:           userID,
				TopicID:          &tid,
				Title:            title,
				ActivityType:     "reading",
				ScheduledDate:    dStr,
				EstimatedMinutes: take,
				Priority:         prio,
				Status:           "pending",
			})
			dayLoad[dStr] += take
			ch.remMins -= take
			usedToday[sid] = true
			placedInPass++
			if ch.remMins <= 0 {
				subHead[sid]++
			}
		}

		// If extra daily capacity remains, give a bonus block starting from prioritySubjectIDs[0]
		for dayLoad[dStr]+30 <= dailyCapMinutes && anyRemaining() {
			progressed := false
			for _, sid := range subOrder {
				avail := dailyCapMinutes - dayLoad[dStr]
				if avail < 30 || !hasRemaining(sid) {
					continue
				}
				ch := bySub[sid][subHead[sid]]
				take := minInt(blockMins, minInt(ch.remMins, avail))
				if take < 25 {
					continue
				}
				ch.partIdx++
				totalParts := int(math.Ceil(float64(ch.totalMins) / float64(blockMins)))
				title := fmt.Sprintf("Study: %s", ch.topic.Title)
				if totalParts > 1 {
					title = fmt.Sprintf("Study: %s (Part %d/%d)", ch.topic.Title, ch.partIdx, totalParts)
				}
				tid := ch.topic.ID
				tasks = append(tasks, models.PlanTask{
					ID:               models.NewUUID(),
					PlanID:           planID,
					PlanVersion:      version,
					UserID:           userID,
					TopicID:          &tid,
					Title:            title,
					ActivityType:     "reading",
					ScheduledDate:    dStr,
					EstimatedMinutes: take,
					Priority:         4,
					Status:           "pending",
				})
				dayLoad[dStr] += take
				ch.remMins -= take
				progressed = true
				if ch.remMins <= 0 {
					subHead[sid]++
				}
				break
			}
			if !progressed {
				break
			}
		}

		// Advance rotation pointer gently on non-priority overflow so every pending subject gets touched across days
		if placedInPass > 0 && len(subOrder) > placedInPass {
			cursor = (cursor + placedInPass) % len(subOrder)
		} else {
			cursor = 0
		}
	}

	return tasks, blockMins, activeSubjects
}
