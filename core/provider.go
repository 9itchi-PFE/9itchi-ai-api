package core

import "context"

// LLMProvider is one pluggable AI backend. Register in the factory; the service walks the fallback chain.
type LLMProvider interface {
	Name() string
	Complete(ctx context.Context, system, prompt string) (string, error)
	Embed(ctx context.Context, text string) ([]float32, error)
}

type ProviderFactory map[string]func(apiKey string) LLMProvider
