package services

import (
	"context"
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
	// POST /ai/resume/parse: raw text -> structured resume JSON
	ParseResume(ctx context.Context, req api.ParseResumeRequest) (*api.ParseResumeResponse, *models.ApiError)
	// POST /ai/resume/rewrite: improve wording of a section
	RewriteSection(ctx context.Context, userID string, req api.RewriteSectionRequest) (*api.RewriteSectionResponse, *models.ApiError)
	// POST /ai/resume/ats-score: skills of the offer found in the CV (deterministic, no LLM)
	ATSScore(ctx context.Context, req api.ATSScoreRequest) (*api.ATSScoreResponse, *models.ApiError)
	// POST /ai/jobs/match: embeddings-based job matching
	MatchJobs(ctx context.Context, req api.MatchJobsRequest) (any, *models.ApiError)
	// POST /ai/emails/draft: personalised application email draft
	DraftEmail(ctx context.Context, userID string, req api.DraftEmailRequest) (any, *models.ApiError)
}

// Completer is what the service needs from the provider chain.
type Completer interface {
	Complete(ctx context.Context, system, prompt string) (string, error)
}

type aiService struct {
	repo repositories.AiRepository
	llm  Completer
}

func NewAiService(repo repositories.AiRepository, llm Completer) AiService {
	return &aiService{repo: repo, llm: llm}
}

func apiError(code int, msg string) *models.ApiError {
	return &models.ApiError{Code: code, Error: errors.New(msg)}
}

// complete calls the chain and maps failures: 503 when nothing is configured, 502 when every provider failed.
func (s *aiService) complete(ctx context.Context, op, system, prompt string) (string, *models.ApiError) {
	out, err := s.llm.Complete(ctx, system, prompt)
	if errors.Is(err, core.ErrNoProvider) {
		return "", apiError(http.StatusServiceUnavailable, "AI unavailable")
	}
	if err != nil {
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
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, apiError(http.StatusBadRequest, "text is empty")
	}
	reply, apiErr := s.complete(ctx, "parse", parseSystem, "CV text:\n<<<\n"+text+"\n>>>")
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
	prompt := fmt.Sprintf("Language: %s\nTarget internship: %s\nText:\n<<<\n%s\n>>>", lang, strings.TrimSpace(req.JobTitle), text)
	reply, apiErr := s.complete(ctx, "rewrite", system, prompt)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed api.RewriteSectionResponse
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai rewrite: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	out := &api.RewriteSectionResponse{Suggestions: []string{}}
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
	return out, nil
}

func (s *aiService) ATSScore(_ context.Context, req api.ATSScoreRequest) (*api.ATSScoreResponse, *models.ApiError) {
	return scoreSkills(req.Resume, req.Job), nil
}

func (s *aiService) MatchJobs(_ context.Context, _ api.MatchJobsRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}

func (s *aiService) DraftEmail(_ context.Context, _ string, _ api.DraftEmailRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}
