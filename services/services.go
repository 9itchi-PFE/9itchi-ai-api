package services

import (
	"9itchi-ai-api/pkg/job"
	"9itchi-ai-api/pkg/resume"
	"9itchi-ai-api/repositories"
	"9itchi-ai-api/utils"
)

// Services holds service implementations and the peer clients they call.
type Services struct {
	Ai      AiService
	Clients *Clients
}

// Clients holds one HTTP client per peer service (singletons, 50s timeout).
type Clients struct {
	Resume *resume.Client
	Job    *job.Client
}

func InitServices(config utils.AppConfig, repos *repositories.Repositories) *Services {
	return &Services{
		Ai: NewAiService(repos.Ai),
		Clients: &Clients{
			Resume: resume.New(config.ResumeAPIURL, config.InternalAPIKey),
			Job:    job.New(config.JobAPIURL, config.InternalAPIKey),
		},
	}
}
