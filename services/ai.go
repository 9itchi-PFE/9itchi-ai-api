package services

import (
	"context"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"
)

// AiService holds all business logic for ai. Handlers stay thin.
type AiService interface {
	// POST /ai/resume/parse: raw text -> structured resume JSON
	ParseResume(ctx context.Context, req api.ParseResumeRequest) (any, *models.ApiError)
	// POST /ai/resume/rewrite: improve wording of a section
	RewriteSection(ctx context.Context, userID string, req api.RewriteSectionRequest) (any, *models.ApiError)
	// POST /ai/resume/ats-score: keyword/structure score
	ATSScore(ctx context.Context, req api.ATSScoreRequest) (any, *models.ApiError)
	// POST /ai/jobs/match: embeddings-based job matching
	MatchJobs(ctx context.Context, req api.MatchJobsRequest) (any, *models.ApiError)
	// POST /ai/emails/draft: personalised application email draft
	DraftEmail(ctx context.Context, userID string, req api.DraftEmailRequest) (any, *models.ApiError)
}

type aiService struct {
	repo repositories.AiRepository
}

func NewAiService(repo repositories.AiRepository) AiService {
	return &aiService{repo: repo}
}

func (s *aiService) ParseResume(_ context.Context, _ api.ParseResumeRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}

func (s *aiService) RewriteSection(_ context.Context, _ string, _ api.RewriteSectionRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}

func (s *aiService) ATSScore(_ context.Context, _ api.ATSScoreRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}

func (s *aiService) MatchJobs(_ context.Context, _ api.MatchJobsRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}

func (s *aiService) DraftEmail(_ context.Context, _ string, _ api.DraftEmailRequest) (any, *models.ApiError) {
	return nil, models.NotImplemented()
}
