package services

import (
	"9itchi-ai-api/core"
	"9itchi-ai-api/pkg/job"
	"9itchi-ai-api/pkg/resume"
	"9itchi-ai-api/pkg/statistics"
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
	tracker := statistics.New(config.StatisticsAPIURL, config.InternalAPIKey)
	var exts []CVExtractor
	if config.LlamaAPIKey != "" || tracker.Enabled() {
		exts = append(exts, core.NewLlamaExtract(config.LlamaAPIKey, config.LlamaBaseURL, config.LlamaTier).
			WithTracking(func() string { return tracker.Token("llamaindex") }, func(n int64, key string) { tracker.Report("llamaindex", n, key) }))
	}
	return &Services{
		Ai: NewAiService(repos.Ai, NewProviderChain(config, core.DefaultProviders(), tracker), exts...),
		Clients: &Clients{
			Resume: resume.New(config.ResumeAPIURL, config.InternalAPIKey),
			Job:    job.New(config.JobAPIURL, config.InternalAPIKey),
		},
	}
}

// NewProviderChain builds the fallback chain in AI_PROVIDERS order. A provider joins when its env key is set, or
// when the credit tracker is on (an admin can then set its token later; without any key it is skipped per call).
func NewProviderChain(config utils.AppConfig, factory core.ProviderFactory, tracker *statistics.Client) core.Chain {
	cfgs := map[string]core.ProviderConfig{
		"gemini": {APIKey: config.GeminiAPIKey, Model: config.GeminiModel, BaseURL: config.GeminiBaseURL},
		"openai": {APIKey: config.OpenAIAPIKey, Model: config.OpenAIModel, BaseURL: config.OpenAIBaseURL},
		"groq": {APIKey: config.GroqAPIKey, Model: config.GroqModel, BaseURL: config.GroqBaseURL,
			ReasoningEffort: config.GroqReasoningEffort},
	}
	var chain core.Chain
	for _, name := range config.AIProviders {
		cfg, ok := cfgs[name]
		build, known := factory[name]
		if !ok || !known || (cfg.APIKey == "" && !tracker.Enabled()) {
			continue
		}
		if tracker.Enabled() {
			cfg.Key = func() string { return tracker.Token(name) }
			cfg.Usage = func(n int64, key string) { tracker.Report(name, n, key) }
		}
		chain.Providers = append(chain.Providers, build(cfg))
	}
	if len(chain.Providers) == 0 {
		utils.Logger.Logger.Infow("no AI provider configured: AI routes answer 503")
	}
	return chain
}
