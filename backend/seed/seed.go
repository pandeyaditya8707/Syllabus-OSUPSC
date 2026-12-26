package seed

import (
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/syllabusos/backend/internal/auth"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

func deterministicID(key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("syllabusos:"+key)).String()
}

// Run executes idempotent seeding for UPSC syllabus, chapters, questions, mock tests, and starter accounts.
func Run(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := seedAccounts(tx); err != nil {
			return err
		}
		if err := seedSyllabus(tx); err != nil {
			return err
		}
		if err := seedDetailedChapters(tx); err != nil {
			return err
		}
		if err := seedQuestionsAndMocks(tx); err != nil {
			return err
		}
		slog.Info("idempotent seed completed")
		return nil
	})
}

func seedAccounts(tx *gorm.DB) error {
	accounts := []struct {
		key      string
		email    string
		password string
		name     string
		role     string
	}{
		{"user:aspirant", "aspirant@syllabusos.in", "Aspirant@2027", "Aarav Sharma", "aspirant"},
		{"user:admin", "admin@syllabusos.in", "Admin@2027", "SyllabusOS Curator", "admin"},
	}

	for _, acc := range accounts {
		var count int64
		if err := tx.Model(&models.User{}).Where("email = ?", acc.email).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		hash, err := auth.HashPasswordForSeed(acc.password)
		if err != nil {
			return err
		}
		uid := deterministicID(acc.key)
		user := &models.User{
			ID:                  uid,
			Email:               acc.email,
			PasswordHash:        hash,
			FullName:            acc.name,
			Role:                acc.role,
			IsActive:            true,
			OnboardingCompleted: acc.role == "admin",
		}
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		_ = tx.Create(&models.UserPreference{
			ID:                     deterministicID(acc.key + ":pref"),
			UserID:                 uid,
			Theme:                  "light",
			DailyStudyHours:        6.0,
			WeeklyAvailabilityJSON: `{"mon":6,"tue":6,"wed":6,"thu":6,"fri":6,"sat":6,"sun":4}`,
			PreferredSchedule:      "morning",
			PreparationStage:       "beginner",
			PreferredResourcesJSON: `["NCERTs","M. Laxmikanth","Spectrum Modern India"]`,
			RevisionIntervalsJSON:  "[1,7,21,45,90]",
			BufferDayOfWeek:        0,
		}).Error
		_ = tx.Create(&models.UserStreak{
			ID:     deterministicID(acc.key + ":streak"),
			UserID: uid,
		}).Error
	}
	return nil
}

type topicSeed struct {
	code        string
	subjectCode string
	parentCode  string
	title       string
	description string
	nodeType    string
	difficulty  string
	hours       float64
	priority    int
	papers      []string
	sortOrder   int
}

func seedSyllabus(tx *gorm.DB) error {
	verID := deterministicID("version:UPSC-CSE-2025-v1")
	var vCount int64
	_ = tx.Model(&models.SyllabusVersion{}).Where("id = ?", verID).Count(&vCount).Error
	if vCount == 0 {
		if err := tx.Create(&models.SyllabusVersion{
			ID:              verID,
			Code:            "UPSC-CSE-2025-v1",
			Title:           "UPSC Civil Services Examination Official Syllabus",
			SourceReference: "UPSC Civil Services Examination Official Notification (Part A & Part B)",
			IsActive:        true,
		}).Error; err != nil {
			return err
		}
	}

	stages := []struct {
		code, name, desc string
		order            int
	}{
		{"prelims", "Preliminary Examination", "Objective screening stage consisting of GS Paper I and qualifying CSAT Paper II", 1},
		{"mains", "Main Examination", "Written descriptive examination across Essay, GS I-IV, Optional Papers I-II, and Qualifying Language Papers", 2},
		{"interview", "Personality Test (Interview)", "Board interview assessing mental alertness, balance of judgement, integrity, and DAF depth", 3},
	}
	stageIDs := make(map[string]string)
	for _, st := range stages {
		sid := deterministicID("stage:" + st.code)
		stageIDs[st.code] = sid
		var c int64
		_ = tx.Model(&models.ExaminationStage{}).Where("id = ?", sid).Count(&c).Error
		if c == 0 {
			_ = tx.Create(&models.ExaminationStage{
				ID:          sid,
				VersionID:   verID,
				Code:        st.code,
				Name:        st.name,
				Description: st.desc,
				SortOrder:   st.order,
			}).Error
		}
	}

	papers := []struct {
		code, stageCode, name, desc string
		qualifying, optional        bool
		marks, order                int
	}{
		{"PRELIMS_GS1", "prelims", "Prelims GS Paper I", "Current events, History, Geography, Polity, Economy, Environment & General Science", false, false, 200, 1},
		{"PRELIMS_CSAT", "prelims", "CSAT (GS Paper II)", "Comprehension, Logical Reasoning, Analytical Ability, Numeracy & Data Interpretation (33% qualifying)", true, false, 200, 2},
		{"MAINS_ESSAY", "mains", "Essay Paper", "Two essays on philosophical, socio-economic, governance, and global themes", false, false, 250, 3},
		{"MAINS_GS1", "mains", "Mains GS I", "Indian Heritage & Culture, History, Indian Society & Geography of the World", false, false, 250, 4},
		{"MAINS_GS2", "mains", "Mains GS II", "Governance, Constitution, Polity, Social Justice and International Relations", false, false, 250, 5},
		{"MAINS_GS3", "mains", "Mains GS III", "Technology, Economic Development, Biodiversity, Environment, Security & Disaster Management", false, false, 250, 6},
		{"MAINS_GS4", "mains", "Mains GS IV", "Ethics, Integrity and Aptitude including Case Studies", false, false, 250, 7},
		{"MAINS_OPT1", "mains", "Optional Paper I", "Selected Optional Subject — Paper I (Foundational & Theoretical)", false, true, 250, 8},
		{"MAINS_OPT2", "mains", "Optional Paper II", "Selected Optional Subject — Paper II (Applied & Indian Context)", false, true, 250, 9},
		{"MAINS_LANG_A", "mains", "Indian Language (Qualifying)", "Compulsory Indian Language listed in Eighth Schedule (25% qualifying)", true, false, 300, 10},
		{"MAINS_LANG_B", "mains", "English (Qualifying)", "Compulsory English comprehension, precis & usage (25% qualifying)", true, false, 300, 11},
		{"INTERVIEW_PT", "interview", "Personality Test & DAF", "Detailed Application Form analysis, current issues, situational & ethical judgment", false, false, 275, 12},
	}
	paperIDs := make(map[string]string)
	for _, p := range papers {
		pid := deterministicID("paper:" + p.code)
		paperIDs[p.code] = pid
		var c int64
		_ = tx.Model(&models.SyllabusPaper{}).Where("id = ?", pid).Count(&c).Error
		if c == 0 {
			_ = tx.Create(&models.SyllabusPaper{
				ID:           pid,
				StageID:      stageIDs[p.stageCode],
				Code:         p.code,
				Name:         p.name,
				Description:  p.desc,
				IsQualifying: p.qualifying,
				IsOptional:   p.optional,
				MaxMarks:     p.marks,
				SortOrder:    p.order,
			}).Error
		}
	}

	subjects := []struct {
		code, name, desc, category string
		isOptional                 bool
		order                      int
	}{
		{"SUB_POLITY", "Indian Polity & Governance", "Constitution, Fundamental Rights, Parliament, Judiciary, Federalism, Panchayati Raj & Governance", "general_studies", false, 1},
		{"SUB_HISTORY", "History & Indian Heritage", "Ancient, Medieval, Art & Culture, Modern Indian National Movement & World History", "general_studies", false, 2},
		{"SUB_GEO", "Geography", "Physical, Geophysical Phenomena, Indian Geography, World Resources & Human Geography", "general_studies", false, 3},
		{"SUB_ECO", "Indian Economy", "Macroeconomics, Budgeting, Inclusive Growth, Agriculture, Infrastructure & External Sector", "general_studies", false, 4},
		{"SUB_ENV", "Environment, Ecology & Disaster Management", "Biodiversity, Climate Change, EIA, Conservation Acts & Disaster Management", "general_studies", false, 5},
		{"SUB_SCITECH", "Science & Technology", "Space, Biotechnology, IT, AI, Defence Tech & Everyday General Science", "general_studies", false, 6},
		{"SUB_SOCIETY", "Indian Society & Social Justice", "Diversity, Women, Urbanization, Poverty, Welfare Schemes & Vulnerable Sections", "general_studies", false, 7},
		{"SUB_IR", "International Relations", "India & Neighbourhood, Bilateral/Multilateral Groupings & Global Institutions", "general_studies", false, 8},
		{"SUB_SECURITY", "Internal Security", "Border Management, Left-Wing Extremism, Cyber Security & Money Laundering", "general_studies", false, 9},
		{"SUB_ETHICS", "Ethics, Integrity & Aptitude", "Ethical Frameworks, Attitude, EI, Thinkers, Probity in Governance & Case Studies", "general_studies", false, 10},
		{"SUB_CSAT", "CSAT Aptitude & Comprehension", "Reading Comprehension, Logical Reasoning, Basic Numeracy & Data Interpretation", "csat", false, 11},
		{"SUB_ESSAY", "Essay & Current Affairs", "Current Events of National/International Importance & Essay Structuring", "essay", false, 12},
		{"SUB_OPTIONAL", "Optional Subject Framework", "Configurable Optional Subject Papers I & II (PSIR, Sociology, Geography, Anthropology, etc.)", "optional", true, 13},
		{"SUB_QUAL_LANG", "Qualifying Language Papers", "Compulsory Eighth Schedule Indian Language & Qualifying English", "qualifying", false, 14},
		{"SUB_INTERVIEW", "Interview & DAF Preparation", "DAF profiling, Opinion Formation, Mock Interviews & Administrative Etiquette", "interview", false, 15},
	}
	subjectIDs := make(map[string]string)
	for _, s := range subjects {
		sid := deterministicID("subject:" + s.code)
		subjectIDs[s.code] = sid
		var c int64
		_ = tx.Model(&models.SyllabusSubject{}).Where("id = ?", sid).Count(&c).Error
		if c == 0 {
			_ = tx.Create(&models.SyllabusSubject{
				ID:          sid,
				Code:        s.code,
				Name:        s.name,
				Description: s.desc,
				Category:    s.category,
				IsOptional:  s.isOptional,
				SortOrder:   s.order,
			}).Error
		}
	}

	topics := []topicSeed{
		// Polity
		{"POL_CONST_EVOL", "SUB_POLITY", "", "Historical Underpinnings & Making of Constitution", "Regulating Acts to Constituent Assembly, Salient Features & Preamble", "chapter", "medium", 3.0, 9, []string{"PRELIMS_GS1", "MAINS_GS2"}, 1},
		{"POL_FR", "SUB_POLITY", "", "Fundamental Rights (Articles 12–35)", "Right to Equality, Freedom, Exploitation, Religion, Cultural & Constitutional Remedies", "chapter", "hard", 4.5, 10, []string{"PRELIMS_GS1", "MAINS_GS2", "MAINS_ESSAY"}, 2},
		{"POL_FR_ART14_18", "SUB_POLITY", "POL_FR", "Right to Equality (Articles 14–18)", "Rule of law, reasonable classification, affirmative action & abolition of untouchability", "topic", "medium", 1.5, 9, []string{"PRELIMS_GS1", "MAINS_GS2"}, 3},
		{"POL_FR_ART19_22", "SUB_POLITY", "POL_FR", "Right to Freedom & Article 21", "Six freedoms, due process vs procedure established by law, privacy & personal liberty", "topic", "hard", 2.0, 10, []string{"PRELIMS_GS1", "MAINS_GS2"}, 4},
		{"POL_FR_ART32", "SUB_POLITY", "POL_FR", "Right to Constitutional Remedies (Art 32 & Writs)", "Habeas Corpus, Mandamus, Prohibition, Certiorari, Quo Warranto & Basic Structure", "subtopic", "medium", 1.0, 9, []string{"PRELIMS_GS1", "MAINS_GS2"}, 5},
		{"POL_DPSP_FD", "SUB_POLITY", "", "Directive Principles & Fundamental Duties", "Socialistic, Gandhian & Liberal-Intellectual principles; 42nd Amendment & Art 51A", "chapter", "medium", 2.5, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 6},
		{"POL_PARL", "SUB_POLITY", "", "Parliament & State Legislatures", "Composition, legislative procedures, money vs financial bills, committees & anti-defection", "chapter", "hard", 5.0, 10, []string{"PRELIMS_GS1", "MAINS_GS2"}, 7},
		{"POL_EXEC", "SUB_POLITY", "", "Union & State Executive", "President, Governor, Prime Minister, Council of Ministers & Ordinance-making powers", "chapter", "medium", 3.5, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 8},
		{"POL_JUD", "SUB_POLITY", "", "Judiciary & Judicial Review", "Supreme Court, High Courts, Collegium, PIL, Tribunals & Judicial Activism", "chapter", "hard", 4.0, 9, []string{"PRELIMS_GS1", "MAINS_GS2"}, 9},
		{"POL_FED", "SUB_POLITY", "", "Federalism, Centre-State Relations & Emergency", "Seventh Schedule, GST Council, Inter-State Council, Articles 352, 356, 360", "chapter", "medium", 3.5, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 10},
		{"POL_LOCAL", "SUB_POLITY", "", "Panchayati Raj & Urban Local Bodies", "73rd & 74th Constitutional Amendments, PESA Act 1996 & Fiscal Devolution", "chapter", "medium", 2.5, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 11},
		{"POL_BODIES", "SUB_POLITY", "", "Constitutional & Statutory Bodies", "ECI, CAG, UPSC, Finance Commission, NHRC, Lokpal & Regulatory Bodies", "chapter", "easy", 3.0, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 12},
		{"POL_GOV", "SUB_POLITY", "", "Governance, Transparency & Public Policy", "RTI, Citizen's Charters, e-Governance, Civil Services Role & Rights Issues", "chapter", "medium", 3.0, 7, []string{"PRELIMS_GS1", "MAINS_GS2"}, 13},

		// History
		{"HIST_CULTURE", "SUB_HISTORY", "", "Indian Heritage, Art, Architecture & Literature", "Indus Valley art, Temple architecture, Classical dances, Painting & Bhakti-Sufi traditions", "chapter", "hard", 5.0, 9, []string{"PRELIMS_GS1", "MAINS_GS1"}, 1},
		{"HIST_ANC", "SUB_HISTORY", "", "Ancient India: Indus Valley to Gupta Age", "Harappan civilization, Vedic age, Buddhism & Jainism, Mauryan & Gupta polity", "chapter", "medium", 4.5, 8, []string{"PRELIMS_GS1", "MAINS_GS1"}, 2},
		{"HIST_MED", "SUB_HISTORY", "", "Medieval India: Delhi Sultanate, Vijayanagara & Mughals", "Administrative systems, agrarian structure, Bhakti movement & regional kingdoms", "chapter", "medium", 4.0, 7, []string{"PRELIMS_GS1", "MAINS_GS1"}, 3},
		{"HIST_INM", "SUB_HISTORY", "", "Indian National Movement (1857–1947)", "Revolt of 1857, Socio-Religious Reforms, INC Moderates/Extremists & Gandhian Mass Movements", "chapter", "hard", 6.0, 10, []string{"PRELIMS_GS1", "MAINS_GS1"}, 4},
		{"HIST_INM_GANDHI", "SUB_HISTORY", "HIST_INM", "Gandhian Era: Non-Cooperation, Civil Disobedience & Quit India", "Champaran, Khilafat, Dandi March, Gandhi-Irwin Pact, Poona Pact & 1942 movement", "topic", "medium", 2.5, 10, []string{"PRELIMS_GS1", "MAINS_GS1"}, 5},
		{"HIST_WORLD", "SUB_HISTORY", "", "Modern World History (18th Century Onwards)", "Industrial Revolution, World Wars, Decolonization & Cold War", "chapter", "medium", 3.5, 6, []string{"MAINS_GS1"}, 6},

		// Geography
		{"GEO_GEOPHYS", "SUB_GEO", "", "Geophysical Phenomena & Geomorphology", "Plate tectonics, Earthquakes, Volcanism, Tsunamis & Landform Evolution", "chapter", "medium", 3.5, 8, []string{"PRELIMS_GS1", "MAINS_GS1"}, 1},
		{"GEO_MONSOON", "SUB_GEO", "", "Climatology & Indian Monsoon Mechanism", "Jet streams, ITCZ, El Nino/La Nina, IOD, Monsoon onset/withdrawal & Tropical Cyclones", "chapter", "hard", 4.0, 10, []string{"PRELIMS_GS1", "MAINS_GS1"}, 2},
		{"GEO_INDIA_PHYS", "SUB_GEO", "", "Physical Geography & Drainage Systems of India", "Himalayan & Peninsular rivers, Physiographic divisions, Soils & Natural Vegetation", "chapter", "medium", 4.0, 9, []string{"PRELIMS_GS1", "MAINS_GS1"}, 3},
		{"GEO_RESOURCES", "SUB_GEO", "", "World & Indian Economic Resources & Industries", "Distribution of key natural resources, industrial location factors & critical minerals", "chapter", "medium", 3.0, 7, []string{"PRELIMS_GS1", "MAINS_GS1"}, 4},

		// Economy
		{"ECO_NAT_INC", "SUB_ECO", "", "National Income, Growth & Inclusive Development", "GDP/GNP accounting, Gini, Multidimensional Poverty, Demographics & Social Sector Initiatives", "chapter", "medium", 3.5, 9, []string{"PRELIMS_GS1", "MAINS_GS3"}, 1},
		{"ECO_FISCAL", "SUB_ECO", "", "Fiscal Policy, Government Budgeting & FRBM", "Revenue/Capital budgets, Deficit indicators, GST, Finance Commission & Resource Mobilization", "chapter", "hard", 4.5, 10, []string{"PRELIMS_GS1", "MAINS_GS3"}, 2},
		{"ECO_MONETARY", "SUB_ECO", "", "Monetary Policy, RBI & Banking Sector", "Repo/Reverse Repo, MPC, Inflation targeting, NPAs, Basel norms & Financial Inclusion", "chapter", "hard", 4.0, 10, []string{"PRELIMS_GS1", "MAINS_GS3"}, 3},
		{"ECO_AGRI", "SUB_ECO", "", "Agriculture, MSP, PDS & Food Processing", "Cropping patterns, irrigation, e-NAM, buffer stocks, supply chains & land reforms", "chapter", "medium", 4.0, 9, []string{"PRELIMS_GS1", "MAINS_GS3"}, 4},
		{"ECO_INFRA_EXT", "SUB_ECO", "", "Infrastructure, Investment Models & External Sector", "PPP models, BoP, Exchange rate, WTO, FDI & Sustainable Development", "chapter", "medium", 3.5, 8, []string{"PRELIMS_GS1", "MAINS_GS3"}, 5},

		// Environment & Disaster Management (demonstrates many-to-many cross-paper links)
		{"ENV_ECOLOGY", "SUB_ENV", "", "Ecosystems, Food Webs & Biogeochemical Cycles", "Terrestrial & aquatic ecosystems, productivity & ecological succession", "chapter", "easy", 2.5, 8, []string{"PRELIMS_GS1", "MAINS_GS3"}, 1},
		{"ENV_CLIMATE", "SUB_ENV", "", "Biodiversity, Climate Change & Environmental Governance", "Protected areas, Wildlife Protection Act, UNFCCC COPs, Paris Agreement, EIA & Carbon Markets", "chapter", "hard", 4.5, 10, []string{"PRELIMS_GS1", "MAINS_GS3", "MAINS_ESSAY"}, 2},
		{"ENV_DISASTER", "SUB_ENV", "", "Disaster Management & NDMA Framework", "Sendai Framework, NDMA/SDRF institutional architecture, urban floods & heatwaves", "chapter", "easy", 2.5, 7, []string{"MAINS_GS3", "MAINS_GS1"}, 3},

		// Science & Tech
		{"SCI_SPACE_DEF", "SUB_SCITECH", "", "Space Technology, Defence & Indigenization", "ISRO launch vehicles, orbits, NavIC, Aditya-L1, Chandrayaan & DRDO systems", "chapter", "medium", 3.0, 8, []string{"PRELIMS_GS1", "MAINS_GS3"}, 1},
		{"SCI_BIO_IT", "SUB_SCITECH", "", "Biotechnology, AI, Quantum & General Science", "CRISPR, mRNA vaccines, IPR, Semiconductor Mission, AI governance & everyday physics/biology", "chapter", "medium", 3.5, 9, []string{"PRELIMS_GS1", "MAINS_GS3"}, 2},

		// Society & Social Justice
		{"SOC_DIVERSITY", "SUB_SOCIETY", "", "Salient Features of Indian Society & Women Issues", "Diversity, caste, secularism, regionalism, communalism & globalization impact", "chapter", "medium", 3.0, 8, []string{"MAINS_GS1", "MAINS_ESSAY"}, 1},
		{"SOC_JUSTICE", "SUB_SOCIETY", "", "Social Justice, Welfare Schemes & Human Capital", "Health, education, hunger, poverty, SHGs, NGOs & mechanisms for vulnerable sections", "chapter", "medium", 3.5, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 2},

		// International Relations
		{"IR_NEIGHBOURS", "SUB_IR", "", "India & Its Neighbourhood Relations", "Neighbourhood First, Act East, SAGAR, border & river treaties", "chapter", "medium", 3.0, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 1},
		{"IR_GLOBAL", "SUB_IR", "", "Global Groupings, UN Reforms & Diaspora", "G20, Quad, BRICS, SCO, UNSC reforms, IMF/World Bank & Indian Diaspora", "chapter", "medium", 3.0, 8, []string{"PRELIMS_GS1", "MAINS_GS2"}, 2},

		// Internal Security
		{"SEC_INTERNAL", "SUB_SECURITY", "", "Internal Security, Cyber Security & Border Management", "LWE, North-East insurgency, money laundering (PMLA), UAPA & critical infrastructure protection", "chapter", "medium", 3.5, 8, []string{"MAINS_GS3"}, 1},

		// Ethics
		{"ETH_FOUND", "SUB_ETHICS", "", "Ethics & Human Interface, Attitude & Emotional Intelligence", "Essence of ethics, moral & political attitudes, persuasion & EI in administration", "chapter", "medium", 3.5, 8, []string{"MAINS_GS4", "MAINS_ESSAY"}, 1},
		{"ETH_THINKERS", "SUB_ETHICS", "", "Moral Thinkers & Public Service Values", "Indian & Western moral philosophers, impartiality, empathy, compassion & objectivity", "chapter", "medium", 3.0, 8, []string{"MAINS_GS4"}, 2},
		{"ETH_PROBITY_CASES", "SUB_ETHICS", "", "Probity in Governance & Ethics Case Studies", "Code of Conduct, RTI, Work Culture, Utilization of Public Funds & Structured Case Study Solving", "chapter", "hard", 4.5, 9, []string{"MAINS_GS4"}, 3},

		// CSAT
		{"CSAT_COMP", "SUB_CSAT", "", "Reading Comprehension & Inference", "Assumption, corollary, inference & tone analysis for CSAT passages", "chapter", "medium", 3.0, 8, []string{"PRELIMS_CSAT"}, 1},
		{"CSAT_LOGIC", "SUB_CSAT", "", "Logical Reasoning, Analytical Ability & Decision Making", "Syllogisms, blood relations, seating arrangement, data sufficiency & problem solving", "chapter", "medium", 3.0, 8, []string{"PRELIMS_CSAT"}, 2},
		{"CSAT_NUM", "SUB_CSAT", "", "Basic Numeracy & Data Interpretation", "Number system, percentages, ratios, permutation-combination & DI charts (Class X level)", "chapter", "hard", 4.0, 9, []string{"PRELIMS_CSAT"}, 3},

		// Essay & Current Affairs
		{"ESSAY_PHIL", "SUB_ESSAY", "", "Philosophical, Governance & Socio-Economic Essays", "Brainstorming PESTLE dimensions, anecdote framing, thesis clarity & balanced conclusions", "chapter", "medium", 3.0, 8, []string{"MAINS_ESSAY"}, 1},
		{"CA_CORE", "SUB_ESSAY", "", "Current Affairs Synthesis & Editorial Tracking", "National/International current events mapped to GS I–IV and Prelims facts", "chapter", "medium", 3.0, 9, []string{"PRELIMS_GS1", "MAINS_GS2", "MAINS_GS3", "MAINS_ESSAY"}, 2},

		// Optional
		{"OPT_P1_CORE", "SUB_OPTIONAL", "", "Optional Paper I — Core Theories & Thinkers", "Foundational concepts, methodology and classical thinkers of your chosen optional", "chapter", "hard", 8.0, 9, []string{"MAINS_OPT1"}, 1},
		{"OPT_P2_APPLIED", "SUB_OPTIONAL", "", "Optional Paper II — Indian Context & Contemporary Debates", "Applied perspectives, Indian case studies & recent scholarly debates", "chapter", "hard", 8.0, 9, []string{"MAINS_OPT2"}, 2},

		// Qualifying Languages
		{"LANG_IND", "SUB_QUAL_LANG", "", "Qualifying Indian Language Comprehension & Translation", "Comprehension, precis writing, usage, vocabulary & translation", "chapter", "easy", 2.0, 4, []string{"MAINS_LANG_A"}, 1},
		{"LANG_ENG", "SUB_QUAL_LANG", "", "Qualifying English Precis & Usage", "Essay, reading comprehension, precis writing & grammar", "chapter", "easy", 2.0, 4, []string{"MAINS_LANG_B"}, 2},

		// Interview
		{"INT_DAF", "SUB_INTERVIEW", "", "DAF Analysis, Home State, Hobby & Mock Board Prep", "Detailed Application Form breakdown, service preference justification & balanced opinion framing", "chapter", "medium", 3.0, 7, []string{"INTERVIEW_PT"}, 1},
	}

	topicIDs := make(map[string]string, len(topics))
	for _, t := range topics {
		tid := deterministicID("topic:" + t.code)
		topicIDs[t.code] = tid
		var parentPtr *string
		if t.parentCode != "" {
			pid := topicIDs[t.parentCode]
			parentPtr = &pid
		}
		var c int64
		_ = tx.Model(&models.SyllabusTopic{}).Where("id = ?", tid).Count(&c).Error
		if c == 0 {
			if err := tx.Create(&models.SyllabusTopic{
				ID:              tid,
				SubjectID:       subjectIDs[t.subjectCode],
				ParentTopicID:   parentPtr,
				Code:            t.code,
				Title:           t.title,
				Description:     t.description,
				NodeType:        t.nodeType,
				Difficulty:      t.difficulty,
				EstimatedHours:  t.hours,
				PriorityWeight:  t.priority,
				SourceReference: "UPSC CSE Official Syllabus",
				SortOrder:       t.sortOrder,
			}).Error; err != nil {
				return err
			}
		}

		for _, pCode := range t.papers {
			pid := paperIDs[pCode]
			mid := deterministicID("tpm:" + t.code + ":" + pCode)
			var mc int64
			_ = tx.Model(&models.TopicPaperMapping{}).Where("id = ?", mid).Count(&mc).Error
			if mc == 0 {
				_ = tx.Create(&models.TopicPaperMapping{
					ID:        mid,
					TopicID:   tid,
					PaperID:   pid,
					Weightage: "high",
				}).Error
			}
		}
	}

	// Prerequisites
	prereqPairs := [][2]string{
		{"POL_PARL", "POL_CONST_EVOL"},
		{"POL_JUD", "POL_FR"},
		{"ECO_FISCAL", "ECO_NAT_INC"},
		{"ENV_CLIMATE", "ENV_ECOLOGY"},
	}
	for _, pair := range prereqPairs {
		id := deterministicID("prereq:" + pair[0] + ":" + pair[1])
		var c int64
		_ = tx.Model(&models.TopicPrerequisite{}).Where("id = ?", id).Count(&c).Error
		if c == 0 {
			_ = tx.Create(&models.TopicPrerequisite{
				ID:                  id,
				TopicID:             topicIDs[pair[0]],
				PrerequisiteTopicID: topicIDs[pair[1]],
			}).Error
		}
	}

	// Ensure every chapter-level topic has at least a baseline Chapter record
	for _, t := range topics {
		if t.nodeType != "chapter" {
			continue
		}
		tid := topicIDs[t.code]
		var c int64
		_ = tx.Model(&models.Chapter{}).Where("topic_id = ?", tid).Count(&c).Error
		if c == 0 {
			slug := strings.ToLower(strings.ReplaceAll(t.code, "_", "-"))
			cid := deterministicID("chapter:" + t.code)
			objs, _ := json.Marshal([]string{
				"Master the core syllabus dimensions of " + t.title,
				"Connect Prelims factual concepts with Mains analytical framing",
				"Practice PYQs and schedule spaced revisions",
			})
			_ = tx.Create(&models.Chapter{
				ID:                     cid,
				TopicID:                tid,
				Slug:                   slug,
				Title:                  t.title,
				ShortIntro:             t.description,
				ConceptualExplanation:  "Structured study workspace for " + t.title + ". Use the sections below to track your reading progress, attach personal notes, and review Prelims/Mains expectations.",
				LearningObjectivesJSON: string(objs),
				PrelimsNotes:           "Focus on constitutional/statutory provisions, key definitions, institutional mandates, and conceptual clarity.",
				MainsDimensions:        "Structure answers with Introduction (context/data), Body (multi-dimensional analysis + challenges), and Way Forward (committee recommendations/reforms).",
				Difficulty:             t.difficulty,
				EstimatedMinutes:       int(t.hours * 60),
				IsPublished:            true,
			}).Error

			secTitles := []struct {
				title, stype, content string
				mins                  int
			}{
				{"1. Core Foundations & Scope", "concept", "Overview of **" + t.title + "**: " + t.description + "\n\nMap this chapter to official UPSC syllabus keywords before deep reading.", 30},
				{"2. Prelims Focus & Key Facts", "prelims", "Distinguish terminology, institutional powers, exceptions, and constitutional/statutory timelines.", 30},
				{"3. Mains Analytical Dimensions", "mains", "Analyze socio-economic, constitutional, administrative, and ethical dimensions with contemporary examples.", 30},
			}
			for idx, sec := range secTitles {
				_ = tx.Create(&models.ChapterSection{
					ID:               deterministicID("sec:" + t.code + ":" + string(rune('1'+idx))),
					ChapterID:        cid,
					Title:            sec.title,
					SectionType:      sec.stype,
					ContentMarkdown:  sec.content,
					SortOrder:        idx + 1,
					EstimatedMinutes: sec.mins,
				}).Error
			}
		}
	}

	return nil
}
