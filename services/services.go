package services

import (
	"9itchi-ai-api/core"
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
	var exts []CVExtractor
	if config.LlamaAPIKey != "" {
		exts = append(exts, core.NewLlamaExtract(config.LlamaAPIKey, config.LlamaBaseURL, config.LlamaTier))
	}
	return &Services{
		Ai: NewAiService(repos.Ai, NewProviderChain(config, core.DefaultProviders()), exts...),
		Clients: &Clients{
			Resume: resume.New(config.ResumeAPIURL, config.InternalAPIKey),
			Job:    job.New(config.JobAPIURL, config.InternalAPIKey),
		},
	}
}

// NewProviderChain builds the fallback chain in AI_PROVIDERS order, keeping only providers whose key is set.
func NewProviderChain(config utils.AppConfig, factory core.ProviderFactory) core.Chain {
	cfgs := map[string]core.ProviderConfig{
		"gemini": {APIKey: config.GeminiAPIKey, Model: config.GeminiModel, BaseURL: config.GeminiBaseURL},
		"openai": {APIKey: config.OpenAIAPIKey, Model: config.OpenAIModel, BaseURL: config.OpenAIBaseURL},
	}
	var chain core.Chain
	for _, name := range config.AIProviders {
		cfg, ok := cfgs[name]
		build, known := factory[name]
		if !ok || !known || cfg.APIKey == "" {
			continue
		}
		chain.Providers = append(chain.Providers, build(cfg))
	}
	if len(chain.Providers) == 0 {
		utils.Logger.Logger.Infow("no AI provider configured: AI routes answer 503")
	}
	return chain
}
