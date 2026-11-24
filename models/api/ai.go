package api

// Limits on what the gateway accepts and returns.
const (
	MaxResumeTextLen = 60000
	MaxRewriteLen    = 2000
	MaxSuggestionLen = 400
	MaxSuggestions   = 3
)

// ResumeContent mirrors resume-api's resumes.content schema (snake_case JSON), plus certifications.
type ResumeContent struct {
	Contact        Contact         `json:"contact"`
	Summary        string          `json:"summary"`
	Experience     []Experience    `json:"experience"`
	Education      []Education     `json:"education"`
	Skills         []string        `json:"skills"`
	Languages      []string        `json:"languages"`
	Certifications []Certification `json:"certifications"`
}

type Contact struct {
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Phone    string   `json:"phone"`
	Location string   `json:"location"`
	Links    []string `json:"links"`
}

type Experience struct {
	Company     string   `json:"company"`
	Title       string   `json:"title"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Description []string `json:"description"`
}

type Education struct {
	School string `json:"school"`
	Degree string `json:"degree"`
	Start  string `json:"start"`
	End    string `json:"end"`
}

type Certification struct {
	Name   string `json:"name"`
	Issuer string `json:"issuer"`
	Year   string `json:"year"`
}

// ParseResumeRequest is the body of POST /ai/resume/parse: the plain text extracted from an uploaded CV.
type ParseResumeRequest struct {
	Text string `json:"text" binding:"required,max=60000"`
}

// ParseResumeResponse is the structured CV, its language (fr, en or ar) and the sections that are missing.
type ParseResumeResponse struct {
	Content  ResumeContent `json:"content"`
	Language string        `json:"language"`
	Missing  []string      `json:"missing"`
}

// RewriteSectionRequest is the body of POST /ai/resume/rewrite.
type RewriteSectionRequest struct {
	// Section is "bullet" (one experience line) or "summary".
	Section  string `json:"section" binding:"required,oneof=bullet summary"`
	Text     string `json:"text" binding:"required,max=2000"`
	Language string `json:"language" binding:"omitempty,oneof=fr en ar"`
	JobTitle string `json:"job_title" binding:"max=200"`
}

// RewriteSectionResponse holds up to three suggestions; [NOMBRE] / [NUMBER] mark figures the student must fill in.
type RewriteSectionResponse struct {
	Suggestions []string `json:"suggestions"`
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

// MatchJobsRequest is the validated body of MatchJobs. Add binding tags as fields are defined.
type MatchJobsRequest struct{}

// DraftEmailRequest is the validated body of DraftEmail. Add binding tags as fields are defined.
type DraftEmailRequest struct{}
