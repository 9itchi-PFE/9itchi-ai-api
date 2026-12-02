package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// LLMProvider is one pluggable AI backend: every provider completes text. Reading images (VisionProvider) and
// embeddings (Embedder) are optional capabilities; the chain only routes a call to providers that have it.
// Register in the factory; the service walks the fallback chain.
type LLMProvider interface {
	Name() string
	Complete(ctx context.Context, system, prompt string) (string, error)
}

// Embedder is a provider that can embed text.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// ProviderConfig is what a factory needs to build one provider. Never log APIKey.
// Image is a picture sent with a prompt (a photo or scan of a CV).
type Image struct {
	MediaType string // image/jpeg or image/png
	Data      []byte
}

// VisionProvider is a provider that can read an image with the prompt.
type VisionProvider interface {
	CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error)
}

type ProviderConfig struct {
	APIKey  string
	Model   string
	BaseURL string
	// Key, when set and non-empty, overrides APIKey (the token an admin set from the dashboard). Both may be a
	// comma separated list: calls take turns over the keys (core/keys.go).
	Key func() string
	// Usage, when set, receives the tokens (or documents) a successful call consumed and the key it used.
	Usage func(amount int64, key string)
	// JSONMode asks an OpenAI-compatible API for a JSON object reply (response_format). Every prompt of the
	// gateway asks for one JSON object, so it is safe where the API supports it.
	JSONMode bool
	// ReasoningEffort ("low", "medium", "high") is sent to reasoning models that accept it; empty = not sent.
	ReasoningEffort string
}

func (c ProviderConfig) keys() []string { return pickKeys(c.Key, c.APIKey) }

func (c ProviderConfig) report(amount int64, key string) {
	if c.Usage != nil && amount > 0 {
		c.Usage(amount, key)
	}
}

type ProviderFactory map[string]func(cfg ProviderConfig) LLMProvider

// DefaultProviders lists the providers the gateway knows, by name.
func DefaultProviders() ProviderFactory {
	return ProviderFactory{
		"gemini": func(cfg ProviderConfig) LLMProvider { return NewGemini(cfg) },
		"openai": func(cfg ProviderConfig) LLMProvider { return NewOpenAI(cfg) },
		"groq":   func(cfg ProviderConfig) LLMProvider { return NewGroq(cfg) },
	}
}

var (
	// ErrNoProvider means no provider is configured: the service answers 503.
	ErrNoProvider = errors.New("no AI provider configured")
	// ErrNoKey means a provider has no API key right now (neither env nor admin token): the chain skips it.
	ErrNoKey = errors.New("no API key")
	// ErrNotSupported is returned by a provider that cannot do the requested operation.
	ErrNotSupported = errors.New("operation not supported by this provider")
)

// Chain tries each provider in order and returns the first success.
type Chain struct {
	Providers []LLMProvider
}

func (c Chain) Complete(ctx context.Context, system, prompt string) (string, error) {
	if len(c.Providers) == 0 {
		return "", ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		out, err := p.Complete(ctx, system, prompt)
		if err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, ErrNoKey) {
			continue
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	if len(errs) == 0 {
		return "", ErrNoProvider
	}
	return "", fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}

// CompleteImage tries, in order, the providers that can read images.
func (c Chain) CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error) {
	if len(c.Providers) == 0 {
		return "", ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		v, ok := p.(VisionProvider)
		if !ok {
			continue
		}
		out, err := v.CompleteImage(ctx, system, prompt, img)
		if err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, ErrNoKey) {
			continue
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	if len(errs) == 0 {
		return "", ErrNotSupported
	}
	return "", fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}

func (c Chain) Embed(ctx context.Context, text string) ([]float32, error) {
	if len(c.Providers) == 0 {
		return nil, ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		e, ok := p.(Embedder)
		if !ok {
			continue
		}
		v, err := e.Embed(ctx, text)
		if err == nil {
			return v, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, ErrNoKey) {
			continue
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	if len(errs) == 0 {
		return nil, ErrNotSupported
	}
	return nil, fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}
