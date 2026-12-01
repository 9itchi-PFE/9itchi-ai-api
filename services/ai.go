package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"9itchi-ai-api/core"
	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"
	"9itchi-ai-api/utils"
)

// AiService holds all business logic for ai. Handlers stay thin.
type AiService interface {
	// GET /internal/health/ai: how the AI providers answer lately (the watch alerts on repeated failures)
	Health() api.AIHealthResponse
	// POST /ai/resume/parse: raw text -> structured resume JSON
	ParseResume(ctx context.Context, req api.ParseResumeRequest) (*api.ParseResumeResponse, *models.ApiError)
	// POST /ai/resume/rewrite: improve wording of a section
	RewriteSection(ctx context.Context, userID string, req api.RewriteSectionRequest) (*api.RewriteSectionResponse, *models.ApiError)
	// POST /ai/resume/ats-score: skills of the offer found in the CV (deterministic, no LLM)
	ATSScore(ctx context.Context, req api.ATSScoreRequest) (*api.ATSScoreResponse, *models.ApiError)
	// POST /ai/jobs/match: embeddings-based job matching
	MatchJobs(ctx context.Context, req api.MatchJobsRequest) (*api.MatchJobsResponse, *models.ApiError)
	// POST /ai/jobs/extract: an offer page or LinkedIn post -> PFE offer fields
	ExtractOffer(ctx context.Context, req api.ExtractOfferRequest) (*api.ExtractedOffer, *models.ApiError)
	// POST /ai/books/extract: pages of a PFE book -> the book and the topics that start on them
	ExtractBook(ctx context.Context, req api.ExtractBookRequest) (*api.ExtractedBook, *models.ApiError)
	// POST /ai/logos/locate: where the company's logo is on the cover page of its PFE book
	LocateLogo(ctx context.Context, req api.LocateLogoRequest) (*api.LocateLogoResponse, *models.ApiError)
	// POST /ai/logos/check: whether an image is the company's logo
	CheckLogo(ctx context.Context, req api.CheckLogoRequest) (*api.CheckLogoResponse, *models.ApiError)
	// POST /ai/emails/draft: personalised application email draft
	DraftEmail(ctx context.Context, userID string, req api.DraftEmailRequest) (any, *models.ApiError)
}

// Completer is what the service needs from the provider chain.
type Completer interface {
	Complete(ctx context.Context, system, prompt string) (string, error)
}

// CVExtractor reads a CV file into the JSON of parseSystem (LlamaIndex Extract).
type CVExtractor interface {
	Extract(ctx context.Context, filename string, data []byte, schema map[string]any, system string) (string, error)
}

type aiService struct {
	repo repositories.AiRepository
	llm  Completer
	ext  CVExtractor
	// health follows the provider calls for the watch.
	health *aiHealth
}

// NewAiService builds the service; an optional extractor is tried first for CV parsing, the chain is the fallback.
func NewAiService(repo repositories.AiRepository, llm Completer, ext ...CVExtractor) AiService {
	s := &aiService{repo: repo, llm: llm, health: newAIHealth()}
	if len(ext) > 0 {
		s.ext = ext[0]
	}
	return s
}

// extractCV tries LlamaIndex; ok is false when it is not configured or failed (the caller falls back).
func (s *aiService) extractCV(ctx context.Context, req api.ParseResumeRequest) (string, bool) {
	if s.ext == nil {
		return "", false
	}
	name, data := "cv.txt", []byte(strings.TrimSpace(req.Text))
	if req.Image != nil {
		img, bad := decodeImage(req.Image)
		if bad != nil {
			return "", false
		}
		name, data = "cv.png", img.Data
		if img.MediaType == "image/jpeg" {
			name = "cv.jpg"
		}
	}
	if len(data) == 0 {
		return "", false
	}
	out, err := s.ext.Extract(ctx, name, data, resumeSchema(), llamaSystem)
	if err != nil {
		utils.Logger.Logger.Warnw("llamaindex extract failed, falling back", "error", err)
		return "", false
	}
	return out, true
}

func apiError(code int, msg string) *models.ApiError {
	return &models.ApiError{Code: code, Error: errors.New(msg)}
}

// complete calls the chain and maps failures: 503 when nothing is configured, 502 when every provider failed.
func (s *aiService) complete(ctx context.Context, op, system, prompt string) (string, *models.ApiError) {
	out, err := s.llm.Complete(ctx, system, prompt)
	s.health.record(err)
	if errors.Is(err, core.ErrNoProvider) {
		return "", apiError(http.StatusServiceUnavailable, "AI unavailable")
	}
	if err != nil {
		utils.Logger.Logger.Warnw("ai completion failed", "op", op, "error", err)
		return "", apiError(http.StatusBadGateway, "AI provider error")
	}
	return out, nil
}

// decodeImage checks the picture of a CV: base64, at most MaxImageBytes, bytes matching its type.
func decodeImage(in *api.ParseImage) (core.Image, *models.ApiError) {
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(data) == 0 {
		return core.Image{}, apiError(http.StatusBadRequest, "image is not valid base64")
	}
	if len(data) > api.MaxImageBytes {
		return core.Image{}, apiError(http.StatusRequestEntityTooLarge, "image too large")
	}
	jpeg := bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF})
	png := bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
	if (in.MediaType == "image/jpeg" && !jpeg) || (in.MediaType == "image/png" && !png) {
		return core.Image{}, apiError(http.StatusBadRequest, "image content does not match its type")
	}
	return core.Image{MediaType: in.MediaType, Data: data}, nil
}

// completeImage asks a provider that can read images; the picture is never logged.
func (s *aiService) completeImage(ctx context.Context, op, system, prompt string, img core.Image) (string, *models.ApiError) {
	v, ok := s.llm.(core.VisionProvider)
	if !ok {
		return "", apiError(http.StatusServiceUnavailable, "AI cannot read images")
	}
	out, err := v.CompleteImage(ctx, system, prompt, img)
	if !errors.Is(err, core.ErrNotSupported) {
		s.health.record(err)
	}
	switch {
	case errors.Is(err, core.ErrNoProvider), errors.Is(err, core.ErrNotSupported):
		return "", apiError(http.StatusServiceUnavailable, "AI cannot read images")
	case err != nil:
		utils.Logger.Logger.Warnw("ai completion failed", "op", op, "error", err)
		return "", apiError(http.StatusBadGateway, "AI provider error")
	}
	return out, nil
}

// decodeJSON reads the first JSON object in a model reply (models sometimes wrap it in prose or a code fence).
func decodeJSON(reply string, out any) error {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return errors.New("no JSON object in reply")
	}
	return json.Unmarshal([]byte(reply[start:end+1]), out)
}

func (s *aiService) ParseResume(ctx context.Context, req api.ParseResumeRequest) (*api.ParseResumeResponse, *models.ApiError) {
	var reply string
	var apiErr *models.ApiError
	if out, ok := s.extractCV(ctx, req); ok {
		reply = out
	} else if req.Image != nil {
		img, bad := decodeImage(req.Image)
		if bad != nil {
			return nil, bad
		}
		reply, apiErr = s.completeImage(ctx, "parse_image", parseSystem, parseImagePrompt, img)
	} else {
		text := strings.TrimSpace(req.Text)
		if text == "" {
			return nil, apiError(http.StatusBadRequest, "text is empty")
		}
		reply, apiErr = s.complete(ctx, "parse", parseSystem, "CV text:\n<<<\n"+text+"\n>>>")
	}
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed struct {
		Language string           `json:"language"`
		Changes  api.ParseChanges `json:"changes"`
		api.ResumeContent
	}
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai parse: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	content := cleanContent(parsed.ResumeContent)
	lang := parsed.Language
	if lang != "fr" && lang != "en" && lang != "ar" {
		lang = "fr"
	}
	return &api.ParseResumeResponse{Content: content, Language: lang, Missing: missingSections(content), Changes: cleanChanges(parsed.Changes, content)}, nil
}

func (s *aiService) RewriteSection(ctx context.Context, _ string, req api.RewriteSectionRequest) (*api.RewriteSectionResponse, *models.ApiError) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, apiError(http.StatusBadRequest, "text is empty")
	}
	lang := req.Language
	if lang == "" {
		lang = "fr"
	}
	system := rewriteBulletSystem
	if req.Section == "summary" {
		system = rewriteSummarySystem
	}
	system += rewriteGoalRules[req.Goal]
	prompt := fmt.Sprintf("Language: %s\nTarget internship: %s\n%sText:\n<<<\n%s\n>>>", lang, strings.TrimSpace(req.JobTitle), avoidLines(req.AvoidVerbs, req.AvoidMeasures), text)
	reply, apiErr := s.complete(ctx, "rewrite", system, prompt)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed api.RewriteSectionResponse
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai rewrite: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	out := &api.RewriteSectionResponse{Suggestions: []string{}, Warnings: []string{}}
	for _, sug := range parsed.Suggestions {
		sug = strings.TrimSpace(sug)
		if sug == "" {
			continue
		}
		out.Suggestions = append(out.Suggestions, truncate(sug, api.MaxSuggestionLen))
		if len(out.Suggestions) == api.MaxSuggestions {
			break
		}
	}
	if len(out.Suggestions) == 0 {
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	if req.Goal == api.GoalQuantify {
		out.Suggestions = notUsers(text, withFigure(out.Suggestions))
	}
	// Fixing the number style may turn a small count into words; any other rewrite keeps the original's figures.
	if req.Goal != api.GoalNumbers {
		out.Suggestions = keepingFigures(text, out.Suggestions)
	}
	out.Warnings = rewriteWarnings(text, out.Suggestions)
	return out, nil
}

func (s *aiService) ATSScore(_ context.Context, req api.ATSScoreRequest) (*api.ATSScoreResponse, *models.ApiError) {
	return scoreSkills(req.Resume, req.Job), nil
}

// MatchJobs asks the model how well a CV fits an offer. The score is the model's; the level follows from it here,
// so the same score always reads the same. Lists and advice are trimmed and capped; a reply without a score in
// range, or with nothing to say, is an error rather than a guess.
func (s *aiService) MatchJobs(ctx context.Context, req api.MatchJobsRequest) (*api.MatchJobsResponse, *models.ApiError) {
	lang := req.Language
	if lang == "" {
		lang = "fr"
	}
	prompt := fmt.Sprintf("Language: %s\nCompany: %s\nOffer title: %s\nOffer skills: %s\nOffer description:\n<<<\n%s\n>>>\nCandidate CV:\n<<<\n%s\n>>>",
		lang, strings.TrimSpace(req.Company), strings.TrimSpace(req.Job.Title), strings.Join(cleanList(req.Job.Skills, 30, 50), ", "),
		truncate(req.Job.Description, 12000), strings.TrimSpace(req.Candidate))
	reply, apiErr := s.complete(ctx, "match_job", matchJobSystem, prompt)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed struct {
		Score     *int     `json:"score"`
		Strengths []string `json:"strengths"`
		Gaps      []string `json:"gaps"`
		Advice    string   `json:"advice"`
		Keywords  []string `json:"keywords"`
	}
	if err := decodeJSON(reply, &parsed); err != nil || parsed.Score == nil || *parsed.Score < 0 || *parsed.Score > 100 {
		utils.Logger.Logger.Warnw("ai match: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	out := &api.MatchJobsResponse{
		Score:     *parsed.Score,
		Level:     matchLevel(*parsed.Score),
		Strengths: cleanList(parsed.Strengths, api.MaxMatchItems, api.MaxMatchItemLen),
		Gaps:      cleanList(parsed.Gaps, api.MaxMatchItems, api.MaxMatchItemLen),
		Advice:    truncate(parsed.Advice, api.MaxAdviceLen),
	}
	if len(out.Strengths) == 0 && len(out.Gaps) == 0 {
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	out.Keywords, out.KeywordCoverage = matchKeywords(cleanKeywords(parsed.Keywords), req.Candidate)
	return out, nil
}

func matchLevel(score int) string {
	switch {
	case score >= 75:
		return api.MatchStrong
	case score >= 55:
		return api.MatchGood
	case score >= 35:
		return api.MatchPartial
	default:
		return api.MatchWeak
	}
}

func (s *aiService) DraftEmail(ctx context.Context, _ string, req api.DraftEmailRequest) (any, *models.ApiError) {
	lang := req.Language
	if lang == "" {
		lang = "fr"
	}
	tone := req.Tone
	if tone == "" {
		tone = "formal"
	}
	prompt := fmt.Sprintf("Language: %s\nTone: %s\nCompany: %s\nOffer title: %s\nOffer description:\n<<<\n%s\n>>>\nCandidate:\n<<<\n%s\n>>>",
		lang, tone, strings.TrimSpace(req.Company), strings.TrimSpace(req.JobTitle),
		strings.TrimSpace(req.JobDescription), strings.TrimSpace(req.CandidateSummary))
	if goal := strings.TrimSpace(req.Goal); goal != "" {
		prompt += fmt.Sprintf("\nGoal of the email:\n<<<\n%s\n>>>", goal)
	}
	if kw := cleanKeywords(req.Keywords); len(kw) > 0 {
		prompt += fmt.Sprintf("\nKeywords chosen by the student:\n<<<\n%s\n>>>", strings.Join(kw, ", "))
	}
	system, name := draftEmailSystem, "draft_email"
	if req.Kind == "follow_up" {
		system, name = followUpSystem, "follow_up_email"
		prompt += fmt.Sprintf("\nDays since the first email: %d\nFirst email:\n<<<\n%s\n>>>", req.DaysSince, strings.TrimSpace(req.PreviousEmail))
	}
	reply, apiErr := s.complete(ctx, name, system, prompt)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed api.DraftEmailResponse
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai draft: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	parsed.Subject = truncate(strings.TrimSpace(parsed.Subject), 200)
	parsed.Body = truncate(strings.TrimSpace(parsed.Body), 4000)
	if parsed.Subject == "" || parsed.Body == "" {
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	return &parsed, nil
}

// avoidLines tells the AI what the other lines of the CV already use, so lines fixed one by one do not all open with
// the same verb nor measure the same thing. Empty when there is nothing to avoid.
func avoidLines(verbs, measures []string) string {
	list := func(xs []string) string {
		var out []string
		for _, x := range xs {
			if x = strings.TrimSpace(x); x != "" && len(out) < 40 {
				out = append(out, x)
			}
		}
		return strings.Join(out, ", ")
	}
	var b strings.Builder
	if v := list(verbs); v != "" {
		b.WriteString("Verbs already opening other lines of this CV, do not open with them: " + v + "\n")
	}
	if m := list(measures); m != "" {
		b.WriteString("Measures already used in other lines of this CV, measure something else when the line allows it: " + m + "\n")
	}
	return b.String()
}
