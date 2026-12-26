package seed

import (
	"encoding/json"

	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type questionSeed struct {
	key             string
	topicCode       string
	qType           string
	prompt          string
	assertion       string
	reason          string
	options         []string
	correctIndices  []int
	explanation     string
	difficulty      string
	examStage       string
	isPYQ           bool
	pyqYear         int
	sourceReference string
}

func seedQuestionsAndMocks(tx *gorm.DB) error {
	questions := []questionSeed{
		{
			key:       "pyq-2017-privacy",
			topicCode: "POL_FR",
			qType:     "single_choice",
			prompt:    "Right to Privacy is protected as an intrinsic part of Right to Life and Personal Liberty. Which of the following in the Constitution of India correctly and appropriately imply the above statement?",
			options: []string{
				"Article 14 and the provisions under the 42nd Amendment to the Constitution",
				"Article 17 and the Directive Principles of State Policy in Part IV",
				"Article 21 and the freedoms guaranteed in Part III",
				"Article 24 and the provisions under the 44th Amendment to the Constitution",
			},
			correctIndices:  []int{2},
			explanation:     "In Justice K.S. Puttaswamy (Retd.) v. Union of India (2017), a 9-judge Constitution Bench of the Supreme Court unanimously held that the Right to Privacy is protected as an intrinsic part of the right to life and personal liberty under Article 21 and as a part of the freedoms guaranteed by Part III of the Constitution.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2018,
			sourceReference: "UPSC CSE Prelims 2018 (GS Paper I)",
		},
		{
			key:       "pyq-2021-property",
			topicCode: "POL_FR",
			qType:     "single_choice",
			prompt:    "What is the position of the Right to Property in India?",
			options: []string{
				"Legal right available to citizens only",
				"Legal right available to any person",
				"Fundamental Right available to citizens only",
				"Neither Fundamental Right nor legal right",
			},
			correctIndices:  []int{1},
			explanation:     "The 44th Constitutional Amendment Act, 1978 removed the Right to Property from Part III (Articles 19(1)(f) and 31) and placed it in Article 300A ('No person shall be deprived of his property save by authority of law'). It is a constitutional/legal right available to any person, not just citizens.",
			difficulty:      "easy",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2021,
			sourceReference: "UPSC CSE Prelims 2021 (GS Paper I)",
		},
		{
			key:       "pyq-2020-rs-ls",
			topicCode: "POL_PARL",
			qType:     "single_choice",
			prompt:    "Rajya Sabha has equal powers with Lok Sabha in:",
			options: []string{
				"the matter of creating new All India Services",
				"amending the Constitution",
				"the removal of the government",
				"making cut motions",
			},
			correctIndices:  []int{1},
			explanation:     "Under Article 368, a Constitutional Amendment Bill can be introduced in either House and must be passed by each House separately with a special majority; there is no provision for a joint sitting. Creating All India Services (Art 312) is an exclusive Rajya Sabha power, whereas removal of government (No-Confidence) and cut motions belong exclusively to Lok Sabha.",
			difficulty:      "easy",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2020,
			sourceReference: "UPSC CSE Prelims 2020 (GS Paper I)",
		},
		{
			key:       "pyq-2017-iod",
			topicCode: "GEO_MONSOON",
			qType:     "single_choice",
			prompt:    "With reference to 'Indian Ocean Dipole (IOD)' sometimes mentioned in the news while forecasting Indian monsoon, which of the following statements is/are correct?\n1. IOD phenomenon is characterised by a difference in sea surface temperature between tropical Western Indian Ocean and tropical Eastern Pacific Ocean.\n2. An IOD phenomenon can influence an El Nino's impact on the monsoon.",
			options: []string{
				"1 only",
				"2 only",
				"Both 1 and 2",
				"Neither 1 nor 2",
			},
			correctIndices:  []int{1},
			explanation:     "Statement 1 is incorrect because IOD is the SST difference between the tropical Western Indian Ocean and the tropical Eastern Indian Ocean (not Eastern Pacific). Statement 2 is correct: a positive IOD can offset or mitigate the negative impact of El Nino on the Indian monsoon.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2017,
			sourceReference: "UPSC CSE Prelims 2017 (GS Paper I)",
		},
		{
			key:       "pyq-2021-montagu",
			topicCode: "HIST_INM",
			qType:     "single_choice",
			prompt:    "In the context of Indian history, the principle of 'Dyarchy' refers to:",
			options: []string{
				"Division of the central legislature into two houses",
				"Introduction of double government i.e., Central and State governments",
				"Having two sets of rulers; one in London and another in Delhi",
				"Division of the subjects delegated to the provinces into two categories",
			},
			correctIndices:  []int{3},
			explanation:     "Under the Government of India Act, 1919 (Montagu-Chelmsford Reforms), Dyarchy was introduced in the provinces by dividing provincial subjects into 'Transferred' (administered by Governor with ministers responsible to legislature) and 'Reserved' (administered by Governor with Executive Council).",
			difficulty:      "easy",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2017,
			sourceReference: "UPSC CSE Prelims 2017 (GS Paper I)",
		},
		{
			key:       "pyq-2019-swadeshi",
			topicCode: "HIST_INM",
			qType:     "single_choice",
			prompt:    "With reference to Swadeshi Movement, consider the following statements:\n1. It contributed to the revival of the indigenous artisan crafts and industries.\n2. The National Council of Education was established as a part of Swadeshi Movement.\nWhich of the statements given above is/are correct?",
			options: []string{
				"1 only",
				"2 only",
				"Both 1 and 2",
				"Neither 1 nor 2",
			},
			correctIndices:  []int{2},
			explanation:     "Both statements are correct. The Swadeshi Movement (1905) stimulated indigenous enterprises (such as Bengal Chemicals, textile mills, and crafts) and led to the establishment of the National Council of Education (1906) to impart literary, scientific, and technical education under Indian control.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           true,
			pyqYear:         2019,
			sourceReference: "UPSC CSE Prelims 2019 (GS Paper I)",
		},
		{
			key:       "pyq-2018-frbm-fiscal",
			topicCode: "ECO_FISCAL",
			qType:     "single_choice",
			prompt:    "Which of the following is NOT included in the Capital Budget of the Government of India?",
			options: []string{
				"Expenditure on acquisition of assets like roads, buildings, and machinery",
				"Loans received from foreign governments",
				"Grants given to State Governments for creation of capital assets",
				"Loans and advances granted to the States and Union Territories",
			},
			correctIndices:  []int{2},
			explanation:     "All grants-in-aid given by the Union Government to States/UTs (even if utilized for creating capital assets) are classified under Revenue Expenditure in the Union Budget. That is why the concept of 'Effective Revenue Deficit' was introduced to exclude grants for capital asset creation.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           false,
			sourceReference: "SyllabusOS Conceptual Bank (Budget Accounting)",
		},
		{
			key:       "prac-pol-writs",
			topicCode: "POL_FR",
			qType:     "single_choice",
			prompt:    "Which writ is issued by a constitutional court to inquire into the legality of a claim of a person to a public office?",
			options: []string{
				"Certiorari",
				"Mandamus",
				"Quo Warranto",
				"Prohibition",
			},
			correctIndices:  []int{2},
			explanation:     "Quo Warranto ('by what authority') is issued to prevent illegal usurpation of a public office by a person. Unlike other writs, it can be sought by any interested person and not necessarily the aggrieved person.",
			difficulty:      "easy",
			examStage:       "prelims",
			isPYQ:           false,
			sourceReference: "SyllabusOS Polity Practice Bank",
		},
		{
			key:       "prac-env-wpa",
			topicCode: "ENV_CLIMATE",
			qType:     "single_choice",
			prompt:    "Which of the following statutory bodies is chaired by the Prime Minister of India?",
			options: []string{
				"National Tiger Conservation Authority (NTCA)",
				"National Board for Wild Life (NBWL)",
				"Central Pollution Control Board (CPCB)",
				"Genetic Engineering Appraisal Committee (GEAC)",
			},
			correctIndices:  []int{1},
			explanation:     "Under the Wildlife (Protection) Act, 1972 (amended 2002), the National Board for Wild Life (NBWL) is chaired by the Prime Minister. NTCA is chaired by the Union Minister for Environment, Forest and Climate Change.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           false,
			sourceReference: "SyllabusOS Environment Practice Bank",
		},
		{
			key:       "prac-ar-art32",
			topicCode: "POL_FR",
			qType:     "assertion_reasoning",
			prompt:    "Consider the following Assertion (A) and Reason (R):",
			assertion: "High Courts under Article 226 have wider writ jurisdiction than the Supreme Court under Article 32.",
			reason:    "High Courts can issue writs not only for the enforcement of Fundamental Rights but also for any other ordinary legal right.",
			options: []string{
				"Both A and R are true, and R is the correct explanation of A",
				"Both A and R are true, but R is NOT the correct explanation of A",
				"A is true, but R is false",
				"A is false, but R is true",
			},
			correctIndices:  []int{0},
			explanation:     "Article 32 empowers the Supreme Court to issue writs solely for the enforcement of Fundamental Rights. Article 226 empowers High Courts to issue writs for Fundamental Rights as well as 'for any other purpose' (ordinary legal rights), making High Court writ jurisdiction wider in scope.",
			difficulty:      "medium",
			examStage:       "prelims",
			isPYQ:           false,
			sourceReference: "SyllabusOS Assertion-Reasoning Bank",
		},
		{
			key:       "prac-csat-num1",
			topicCode: "CSAT_NUM",
			qType:     "single_choice",
			prompt:    "A student increases their daily study speed by 25%. By what percentage should the study time be reduced to cover the same syllabus chapter?",
			options: []string{
				"15%",
				"20%",
				"25%",
				"30%",
			},
			correctIndices:  []int{1},
			explanation:     "If speed becomes 5/4 of original (125%), time required for constant work becomes 4/5 (80%) of original time, which is a 20% reduction.",
			difficulty:      "easy",
			examStage:       "csat",
			isPYQ:           false,
			sourceReference: "SyllabusOS CSAT Quantitative Bank",
		},
		{
			key:       "prac-eco-mpc",
			topicCode: "ECO_MONETARY",
			qType:     "single_choice",
			prompt:    "Under the flexible inflation targeting framework in India, who chairs the Monetary Policy Committee (MPC)?",
			options: []string{
				"Union Finance Minister",
				"Governor of the Reserve Bank of India",
				"Chief Economic Adviser",
				"Secretary, Department of Economic Affairs",
			},
			correctIndices:  []int{1},
			explanation:     "Under Section 45ZB of the RBI Act, 1934 (amended by Finance Act 2016), the 6-member Monetary Policy Committee is chaired ex-officio by the Governor of the Reserve Bank of India, who also holds a casting vote in case of a tie.",
			difficulty:      "easy",
			examStage:       "prelims",
			isPYQ:           false,
			sourceReference: "SyllabusOS Economy Bank",
		},
	}

	seededQIDs := make([]string, 0, len(questions))
	for _, qs := range questions {
		qid := deterministicID("question:" + qs.key)
		seededQIDs = append(seededQIDs, qid)
		var cnt int64
		_ = tx.Model(&models.Question{}).Where("id = ?", qid).Count(&cnt).Error
		if cnt > 0 {
			continue
		}

		var yearPtr *int
		if qs.pyqYear > 0 {
			y := qs.pyqYear
			yearPtr = &y
		}
		q := &models.Question{
			ID:              qid,
			QuestionType:    qs.qType,
			Prompt:          qs.prompt,
			AssertionText:   qs.assertion,
			ReasonText:      qs.reason,
			Explanation:     qs.explanation,
			Difficulty:      qs.difficulty,
			ExamStage:       qs.examStage,
			IsPYQ:           qs.isPYQ,
			PYQYear:         yearPtr,
			SourceReference: qs.sourceReference,
			Marks:           2.0,
			NegativeMarks:   0.66,
			IsPublished:     true,
		}
		if err := tx.Create(q).Error; err != nil {
			return err
		}

		corrMap := make(map[int]bool)
		for _, idx := range qs.correctIndices {
			corrMap[idx] = true
		}
		labels := []string{"A", "B", "C", "D"}
		for i, optText := range qs.options {
			_ = tx.Create(&models.QuestionOption{
				ID:          deterministicID("qopt:" + qs.key + ":" + labels[i]),
				QuestionID:  qid,
				OptionLabel: labels[i],
				OptionText:  optText,
				IsCorrect:   corrMap[i],
				SortOrder:   i,
			}).Error
		}
		tid := deterministicID("topic:" + qs.topicCode)
		_ = tx.Create(&models.QuestionTopicMapping{
			ID:         deterministicID("qtm:" + qs.key + ":" + qs.topicCode),
			QuestionID: qid,
			TopicID:    tid,
		}).Error
	}

	// Seed Mock Tests
	mocks := []struct {
		key      string
		title    string
		desc     string
		stage    string
		duration int
		qids     []string
	}{
		{
			key:      "mock-prelims-gs-1",
			title:    "UPSC Prelims GS Mini-Mock #1 (Polity, History, Geo, Economy)",
			desc:     "Timed mixed-subject diagnostic test featuring verified UPSC PYQs and conceptual traps with +2 / -0.66 marking.",
			stage:    "prelims",
			duration: 20,
			qids:     seededQIDs[:10],
		},
		{
			key:      "mock-polity-sprint",
			title:    "Indian Polity Core Sprint (Fundamental Rights & Parliament)",
			desc:     "Focused Prelims sprint on Part III, Articles, Writs, and Parliamentary Procedures.",
			stage:    "prelims",
			duration: 10,
			qids:     []string{seededQIDs[0], seededQIDs[1], seededQIDs[2], seededQIDs[7], seededQIDs[9]},
		},
	}

	for _, m := range mocks {
		mid := deterministicID("mock:" + m.key)
		var cnt int64
		_ = tx.Model(&models.MockTest{}).Where("id = ?", mid).Count(&cnt).Error
		if cnt == 0 {
			qjson, _ := json.Marshal(m.qids)
			_ = tx.Create(&models.MockTest{
				ID:              mid,
				Title:           m.title,
				Description:     m.desc,
				ExamStage:       m.stage,
				DurationMinutes: m.duration,
				TotalQuestions:  len(m.qids),
				QuestionIDsJSON: string(qjson),
				IsPublic:        true,
			}).Error
		}
	}

	return nil
}
