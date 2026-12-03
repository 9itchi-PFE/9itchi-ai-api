package api

import "time"

// Limits on what the gateway accepts and returns.
const (
	MaxResumeTextLen = 60000
	MaxRewriteLen    = 2000
	MaxSuggestionLen = 400
	MaxSuggestions   = 3
)

// ResumeContent mirrors resume-api's resumes.content schema (snake_case JSON).
type ResumeContent struct {
	Contact        Contact         `json:"contact"`
	Summary        string          `json:"summary"`
	Experience     []Experience    `json:"experience"`
	Education      []Education     `json:"education"`
	Projects       []Project       `json:"projects"`
	Skills         []string        `json:"skills"`
	SkillGroups    []SkillGroup    `json:"skill_groups"`
	Languages      []string        `json:"languages"`
	Certifications []Certification `json:"certifications"`
	Extra          []ExtraSection  `json:"extra"`
}

type Project struct {
	Name        string   `json:"name"`
	Tech        string   `json:"tech"`
	Year        string   `json:"year"`
	Start       string   `json:"start,omitempty"`
	End         string   `json:"end,omitempty"`
	Description []string `json:"description"`
}

type SkillGroup struct {
	Label string   `json:"label"`
	Items []string `json:"items"`
}

// ExtraSection is any other section of the CV (clubs, awards, volunteering...).
type ExtraSection struct {
	Title   string       `json:"title"`
	Items   []string     `json:"items"`
	Entries []ExtraEntry `json:"entries,omitempty"`
}

// ExtraEntry is one dated item of an extra section (an award, a club role, a volunteering post): the same fields as an
// education or experience entry, so its date and place are not read as bullet lines.
type ExtraEntry struct {
	Title       string   `json:"title"`
	Subtitle    string   `json:"subtitle,omitempty"`
	Location    string   `json:"location,omitempty"`
	Start       string   `json:"start,omitempty"`
	End         string   `json:"end,omitempty"`
	Description []string `json:"description,omitempty"`
}

type Contact struct {
	Name     string   `json:"name"`
	Headline string   `json:"headline"`
	Email    string   `json:"email"`
	Phone    string   `json:"phone"`
	Location string   `json:"location"`
	Links    []string `json:"links"`
}

type Experience struct {
	Company     string   `json:"company"`
	Title       string   `json:"title"`
	Kind        string   `json:"kind"`
	Location    string   `json:"location"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Description []string `json:"description"`
}

type Education struct {
	School   string `json:"school"`
	Degree   string `json:"degree"`
	Location string `json:"location"`
	Start    string `json:"start"`
	End      string `json:"end"`
}

type Certification struct {
	Name   string `json:"name"`
	Issuer string `json:"issuer"`
	Year   string `json:"year"`
}

// ParseResumeRequest is the body of POST /ai/resume/parse: the plain text extracted from an uploaded CV.
// Either the text or an image (a photo or scan of the CV, base64, 10 MB at most) is given.
type ParseResumeRequest struct {
	Text  string      `json:"text" binding:"required_without=Image,max=60000"`
	Image *ParseImage `json:"image" binding:"omitempty"`
}

// ParseImage is a picture of a CV.
type ParseImage struct {
	MediaType string `json:"media_type" binding:"required,oneof=image/jpeg image/png"`
	Data      string `json:"data" binding:"required,max=14000000"`
}

// MaxImageBytes caps a decoded CV picture (the upload limit of resume-api).
const MaxImageBytes = 10 * 1024 * 1024

// ParseResumeResponse is the structured CV, its language (fr, en or ar), the sections that are missing and
// what the reading changed (screen 1.2c « Ce qu'on a changé »).
type ParseResumeResponse struct {
	Content  ResumeContent `json:"content"`
	Language string        `json:"language"`
	Missing  []string      `json:"missing"`
	Changes  ParseChanges  `json:"changes"`
}

// ParseChanges counts the lines rewritten to start with a past-tense verb and names the personal details
// left out: age, birth_date, nationality, marital_status, full_address.
type ParseChanges struct {
	Rewritten int      `json:"rewritten"`
	Removed   []string `json:"removed"`
}

// RemovableDetails are the personal details a CV should not carry (rule 2 of the CV check).
var RemovableDetails = []string{"age", "birth_date", "nationality", "marital_status", "full_address"}

// RewriteSectionRequest is the body of POST /ai/resume/rewrite.
type RewriteSectionRequest struct {
	// Section is "bullet" (one experience line) or "summary".
	Section  string `json:"section" binding:"required,oneof=bullet summary"`
	Text     string `json:"text" binding:"required,max=2000"`
	Language string `json:"language" binding:"omitempty,oneof=fr en ar"`
	JobTitle string `json:"job_title" binding:"max=200"`
	// Goal is the CV check rule the line breaks, so the suggestions fix that one: "quantify" (every suggestion holds a
	// figure or a [NOMBRE] / [NUMBER] mark), "shorten", "numbers", "verb", "person".
	Goal string `json:"goal" binding:"omitempty,oneof=quantify shorten numbers verb person"`
	// AvoidVerbs are the opening verbs already used by the other lines of the CV, and AvoidMeasures the measures
	// already used there ("utilisateurs", "ms"), so a CV fixed line by line does not repeat them.
	AvoidVerbs    []string `json:"avoid_verbs" binding:"max=80,dive,max=60"`
	AvoidMeasures []string `json:"avoid_measures" binding:"max=80,dive,max=60"`
}

// Rewrite goals, one per CV check rule a line can break.
const (
	GoalQuantify = "quantify" // quantified_results
	GoalShorten  = "shorten"  // short_bullets
	GoalNumbers  = "numbers"  // number_style
	GoalVerb     = "verb"     // action_verbs
	GoalPerson   = "person"   // no_first_person
)

// Rewrite warning codes: a suggestion holds a number the original does not, or is much longer than the original.
const (
	WarnNewNumbers = "new_numbers"
	WarnTooLong    = "too_long"
)

// RewriteSectionResponse holds up to three suggestions; [NOMBRE] / [NUMBER] mark figures the student must fill in.
// Warnings (always present, possibly empty) flag suggestions that may not be true to the original; nothing is blocked.
type RewriteSectionResponse struct {
	Suggestions []string `json:"suggestions"`
	Warnings    []string `json:"warnings"`
}

// ATSJob is the offer side of an ATS score.
type ATSJob struct {
	Title       string   `json:"title" binding:"max=300"`
	Description string   `json:"description" binding:"max=100000"`
	Skills      []string `json:"skills" binding:"max=30,dive,max=50"`
}

// ATSScoreRequest is the body of POST /ai/resume/ats-score.
type ATSScoreRequest struct {
	Resume ResumeContent `json:"resume"`
	Job    ATSJob        `json:"job"`
}

// ATSScoreResponse compares the offer's skills with the CV: "2/4 compétences" on the offers screen.
type ATSScoreResponse struct {
	Score   int      `json:"score"`
	Total   int      `json:"total"`
	Matched []string `json:"matched"`
	Missing []string `json:"missing"`
}

// MatchJobsRequest is the body of POST /ai/jobs/match: how well one CV fits one offer.
type MatchJobsRequest struct {
	Job ATSJob `json:"job" binding:"required"`
	// Company is the name of the company that publishes the offer.
	Company string `json:"company" binding:"max=200"`
	// Candidate is a short text version of the CV (school, skills, experience, projects).
	Candidate string `json:"candidate" binding:"required,max=8000"`
	Language  string `json:"language" binding:"omitempty,oneof=fr en ar"`
}

// Match levels, from the score: strong (75 and up), good (55), partial (35), weak (below).
const (
	MatchStrong  = "strong"
	MatchGood    = "good"
	MatchPartial = "partial"
	MatchWeak    = "weak"
)

// MaxMatchItems and MaxMatchItemLen cap the lists of a match; MaxAdviceLen caps the advice.
const (
	MaxMatchItems   = 3
	MaxMatchItemLen = 160
	MaxAdviceLen    = 300
	// MaxKeywords and MaxKeywordLen cap the offer keywords the model returns.
	MaxKeywords   = 15
	MaxKeywordLen = 40
)

// MatchKeywords splits the offer's keywords by whether the CV mentions them, both in the order of the offer.
type MatchKeywords struct {
	Matched []string `json:"matched"`
	Missing []string `json:"missing"`
}

// MatchJobsResponse says how well the CV fits the offer, in the requested language: a score out of 100, its
// level, what in the CV answers the offer, what the offer asks that the CV does not show, and one thing to put
// forward when applying. Keywords are terms copied from the offer, matched against the CV in Go (not by the model);
// KeywordCoverage is matched / total as 0 to 100 (0 without keywords).
type MatchJobsResponse struct {
	Score           int           `json:"score"`
	Level           string        `json:"level"`
	Strengths       []string      `json:"strengths"`
	Gaps            []string      `json:"gaps"`
	Advice          string        `json:"advice"`
	Keywords        MatchKeywords `json:"keywords"`
	KeywordCoverage int           `json:"keyword_coverage"`
}

// DraftEmailRequest is the body of POST /ai/emails/draft: an application email for one offer.
type DraftEmailRequest struct {
	JobTitle       string `json:"job_title" binding:"required,max=300"`
	Company        string `json:"company" binding:"max=200"`
	JobDescription string `json:"job_description" binding:"max=20000"`
	// CandidateSummary is a short text version of the CV (name, school, skills, experience).
	CandidateSummary string `json:"candidate_summary" binding:"max=8000"`
	Language         string `json:"language" binding:"omitempty,oneof=fr en ar"`
	Tone             string `json:"tone" binding:"omitempty,oneof=formal friendly"`
	// Goal is what the student wants from this email (the Recruiter Radar goal: an internship, a call...); the letter is written
	// to serve it rather than quote it.
	Goal string `json:"goal" binding:"max=500"`
	// Keywords are the terms the student chose (Recruiter Radar search); the letter uses those the CV backs.
	Keywords []string `json:"keywords" binding:"max=10,dive,max=40"`
	// Kind is "follow_up" for the follow-up of an application with no answer; empty (or "application") is a first
	// email. PreviousEmail is that first email (subject and body), DaysSince how long ago it left.
	Kind          string `json:"kind" binding:"omitempty,oneof=application follow_up"`
	PreviousEmail string `json:"previous_email" binding:"max=12000"`
	DaysSince     int    `json:"days_since" binding:"min=0,max=3650"`
}

// DraftEmailResponse is the drafted email (plain text body).
type DraftEmailResponse struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// MaxOfferTextBytes bounds the text of one offer sent to POST /ai/jobs/extract.
const MaxOfferTextBytes = 40000

// ExtractOfferRequest is an offer as found on a careers page or in a LinkedIn post: its text, and what the source already knows.
type ExtractOfferRequest struct {
	Text     string `json:"text" binding:"required"`
	Title    string `json:"title" binding:"max=300"`
	Company  string `json:"company" binding:"max=200"`
	Location string `json:"location" binding:"max=200"`
	// Today (YYYY-MM-DD) lets the model resolve « dès février » or « avant le 15 décembre » to dates.
	Today string `json:"today" binding:"omitempty,datetime=2006-01-02"`
}

// ExtractedOffer is what the text says about the offer. Empty or null means the text does not say.
type ExtractedOffer struct {
	// IsPFE is true for a final-year internship (PFE, stage de fin d'études, end-of-studies internship).
	IsPFE          bool     `json:"is_pfe"`
	Title          string   `json:"title"`
	Company        string   `json:"company"`
	Location       string   `json:"location"`
	Description    string   `json:"description"`
	StipendTND     *int     `json:"stipend_tnd"`
	DurationMonths *int     `json:"duration_months"`
	WorkMode       string   `json:"work_mode"`
	StartsOn       string   `json:"starts_on"`
	ClosesOn       string   `json:"closes_on"`
	Skills         []string `json:"skills"`
	Topic          string   `json:"topic"`
	PairOK         bool     `json:"pair_ok"`
	ApplyEmail     string   `json:"apply_email"`
}

// MaxBookTextBytes bounds the text of the pages sent in one call to POST /ai/books/extract; a longer book is sent
// in several calls.
const MaxBookTextBytes = 60000

// BookPage is the text of one page of a PFE book.
type BookPage struct {
	Page int    `json:"page" binding:"required,min=1,max=500"`
	Text string `json:"text"`
}

// ExtractBookRequest is a run of pages of a PFE book: the document where a company lists all its PFE topics.
type ExtractBookRequest struct {
	Pages []BookPage `json:"pages" binding:"required,min=1,max=120,dive"`
	// Company is the company when the admin already gave it.
	Company string `json:"company" binding:"max=200"`
	// Today (YYYY-MM-DD) lets the model resolve « dès février » to a date.
	Today string `json:"today" binding:"omitempty,datetime=2006-01-02"`
}

// ExtractedTopic is one topic of the book. Empty or null means the pages do not say.
type ExtractedTopic struct {
	// Ref is the reference the book gives the topic (« NP-01 », « Sujet 3 »).
	Ref string `json:"ref"`
	// Page is the page the topic starts on.
	Page *int `json:"page"`
	// Places is how many students the topic takes.
	Places         *int     `json:"places"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	Location       string   `json:"location"`
	StipendTND     *int     `json:"stipend_tnd"`
	DurationMonths *int     `json:"duration_months"`
	WorkMode       string   `json:"work_mode"`
	StartsOn       string   `json:"starts_on"`
	ClosesOn       string   `json:"closes_on"`
	Skills         []string `json:"skills"`
	Topic          string   `json:"topic"`
	PairOK         bool     `json:"pair_ok"`
	ApplyEmail     string   `json:"apply_email"`
}

// ExtractedBook is what the pages say about the book and the topics they hold.
type ExtractedBook struct {
	Company string           `json:"company"`
	Title   string           `json:"title"`
	Sector  string           `json:"sector"`
	City    string           `json:"city"`
	Summary string           `json:"summary"`
	Year    *int             `json:"year"`
	Topics  []ExtractedTopic `json:"topics"`
}

// AIHealthResponse is GET /internal/health/ai: ConsecutiveFailures is how many provider calls failed in a row since
// the last one that worked (0 when the last one worked); the times are null until such a call happened.
type AIHealthResponse struct {
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
}
