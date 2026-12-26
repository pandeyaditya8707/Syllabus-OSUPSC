package seed

import (
	"encoding/json"

	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type richChapter struct {
	topicCode     string
	slug          string
	title         string
	shortIntro    string
	histBg        string
	concept       string
	objectives    []string
	definitions   []map[string]string
	constProv     []string
	articles      []map[string]string
	judgments     []map[string]string
	committees    []string
	personalities []string
	related       []string
	prelimsNotes  string
	mainsDim      string
	pyqs          []map[string]string
	books         []map[string]string
	sections      []struct {
		title, stype, md string
		mins             int
	}
}

func seedDetailedChapters(tx *gorm.DB) error {
	chapters := []richChapter{
		{
			topicCode:  "POL_FR",
			slug:       "pol-fr",
			title:      "Fundamental Rights (Articles 12–35)",
			shortIntro: "Part III of the Constitution of India guarantees six Fundamental Rights to protect individual liberty, equality, and dignity against arbitrary state action.",
			histBg:     "Inspired by the Nehru Report (1928), the Karachi Resolution of the Indian National Congress (1931), the US Bill of Rights, and the Universal Declaration of Human Rights (1948). The Constituent Assembly placed Fundamental Rights in Part III as justiciable rights enforceable by constitutional courts.",
			concept:    "Fundamental Rights act primarily as limitations on the power of the State (defined in Article 12) and ensure political democracy. Unlike absolute rights, they are subject to reasonable restrictions in the interest of sovereignty, integrity, public order, decency, and morality. Under Article 13, any law inconsistent with Fundamental Rights is void to the extent of inconsistency, empowering judicial review.",
			objectives: []string{
				"Distinguish rights available only to citizens (Articles 15, 16, 19, 29, 30) from those available to all persons (Articles 14, 20, 21, 21A, 22, 23, 24, 25–28)",
				"Analyze the evolution of Article 21 from A.K. Gopalan (1950) to Maneka Gandhi (1978) and Puttaswamy (2017)",
				"Understand the five constitutional writs under Articles 32 and 226",
				"Evaluate the tension and harmony between Fundamental Rights and Directive Principles (DPSP)",
			},
			definitions: []map[string]string{
				{"term": "State (Article 12)", "meaning": "Includes Government and Parliament of India, Government and Legislature of each State, local authorities, and other statutory/non-statutory authorities within India or under Government control."},
				{"term": "Law (Article 13)", "meaning": "Includes permanent laws, ordinances, delegated legislation (orders, bye-laws, rules, notifications), and customs having the force of law; constitutional amendments under Art 368 are subject to Basic Structure review."},
				{"term": "Procedure Established by Law vs Due Process", "meaning": "Article 21 uses 'procedure established by law', which after Maneka Gandhi (1978) must be fair, just, and reasonable—incorporating substantive due process."},
			},
			constProv: []string{
				"Part III (Articles 12–35) — Magna Carta of India",
				"44th Constitutional Amendment Act, 1978: Moved Right to Property from Art 31 to Art 300A (legal/constitutional right); barred suspension of Articles 20 & 21 during National Emergency.",
				"86th Constitutional Amendment Act, 2002: Inserted Article 21A making free and compulsory education (6–14 years) a Fundamental Right.",
				"97th Constitutional Amendment Act, 2011: Added right to form co-operative societies under Article 19(1)(c).",
			},
			articles: []map[string]string{
				{"article": "Article 14", "summary": "Equality before law (British origin) and equal protection of laws (US origin); prohibits class legislation but allows reasonable classification."},
				{"article": "Article 17", "summary": "Abolition of Untouchability and prohibition of its practice in any form (absolute right, enforced via Protection of Civil Rights Act, 1955)."},
				{"article": "Article 19", "summary": "Six freedoms for citizens: speech & expression, assembly, association, movement, residence, and profession, subject to reasonable restrictions under Art 19(2)–(6)."},
				{"article": "Article 21", "summary": "Protection of life and personal liberty; expanded to include right to privacy, clean environment, livelihood, and speedy trial."},
				{"article": "Article 32", "summary": "Right to Constitutional Remedies; Dr. B.R. Ambedkar called it the 'heart and soul of the Constitution'."},
			},
			judgments: []map[string]string{
				{"case": "Kesavananda Bharati v. State of Kerala (1973)", "principle": "Parliament can amend any part of the Constitution including Fundamental Rights, provided it does not alter the 'Basic Structure'."},
				{"case": "Maneka Gandhi v. Union of India (1978)", "principle": "Introduced 'golden triangle' linking Articles 14, 19, and 21; procedure depriving life/liberty must be fair, just, and reasonable."},
				{"case": "Justice K.S. Puttaswamy v. Union of India (2017)", "principle": "9-judge bench unanimously affirmed Right to Privacy as an intrinsic part of Article 21."},
				{"case": "Navtej Singh Johar v. Union of India (2018)", "principle": "Decriminalized consensual adult same-sex relations by reading down Section 377 IPC under Articles 14, 15, 19, and 21."},
			},
			committees:    []string{"Sapru Committee (1945) on Justiciable & Non-Justiciable Rights", "Advisory Committee on Fundamental Rights (headed by Sardar Vallabhbhai Patel)", "Sub-Committee on Fundamental Rights (headed by J.B. Kripalani)"},
			personalities: []string{"Dr. B.R. Ambedkar", "Sardar Vallabhbhai Patel", "J.B. Kripalani", "Alladi Krishnaswami Ayyar"},
			related:       []string{"Directive Principles of State Policy", "Basic Structure Doctrine", "Judicial Review"},
			prelimsNotes:  "Key Prelims traps: (1) Right to Property is a Constitutional/Legal Right under Art 300A, NOT a Fundamental Right. (2) Art 32 applies ONLY to Fundamental Rights, whereas High Courts under Art 226 can issue writs for both FRs and ordinary legal rights. (3) Only Art 15, 16, 19, 29, 30 are exclusive to Indian citizens.",
			mainsDim:      "Mains themes: Digital rights & privacy (DPDP Act vs Art 21), Sedition/hate speech vs Art 19(1)(a) & 19(2), Horizontal application of FRs (Kaushal Kishor case 2023), Preventive detention safeguards under Art 22.",
			pyqs: []map[string]string{
				{"year": "2020", "stage": "Prelims", "question": "Right to Privacy is protected as an intrinsic part of Right to Life and Personal Liberty. Which article? (Answer: Article 21)"},
				{"year": "2021", "stage": "Prelims", "question": "Right to Property in India falls under which category? (Legal right available to any person under Art 300A)"},
				{"year": "2018", "stage": "Mains GS II", "question": "Discuss the expanding scope of Article 21 and its role in strengthening constitutional morality."},
			},
			books: []map[string]string{
				{"title": "Indian Constitution at Work (NCERT Class XI)", "type": "ncert"},
				{"title": "Indian Polity by M. Laxmikanth", "type": "standard_book"},
				{"title": "Introduction to the Constitution of India by D.D. Basu", "type": "standard_book"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. Origin, Definition of State (Art 12) & Judicial Review (Art 13)", "concept", "Article 12 defines 'State' broadly to ensure citizens can enforce Fundamental Rights against both central/state governments and public sector instrumentalities. Under Article 13, pre-constitutional and post-constitutional laws violating Part III are void (Doctrines of Eclipse and Severability).", 40},
				{"2. Right to Equality (Articles 14–18) & Freedom (Articles 19–22)", "concept", "Article 14 permits reasonable classification (intelligible differentia + rational nexus) while forbidding arbitrariness (E.P. Royappa 1974). Articles 19–22 balance individual autonomy with public order, security of the State, and procedural safeguards.", 55},
				{"3. Exploitation, Religion, Culture & Remedies (Articles 23–35)", "prelims", "Articles 23–24 protect against trafficking and child labour. Articles 25–28 guarantee freedom of conscience and religion subject to public order, morality, and health. Article 32 empowers the Supreme Court to issue Habeas Corpus, Mandamus, Prohibition, Certiorari, and Quo Warranto.", 45},
				{"4. Landmark Judgments & Mains Analytical Dimensions", "mains", "Trace Kesavananda Bharati (1973), Maneka Gandhi (1978), Minerva Mills (1980), and Puttaswamy (2017) to explain how constitutional courts harmonize Part III with Part IV (DPSP).", 40},
			},
		},
		{
			topicCode:  "POL_PARL",
			slug:       "pol-parl",
			title:      "Parliament & State Legislatures",
			shortIntro: "India follows a Westminster parliamentary system under Part V (Articles 79–122) where the executive is collectively responsible to the Lok Sabha.",
			histBg:     "Rooted in the Government of India Acts of 1919 (bicameralism at Centre) and 1935, adapted by the Constituent Assembly to ensure accountable governance and federal representation through the Rajya Sabha.",
			concept:    "Parliament consists of the President, the Rajya Sabha (Council of States), and the Lok Sabha (House of the People). Legislative business distinguishes Ordinary Bills, Money Bills (Article 110), Financial Bills (Article 117), and Constitutional Amendment Bills (Article 368).",
			objectives: []string{
				"Compare legislative powers of Lok Sabha and Rajya Sabha (Money Bills, No-Confidence Motion, Art 249, Art 312)",
				"Understand Parliamentary Committees (PAC, Estimates Committee, Public Undertakings)",
				"Analyze the Tenth Schedule (Anti-Defection Law) and Speaker's role",
			},
			definitions: []map[string]string{
				{"term": "Money Bill (Article 110)", "meaning": "Deals exclusively with matters listed in Art 110(1)(a)-(g). Certified by Speaker of Lok Sabha; Rajya Sabha can only recommend amendments within 14 days."},
				{"term": "Adjournment vs Prorogation vs Dissolution", "meaning": "Adjournment suspends a sitting; Prorogation terminates a session (by President); Dissolution ends the life of Lok Sabha."},
			},
			constProv: []string{
				"Article 79: Constitution of Parliament",
				"Article 108: Joint sitting of both Houses (not applicable to Money Bills or Constitutional Amendment Bills)",
				"Article 110: Definition of Money Bills",
				"Article 112: Annual Financial Statement (Union Budget)",
				"Tenth Schedule (52nd Amendment Act, 1985 & 91st Amendment Act, 2003): Anti-Defection Law",
			},
			articles: []map[string]string{
				{"article": "Article 85", "summary": "Sessions of Parliament; maximum gap between two sessions cannot exceed 6 months."},
				{"article": "Article 105", "summary": "Powers, privileges and immunities of Parliament and its members."},
				{"article": "Article 249", "summary": "Power of Parliament to legislate on State List in national interest via Rajya Sabha resolution (2/3rd present & voting)."},
			},
			judgments: []map[string]string{
				{"case": "Kihoto Hollohan v. Zachillhu (1992)", "principle": "Speaker's decision under Tenth Schedule is subject to judicial review on grounds of mala fides or perversity."},
				{"case": "Sita Soren v. Union of India (2024)", "principle": "7-judge bench overruled P.V. Narasimha Rao (1998), holding MPs/MLAs do not enjoy immunity under Art 105(2)/194(2) for taking bribes to vote or speak."},
			},
			committees:    []string{"Public Accounts Committee (22 members: 15 LS + 7 RS, chaired by opposition member by convention)", "Estimates Committee (30 members, all from Lok Sabha)", "Committee on Public Undertakings (22 members)"},
			personalities: []string{"G.V. Mavalankar (First Speaker of Lok Sabha)", "Dr. S. Radhakrishnan (First Chairman of Rajya Sabha)"},
			related:       []string{"Union Executive", "Federalism", "Judiciary"},
			prelimsNotes:  "Remember: On dissolution of Lok Sabha, a bill pending in Lok Sabha lapses (whether originating in LS or transmitted by RS), whereas a bill pending in Rajya Sabha not passed by Lok Sabha does NOT lapse.",
			mainsDim:      "Declining sitting days, frequent disruptions, bypassing standing committees, Money Bill certification controversies, and reforms to Tenth Schedule.",
			pyqs: []map[string]string{
				{"year": "2018", "stage": "Prelims", "question": "Regarding Money Bills (Art 110) and Speaker's certification."},
				{"year": "2020", "stage": "Prelims", "question": "Rajya Sabha has equal powers with Lok Sabha in amending the Constitution (Art 368)."},
			},
			books: []map[string]string{
				{"title": "Indian Polity by M. Laxmikanth — Parliament Chapters", "type": "standard_book"},
				{"title": "PRS Legislative Research Briefs", "type": "external_link"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. Composition, Presiding Officers & Privileges", "concept", "Lok Sabha (max 550 under 104th Amendment removing Anglo-Indian nomination) and Rajya Sabha (max 250; 12 nominated). Speaker certifies Money Bills and presides over joint sittings.", 45},
				{"2. Legislative Procedure & Lapsing of Bills", "prelims", "Trace the 3 readings of an Ordinary Bill, Joint Sitting under Art 108, and exact rules for lapsing of bills upon dissolution of Lok Sabha.", 45},
				{"3. Parliamentary Devices, Committees & Anti-Defection", "mains", "Question Hour, Zero Hour, Adjournment Motion, No-Confidence Motion (Art 75(3)), Financial Committees (PAC, Estimates, COPU), and Tenth Schedule.", 50},
			},
		},
		{
			topicCode:  "HIST_INM",
			slug:       "hist-inm",
			title:      "Indian National Movement (1857–1947)",
			shortIntro: "The organized anti-colonial struggle from the Revolt of 1857 through moderate constitutionalism, extremist mobilization, and Gandhian mass satyagraha culminating in Independence.",
			histBg:     "Economic drain under British mercantilism, socio-religious reform movements (Raja Ram Mohan Roy, Jyotirao Phule, Swami Vivekananda), and post-1857 administrative consolidation awakened modern Indian nationalism.",
			concept:    "Divided into key phases: Early Resistance & 1857 Revolt, Moderate Phase (1885–1905), Swadeshi & Extremist Phase (1905–1918), and the Gandhian Era (1919–1947) alongside revolutionary and INA streams.",
			objectives: []string{
				"Analyze the causes, nature, and consequences of the Revolt of 1857 and GOI Act 1858",
				"Compare Moderate and Extremist strategies during the Swadeshi Movement (1905)",
				"Trace Champaran, Kheda, Ahmedabad Mill Strike, Non-Cooperation, Civil Disobedience, and Quit India",
			},
			definitions: []map[string]string{
				{"term": "Drain of Wealth", "meaning": "Economic critique articulated by Dadabhai Naoroji ('Poverty and Un-British Rule in India'), R.C. Dutt, and M.G. Ranade explaining unilateral transfer of Indian surplus to Britain."},
				{"term": "Satyagraha", "meaning": "Gandhian method of non-violent resistance anchored in truth (Satya) and non-violence (Ahimsa)."},
			},
			constProv:     []string{"Government of India Act 1858 (Crown Rule)", "Indian Councils Act 1909 (Morley-Minto Reforms)", "Government of India Act 1919 (Montagu-Chelmsford, Dyarchy in Provinces)", "Government of India Act 1935 (Provincial Autonomy & All-India Federation proposal)"},
			articles:      []map[string]string{},
			judgments:     []map[string]string{},
			committees:    []string{"Hunter Commission (1919) on Jallianwala Bagh", "Simon Commission (1927)", "Nehru Committee Report (1928)", "Cabinet Mission (1946)"},
			personalities: []string{"Dadabhai Naoroji", "Bal Gangadhar Tilak", "Mahatma Gandhi", "Subhas Chandra Bose", "Bhagat Singh", "Dr. B.R. Ambedkar", "Sardar Patel"},
			related:       []string{"Socio-Religious Reform Movements", "Constitutional Evolution"},
			prelimsNotes:  "Chronology is high-yield in Prelims: Ilbert Bill (1883), INC Founding (1885), Partition of Bengal (1905), Surat Split (1907), Lucknow Pact (1916), Rowlatt Act & Jallianwala Bagh (1919), Chauri Chaura (1922), Lahore Session Purna Swaraj (1929), Dandi March (1930), Poona Pact (1932), Quit India (1942).",
			mainsDim:      "Evaluate how diverse streams—constitutionalists, Gandhian mass satyagraha, peasant/tribal uprisings, women's participation, and INA—converged to end colonial rule.",
			pyqs: []map[string]string{
				{"year": "2019", "stage": "Prelims", "question": "Swadeshi Movement & National Education / Bengal National College (Aurobindo Ghosh)."},
				{"year": "2021", "stage": "Prelims", "question": "Montagu-Chelmsford Reforms (1919) & reservation / dyarchy provisions."},
			},
			books: []map[string]string{
				{"title": "Themes in Indian History Part III (NCERT Class XII)", "type": "ncert"},
				{"title": "A Brief History of Modern India (Spectrum) by Rajiv Ahir", "type": "standard_book"},
				{"title": "India's Struggle for Independence by Bipan Chandra", "type": "standard_book"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. 1857 Revolt, Economic Critique & Early INC (1857–1905)", "concept", "Causes of 1857, Queen's Proclamation (1858), and economic nationalism led by Dadabhai Naoroji and R.C. Dutt.", 50},
				{"2. Swadeshi, Home Rule & Revolutionary Streams (1905–1918)", "concept", "Partition of Bengal (1905), Surat Split (1907), Ghadar Movement, and Lucknow Pact (1916).", 50},
				{"3. Gandhian Mass Movements & Independence (1919–1947)", "prelims", "Non-Cooperation (1920–22), Civil Disobedience & Round Table Conferences (1930–32), Provincial Ministries (1937–39), Quit India (1942), and INA.", 60},
			},
		},
		{
			topicCode:  "GEO_MONSOON",
			slug:       "geo-monsoon",
			title:      "Climatology & Indian Monsoon Mechanism",
			shortIntro: "The Indian Monsoon is a seasonal reversal of planetary winds driven by differential heating, ITCZ shift, Tibetan Plateau thermal effects, and upper-air jet streams.",
			histBg:     "Classical thermal theory (Halley) evolved into modern dynamic meteorology incorporating Rossby waves, Subtropical Westerly Jet, Tropical Easterly Jet, El Nino-Southern Oscillation (ENSO), and Indian Ocean Dipole (IOD).",
			concept:    "During summer, intense heating over NW India and the Tibetan Plateau pulls the ITCZ northward to ~20–25°N, while the Mascarene High intensifies near Madagascar, driving cross-equatorial South-West Monsoon winds deflected by Coriolis force.",
			objectives: []string{
				"Explain differential heating, ITCZ shift, and Somali Jet / Mascarene High",
				"Distinguish ENSO (El Nino / La Nina) and Indian Ocean Dipole (IOD) impacts on Indian rainfall",
				"Analyze breaks in monsoon, retreating monsoon, and tropical cyclone formation in Bay of Bengal vs Arabian Sea",
			},
			definitions: []map[string]string{
				{"term": "ITCZ (Inter-Tropical Convergence Zone)", "meaning": "Low-pressure belt where Northeast and Southeast trade winds converge; shifts to ~20-25°N over Gangetic plains in July."},
				{"term": "Indian Ocean Dipole (IOD)", "meaning": "Sea-surface temperature difference between western (Arabian Sea) and eastern (near Sumatra) Indian Ocean; positive IOD often offsets El Nino drought risk."},
			},
			constProv:     []string{},
			articles:      []map[string]string{},
			judgments:     []map[string]string{},
			committees:    []string{"IMD Monsoon Forecasting Models (Coupled Dynamical Model)"},
			personalities: []string{"Sir Gilbert Walker (Southern Oscillation)"},
			related:       []string{"Geophysical Phenomena", "Indian Agriculture & Cropping Patterns"},
			prelimsNotes:  "Tamil Nadu (Coromandel Coast) receives bulk rainfall during North-East (retreating) monsoon (Oct–Dec) because it lies in the rain-shadow of Western Ghats during SW monsoon.",
			mainsDim:      "Climate change impacts on monsoon variability: longer dry spells punctuated by extreme localized cloudbursts, warming Arabian Sea driving more severe cyclones.",
			pyqs: []map[string]string{
				{"year": "2017", "stage": "Prelims", "question": "With reference to 'Indian Ocean Dipole (IOD)', impact on El Nino and monsoon rainfall."},
			},
			books: []map[string]string{
				{"title": "India: Physical Environment (NCERT Class XI)", "type": "ncert"},
				{"title": "Fundamentals of Physical Geography (NCERT Class XI)", "type": "ncert"},
				{"title": "Certificate Physical and Human Geography by G.C. Leong", "type": "standard_book"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. Atmospheric Circulation, Jet Streams & ITCZ", "concept", "Subtropical Westerly Jet withdrawal north of Himalayas triggers burst of SW monsoon; Tropical Easterly Jet steers depressions into India.", 45},
				{"2. ENSO, IOD & Madden-Julian Oscillation", "prelims", "Understand El Nino (weakened Walker circulation), La Nina, and positive/negative IOD mechanisms.", 45},
				{"3. Retreating Monsoon & Cyclones", "mains", "October heat, NE Monsoon over Tamil Nadu, and warm SST conditions (>27°C) driving tropical cyclones.", 40},
			},
		},
		{
			topicCode:  "ECO_FISCAL",
			slug:       "eco-fiscal",
			title:      "Fiscal Policy, Government Budgeting & FRBM",
			shortIntro: "Fiscal policy governs government taxation, public expenditure, and borrowing to achieve macroeconomic stability, growth, and equity.",
			histBg:     "Article 112 mandates the Annual Financial Statement. Post-1991 reforms led to the FRBM Act, 2003 (N.K. Singh Committee review 2017) and the 101st Constitutional Amendment (2016) introducing GST.",
			concept:    "The Union Budget separates Revenue Account (recurring receipts & expenditure that neither create assets nor reduce liabilities) and Capital Account (asset-creating expenditure, disinvestment, and borrowings). Key deficits include Revenue Deficit, Effective Revenue Deficit, Fiscal Deficit, and Primary Deficit.",
			objectives: []string{
				"Distinguish Revenue Expenditure vs Capital Expenditure and calculate Fiscal/Primary Deficits",
				"Understand GST Council (Art 279A) and Finance Commission (Art 280) fiscal federalism",
				"Evaluate counter-cyclical fiscal policy vs fiscal consolidation under FRBM",
			},
			definitions: []map[string]string{
				{"term": "Fiscal Deficit", "meaning": "Total expenditure minus total non-debt receipts (indicates total borrowing requirement of the government)."},
				{"term": "Primary Deficit", "meaning": "Fiscal Deficit minus Interest Payments (shows borrowing excluding past debt servicing burden)."},
			},
			constProv:     []string{"Article 112: Annual Financial Statement", "Article 266: Consolidated Fund & Public Account of India", "Article 267: Contingency Fund of India", "Article 279A: GST Council", "Article 280: Finance Commission"},
			articles:      []map[string]string{{"article": "Article 112", "summary": "Union Budget — distinguishes expenditure charged on Consolidated Fund vs voted expenditure."}, {"article": "Article 280", "summary": "Finance Commission recommends vertical and horizontal tax devolution between Centre and States."}},
			judgments:     []map[string]string{},
			committees:    []string{"N.K. Singh Committee on FRBM Review (2017)", "16th Finance Commission (chaired by Dr. Arvind Panagariya)"},
			personalities: []string{"John Maynard Keynes (Counter-cyclical fiscal theory)", "N.K. Singh"},
			related:       []string{"Monetary Policy & RBI", "Federalism"},
			prelimsNotes:  "Receipts from disinvestment and recovery of loans are non-debt capital receipts. Grants-in-aid to states are revenue expenditure (even if states use them for assets, tracked via Effective Revenue Deficit).",
			mainsDim:      "Quality of fiscal consolidation: raising Capex-to-GDP ratio while reducing revenue deficit, GST compensation & state debt sustainability.",
			pyqs: []map[string]string{
				{"year": "2018", "stage": "Prelims", "question": "With reference to FRBM Act and escape clauses."},
				{"year": "2020", "stage": "Prelims", "question": "Non-debt capital receipts vs revenue receipts in Union Budget."},
			},
			books: []map[string]string{
				{"title": "Introductory Macroeconomics (NCERT Class XII)", "type": "ncert"},
				{"title": "Indian Economy by Vivek Singh / Ramesh Singh", "type": "standard_book"},
				{"title": "Union Budget & Economic Survey Summary", "type": "government_report"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. Budget Structure: Revenue vs Capital Accounts", "concept", "Classify tax/non-tax revenue, borrowings, disinvestment, and asset-creating capex.", 45},
				{"2. Deficit Indicators & FRBM Architecture", "prelims", "Fiscal Deficit, Revenue Deficit, Primary Deficit, Monetized Deficit, and N.K. Singh Committee 60% Debt-to-GDP target.", 45},
				{"3. GST Council & Finance Commission Devolution", "mains", "Vertical (41% under 15th FC) and horizontal devolution criteria, and cooperative fiscal federalism.", 45},
			},
		},
		{
			topicCode:  "ENV_CLIMATE",
			slug:       "env-climate",
			title:      "Biodiversity, Climate Change & Environmental Governance",
			shortIntro: "Covers biodiversity conservation laws, international climate treaties (UNFCCC, Paris Agreement, CBD), and India's net-zero & green transition strategy.",
			histBg:     "Stockholm Conference (1972) catalyzed India's Wildlife (Protection) Act 1972 and 42nd Amendment adding Article 48A and 51A(g). Rio Earth Summit (1992) established UNFCCC, CBD, and UNCCD.",
			concept:    "Bridges Prelims GS I, Mains GS III, and Essay preparation. Focuses on in-situ/ex-situ conservation, statutory environmental bodies (NBWL, NTCA, CPCB, NGT), Environmental Impact Assessment (EIA), and global climate finance/carbon markets (Article 6 of Paris Agreement).",
			objectives: []string{
				"Compare National Parks, Wildlife Sanctuaries, Biosphere Reserves, and Ramsar Wetlands",
				"Understand UNFCCC COP mechanisms, Loss & Damage Fund, and India's Panchamrit targets (2070 Net Zero)",
				"Analyze Wildlife (Protection) Amendment Act 2022 and Biological Diversity Act",
			},
			definitions: []map[string]string{
				{"term": "Common But Differentiated Responsibilities (CBDR-RC)", "meaning": "UNFCCC equity principle recognizing historical emissions of developed nations and developmental needs of developing countries."},
			},
			constProv:     []string{"Article 48A (DPSP): State shall endeavour to protect and improve the environment and safeguard forests and wildlife", "Article 51A(g) (Fundamental Duty): Duty of every citizen to protect and improve the natural environment"},
			articles:      []map[string]string{},
			judgments:     []map[string]string{{"case": "M.C. Mehta v. Union of India (1986)", "principle": "Evolved Absolute Liability principle for hazardous industries and expanded Art 21 to include right to pollution-free environment."}},
			committees:    []string{"Gadgil Committee & Kasturirangan Committee on Western Ghats"},
			personalities: []string{"M.C. Mehta", "Madhav Gadgil", "Salim Ali"},
			related:       []string{"Disaster Management", "Sustainable Development"},
			prelimsNotes:  "Wildlife Protection Act 1972 created NBWL (chaired by PM) and NTCA; Environment Protection Act 1986 is an umbrella legislation; Forest Conservation Act 1980 regulates diversion of forest land.",
			mainsDim:      "Balancing developmental infrastructure with ecological fragility, greenwashing vs genuine carbon credits, climate finance gap.",
			pyqs: []map[string]string{
				{"year": "2019", "stage": "Prelims", "question": "Which Indian Act provides for Biosphere Reserves vs National Parks? (WPA 1972 for NP/WLS; MAB UNESCO for Biosphere Reserves)."},
			},
			books: []map[string]string{
				{"title": "Biology Class XII (Ecology Chapters 13–16, NCERT)", "type": "ncert"},
				{"title": "Environment by Shankar IAS / PMF IAS", "type": "standard_book"},
			},
			sections: []struct {
				title, stype, md string
				mins             int
			}{
				{"1. Conservation Architecture & Protected Areas", "concept", "National Parks, Sanctuaries, Community/Conservation Reserves, Tiger Reserves, and Ramsar Sites.", 45},
				{"2. Indian Environmental Legislation", "prelims", "WPA 1972, EPA 1986, FCA 1980, Biological Diversity Act 2002, and NGT Act 2010.", 45},
				{"3. Climate Treaties, Carbon Markets & Net Zero", "mains", "UNFCCC, Kyoto, Paris Agreement Art 6, CBAM, and India's Updated NDCs.", 45},
			},
		},
	}

	for _, rc := range chapters {
		tid := deterministicID("topic:" + rc.topicCode)
		cid := deterministicID("chapter:" + rc.topicCode)

		objs, _ := json.Marshal(rc.objectives)
		defs, _ := json.Marshal(rc.definitions)
		cprov, _ := json.Marshal(rc.constProv)
		arts, _ := json.Marshal(rc.articles)
		judg, _ := json.Marshal(rc.judgments)
		comms, _ := json.Marshal(rc.committees)
		pers, _ := json.Marshal(rc.personalities)
		rel, _ := json.Marshal(rc.related)
		pyqs, _ := json.Marshal(rc.pyqs)
		books, _ := json.Marshal(rc.books)

		// Update baseline chapter with rich reviewed content
		_ = tx.Model(&models.Chapter{}).Where("id = ?", cid).Updates(map[string]any{
			"slug":                         rc.slug,
			"title":                        rc.title,
			"short_intro":                  rc.shortIntro,
			"historical_background":        rc.histBg,
			"conceptual_explanation":       rc.concept,
			"learning_objectives_json":     string(objs),
			"definitions_json":             string(defs),
			"constitutional_provisions_json": string(cprov),
			"important_articles_json":      string(arts),
			"landmark_judgments_json":      string(judg),
			"important_committees_json":    string(comms),
			"important_personalities_json": string(pers),
			"related_topics_json":          string(rel),
			"prelims_notes":                rc.prelimsNotes,
			"mains_dimensions":             rc.mainsDim,
			"relevant_pyqs_json":           string(pyqs),
			"suggested_books_json":         string(books),
		}).Error

		// Replace sections cleanly
		_ = tx.Where("chapter_id = ?", cid).Delete(&models.ChapterSection{}).Error
		for i, sec := range rc.sections {
			_ = tx.Create(&models.ChapterSection{
				ID:               deterministicID("richsec:" + rc.topicCode + ":" + sec.title),
				ChapterID:        cid,
				Title:            sec.title,
				SectionType:      sec.stype,
				ContentMarkdown:  sec.md,
				SortOrder:        i + 1,
				EstimatedMinutes: sec.mins,
			}).Error
		}

		// Seed learning resources for this topic
		for i, bk := range rc.books {
			rid := deterministicID("res:" + bk["title"])
			var cnt int64
			_ = tx.Model(&models.LearningResource{}).Where("id = ?", rid).Count(&cnt).Error
			if cnt == 0 {
				_ = tx.Create(&models.LearningResource{
					ID:           rid,
					Title:        bk["title"],
					ResourceType: bk["type"],
					IsOfficial:   true,
				}).Error
			}
			mid := deterministicID("trm:" + rc.topicCode + ":" + bk["title"])
			var mcnt int64
			_ = tx.Model(&models.TopicResourceMapping{}).Where("id = ?", mid).Count(&mcnt).Error
			if mcnt == 0 {
				_ = tx.Create(&models.TopicResourceMapping{
					ID:         mid,
					TopicID:    tid,
					ResourceID: rid,
					Priority:   i + 1,
				}).Error
			}
		}
	}
	return nil
}
